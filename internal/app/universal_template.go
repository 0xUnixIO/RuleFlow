package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// 通用模板
//
// TOML 模板除了生成 TOML 配置，也能生成 Surge、mihomo、Stash、sing-box 配置：分组、规则、规则集只写一份，
// 生成某个格式时先翻译成该格式的原生模板，并入该格式的基础配置，再走该格式原有的生成流程。
// 基础配置是同格式的普通模板，放日志、DNS、入站、MITM 这类只属于该格式的设置，由 [targets.<格式>] base 指定。
//
// 只在生成时使用、不会出现在输出里的写法：
//
//	[targets.<格式>]   base = 基础配置的模板名；rule_set_options = 给每个规则集附加的字段（字符串里的 {name} 换成规则集名）
//	[[rule_sets]]      url 是 ruleset.skk.moe 的列表或本服务的 /rulesets/ 时，按格式换成对应地址；
//	                   也可以写 source = "skk:<non_ip|domainset|ip>/<名称>" 或 "ruleflow:<规则源名>"；
//	                   behavior = classical / domain / ipcidr，不写时按来源推断
//	[[groups]]         only / except = 只用于哪些格式 / 不用于哪些格式；[groups.<格式>] 里的字段只加给该格式
//	rules              每条可以是字符串，也可以是 { rule = "...", only = [...], except = [...] }
//
// 某个格式表达不了的规则、规则集、分组会被去掉，并作为提示返回。

// TemplateLoader 按名称读取模板，返回内容与模板的格式。用于读取基础配置。
type TemplateLoader func(name string) (content string, target string, err error)

// UniversalOptions 是翻译通用模板时的外部输入。
type UniversalOptions struct {
	// Load 读取基础配置。
	Load TemplateLoader
	// Base 是配置策略单独指定的基础配置，优先于模板里 [targets.<格式>] base 写的。
	Base string
}

const (
	targetSurge   = "surge"
	targetStash   = "stash"
	targetSingBox = "sing-box"
)

// universalTargetNames 是模板里 only / except / [targets] / 分组专属字段可以写的格式名。
var universalTargetNames = []string{TargetTOML, targetSurge, TargetMihomo, targetStash, targetSingBox, TargetYAML}

// UniversalCheckTargets 是检查通用模板时逐个生成的格式。
var UniversalCheckTargets = []string{TargetTOML, targetSurge, TargetMihomo, targetStash, targetSingBox}

func isUniversalTargetName(name string) bool {
	return containsString(universalTargetNames, name)
}

// universalTargetAliases：yaml 输出就是 mihomo 格式，写给 mihomo 的设置同样用于 yaml（yaml 自己的优先）。
func universalTargetAliases(target string) []string {
	if target == TargetYAML {
		return []string{TargetYAML, TargetMihomo}
	}
	return []string{target}
}

func universalTargetFamily(target string) string {
	switch target {
	case TargetMihomo, TargetYAML:
		return TargetMihomo
	default:
		return target
	}
}

func universalApplies(only, except []string, target string) bool {
	names := universalTargetAliases(target)
	if len(only) > 0 && !anyStringIn(names, only) {
		return false
	}
	return !anyStringIn(names, except)
}

func anyStringIn(values, list []string) bool {
	for _, v := range values {
		if containsString(list, v) {
			return true
		}
	}
	return false
}

// IsUniversalTemplate 判断模板能否作为通用模板给其他格式使用。
func IsUniversalTemplate(templateTarget string) bool {
	return templateTarget == TargetTOML
}

// ---------- 解析 ----------

type universalTemplate struct {
	doc      map[string]interface{}
	targets  map[string]map[string]interface{}
	ruleSets []*universalRuleSet
	groups   []*universalGroup
	rules    []universalRuleEntry
}

type universalRuleSet struct {
	name     string
	source   string
	url      string
	behavior string
	only     []string
	except   []string
	extra    map[string]interface{}
}

type universalGroup struct {
	name      string
	only      []string
	except    []string
	fields    map[string]interface{}
	perTarget map[string]map[string]interface{}
}

type universalRuleEntry struct {
	text   string
	only   []string
	except []string
}

func parseUniversalTemplate(content string) (*universalTemplate, error) {
	doc := map[string]interface{}{}
	if err := toml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, fmt.Errorf("解析 TOML 模板失败: %w", err)
	}
	t := &universalTemplate{doc: doc, targets: map[string]map[string]interface{}{}}

	if raw, ok := doc["targets"]; ok {
		table, ok := raw.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("targets 必须是表")
		}
		for name, v := range table {
			if !isUniversalTargetName(name) {
				return nil, unknownUniversalTarget("targets", name)
			}
			settings, ok := v.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("targets.%s 必须是表", name)
			}
			for key, value := range settings {
				switch key {
				case "base":
					if _, ok := value.(string); !ok {
						return nil, fmt.Errorf("targets.%s.base 必须是模板名", name)
					}
				case "rule_set_options":
					if _, ok := value.(map[string]interface{}); !ok {
						return nil, fmt.Errorf("targets.%s.rule_set_options 必须是表", name)
					}
				default:
					return nil, fmt.Errorf("targets.%s 里不认识的字段 %s（可用：base、rule_set_options）", name, key)
				}
			}
			t.targets[name] = settings
		}
	}

	ruleSets, err := tableArray(doc, "rule_sets")
	if err != nil {
		return nil, err
	}
	seenSets := map[string]bool{}
	for i, raw := range ruleSets {
		rs, err := parseUniversalRuleSet(raw, i)
		if err != nil {
			return nil, err
		}
		if seenSets[rs.name] {
			return nil, fmt.Errorf("规则集 %s 重复声明", rs.name)
		}
		seenSets[rs.name] = true
		t.ruleSets = append(t.ruleSets, rs)
	}

	groups, err := tableArray(doc, "groups")
	if err != nil {
		return nil, err
	}
	seenGroups := map[string]bool{}
	for i, raw := range groups {
		g, err := parseUniversalGroup(raw, i)
		if err != nil {
			return nil, err
		}
		if seenGroups[g.name] {
			return nil, fmt.Errorf("分组 %s 重复", g.name)
		}
		seenGroups[g.name] = true
		t.groups = append(t.groups, g)
	}

	if raw, ok := doc["rules"]; ok {
		list, ok := raw.([]interface{})
		if !ok {
			return nil, fmt.Errorf("rules 必须是数组")
		}
		for i, item := range list {
			entry, err := parseUniversalRuleEntry(item, i)
			if err != nil {
				return nil, err
			}
			t.rules = append(t.rules, entry)
		}
	}
	return t, nil
}

func unknownUniversalTarget(field, name string) error {
	return fmt.Errorf("%s 里的格式 %s 不认识（可用：%s）", field, name, strings.Join(universalTargetNames, "、"))
}

func universalTargetList(v interface{}, field string) ([]string, error) {
	var names []string
	switch value := v.(type) {
	case string:
		names = []string{value}
	case []interface{}:
		for _, item := range value {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s 只能写格式名", field)
			}
			names = append(names, s)
		}
	default:
		return nil, fmt.Errorf("%s 只能写格式名或格式名数组", field)
	}
	for i, name := range names {
		names[i] = strings.TrimSpace(name)
		if !isUniversalTargetName(names[i]) {
			return nil, unknownUniversalTarget(field, names[i])
		}
	}
	return names, nil
}

func parseUniversalRuleSet(raw map[string]interface{}, index int) (*universalRuleSet, error) {
	name, _ := raw["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("第 %d 个规则集缺少 name", index+1)
	}
	rs := &universalRuleSet{name: name, extra: map[string]interface{}{}}
	for key, value := range raw {
		var err error
		switch key {
		case "name":
		case "source", "url", "behavior":
			s, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("规则集 %s 的 %s 必须是字符串", name, key)
			}
			s = strings.TrimSpace(s)
			switch key {
			case "source":
				rs.source = s
			case "url":
				rs.url = s
			default:
				rs.behavior = strings.ToLower(s)
			}
		case "only":
			rs.only, err = universalTargetList(value, "规则集 "+name+" 的 only")
		case "except":
			rs.except, err = universalTargetList(value, "规则集 "+name+" 的 except")
		default:
			rs.extra[key] = value
		}
		if err != nil {
			return nil, err
		}
	}
	switch {
	case rs.source == "" && rs.url == "":
		return nil, fmt.Errorf("规则集 %s 缺少 url 或 source", name)
	case rs.source != "" && rs.url != "":
		return nil, fmt.Errorf("规则集 %s 的 url 和 source 只能写一个", name)
	}
	if rs.source != "" && !skkSourcePattern.MatchString(rs.source) && !ruleflowSourcePattern.MatchString(rs.source) {
		return nil, fmt.Errorf("规则集 %s 的 source 无效：写 skk:<non_ip|domainset|ip>/<名称> 或 ruleflow:<规则源名>", name)
	}
	switch rs.behavior {
	case "", "classical", "domain", "ipcidr":
	default:
		return nil, fmt.Errorf("规则集 %s 的 behavior 只能是 classical、domain、ipcidr", name)
	}
	return rs, nil
}

func parseUniversalGroup(raw map[string]interface{}, index int) (*universalGroup, error) {
	name, _ := raw["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("第 %d 个分组缺少 name", index+1)
	}
	g := &universalGroup{name: name, fields: map[string]interface{}{}, perTarget: map[string]map[string]interface{}{}}
	for key, value := range raw {
		var err error
		switch {
		case key == "only":
			g.only, err = universalTargetList(value, "分组 "+name+" 的 only")
		case key == "except":
			g.except, err = universalTargetList(value, "分组 "+name+" 的 except")
		case isUniversalTargetName(key):
			table, ok := value.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("分组 %s 的 %s 必须是表（只加给 %s 的字段）", name, key, key)
			}
			g.perTarget[key] = table
		default:
			g.fields[key] = value
		}
		if err != nil {
			return nil, err
		}
	}
	kind, _ := g.fields["kind"].(string)
	switch kind {
	case "":
		g.fields["kind"] = "select"
	case "select", "url-test", "fallback", "load-balance":
	default:
		return nil, fmt.Errorf("分组 %s 的 kind 只能是 select、url-test、fallback、load-balance", name)
	}
	members, err := stringArray(g.fields, "proxies")
	if err != nil {
		return nil, fmt.Errorf("分组 %s: %w", name, err)
	}
	if len(members) == 0 {
		members = []string{"__NODES__"}
	}
	g.fields["proxies"] = interfaceList(members)
	return g, nil
}

func parseUniversalRuleEntry(item interface{}, index int) (universalRuleEntry, error) {
	switch value := item.(type) {
	case string:
		return universalRuleEntry{text: strings.TrimSpace(value)}, nil
	case map[string]interface{}:
		entry := universalRuleEntry{}
		for key, v := range value {
			var err error
			switch key {
			case "rule":
				s, ok := v.(string)
				if !ok {
					return entry, fmt.Errorf("第 %d 条规则的 rule 必须是字符串", index+1)
				}
				entry.text = strings.TrimSpace(s)
			case "only":
				entry.only, err = universalTargetList(v, fmt.Sprintf("第 %d 条规则的 only", index+1))
			case "except":
				entry.except, err = universalTargetList(v, fmt.Sprintf("第 %d 条规则的 except", index+1))
			default:
				return entry, fmt.Errorf("第 %d 条规则里不认识的字段 %s（可用：rule、only、except）", index+1, key)
			}
			if err != nil {
				return entry, err
			}
		}
		if entry.text == "" {
			return entry, fmt.Errorf("第 %d 条规则缺少 rule", index+1)
		}
		return entry, nil
	default:
		return universalRuleEntry{}, fmt.Errorf("第 %d 条规则必须是字符串或 { rule = ... }", index+1)
	}
}

// ---------- 规则集来源 ----------

var (
	skkSourcePattern      = regexp.MustCompile(`^skk:(non_ip|domainset|ip)/([A-Za-z0-9_.-]+)$`)
	ruleflowSourcePattern = regexp.MustCompile(`^ruleflow:([A-Za-z0-9_.-]+)$`)
	skkURLPattern         = regexp.MustCompile(`^https?://ruleset\.skk\.moe/(?:List|Clash|sing-box)/(non_ip|domainset|ip)/([A-Za-z0-9_.-]+)\.(?:conf|txt|json)$`)
	ruleflowPathPattern   = regexp.MustCompile(`^/rulesets/([A-Za-z0-9_.-]+)(?:\?.*)?$`)
)

const skkRuleSetBase = "https://ruleset.skk.moe/"

type resolvedRuleSet struct {
	name     string
	behavior string // classical / domain / ipcidr
	url      string
	format   string // mihomo：text；sing-box：source / binary
}

// origin 返回规则集的来源：skk（kind、名称）、ruleflow（规则源名）或其他地址。
func (rs *universalRuleSet) origin() (kind, skkKind, name string) {
	if m := skkSourcePattern.FindStringSubmatch(rs.source); m != nil {
		return "skk", m[1], m[2]
	}
	if m := ruleflowSourcePattern.FindStringSubmatch(rs.source); m != nil {
		return "ruleflow", "", m[1]
	}
	if m := skkURLPattern.FindStringSubmatch(rs.url); m != nil {
		return "skk", m[1], m[2]
	}
	if m := ruleflowPathPattern.FindStringSubmatch(rs.url); m != nil {
		return "ruleflow", "", m[1]
	}
	return "url", "", ""
}

func (rs *universalRuleSet) resolve(target string) (resolvedRuleSet, error) {
	r := resolvedRuleSet{name: rs.name, behavior: rs.behavior}
	family := universalTargetFamily(target)
	kind, skkKind, name := rs.origin()
	switch kind {
	case "skk":
		if r.behavior == "" {
			switch {
			case skkKind == "domainset":
				r.behavior = "domain"
			case skkKind == "ip" && (name == "china_ip" || name == "china_ip_ipv6"):
				// mihomo 版的这两份是纯 IP 段
				r.behavior = "ipcidr"
			default:
				r.behavior = "classical"
			}
		}
		switch family {
		case TargetTOML, targetSurge:
			r.url = skkRuleSetBase + "List/" + skkKind + "/" + name + ".conf"
		case TargetMihomo, targetStash:
			r.url = skkRuleSetBase + "Clash/" + skkKind + "/" + name + ".txt"
			r.format = "text"
		case targetSingBox:
			r.url = skkRuleSetBase + "sing-box/" + skkKind + "/" + name + ".json"
			r.format = "source"
		}
	case "ruleflow":
		if r.behavior == "" {
			r.behavior = "classical"
		}
		switch family {
		case TargetTOML, targetSurge:
			r.url = "/rulesets/" + name + "?target=surge"
		case TargetMihomo, targetStash:
			r.url = "/rulesets/" + name + "?target=clash-classical"
			r.format = "text"
		case targetSingBox:
			r.url = "/rulesets/" + name + "?target=sing-box"
			r.format = "binary"
		}
	default:
		if r.behavior == "" {
			r.behavior = "classical"
		}
		r.url = rs.url
		switch family {
		case TargetMihomo, targetStash:
			r.format = "text"
		case targetSingBox:
			return r, fmt.Errorf("sing-box 读不了 Surge 格式的规则列表")
		}
	}
	return r, nil
}

// ---------- 规则 ----------

type universalRule struct {
	kind    string // 规范名：MATCH、DST-PORT、NETWORK、SRC-IP-CIDR…
	payload string
	policy  string
	options []string
	sub     []universalRule
	text    string
}

func isLogicalRuleKind(kind string) bool {
	return kind == "AND" || kind == "OR" || kind == "NOT"
}

// splitRuleFields 按逗号切分规则，括号里的逗号不切。
func splitRuleFields(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(parts, strings.TrimSpace(s[start:]))
}

func canonicalRuleKind(kind, payload string) string {
	k := strings.ToUpper(strings.TrimSpace(kind))
	switch k {
	case "FINAL":
		return "MATCH"
	case "DEST-PORT":
		return "DST-PORT"
	case "SRC-IP":
		return "SRC-IP-CIDR"
	case "PROTOCOL":
		switch strings.ToUpper(strings.TrimSpace(payload)) {
		case "TCP", "UDP":
			return "NETWORK"
		}
	}
	return k
}

func parseUniversalRule(text string) (universalRule, error) {
	parts := splitRuleFields(text)
	if len(parts) < 2 || parts[0] == "" {
		return universalRule{}, fmt.Errorf("规则格式无效")
	}
	kind := canonicalRuleKind(parts[0], parts[1])
	if kind == "MATCH" {
		return universalRule{kind: kind, policy: parts[1], options: parts[2:], text: text}, nil
	}
	if len(parts) < 3 || parts[2] == "" {
		return universalRule{}, fmt.Errorf("规则缺少策略")
	}
	r := universalRule{kind: kind, payload: parts[1], policy: parts[2], options: parts[3:], text: text}
	if isLogicalRuleKind(kind) {
		sub, err := parseLogicalRulePayload(parts[1])
		if err != nil {
			return r, err
		}
		if kind == "NOT" && len(sub) != 1 {
			return r, fmt.Errorf("NOT 只能包含一条子规则")
		}
		r.sub = sub
	}
	return r, nil
}

func parseLogicalRulePayload(payload string) ([]universalRule, error) {
	inner := strings.TrimSpace(payload)
	if len(inner) < 2 || inner[0] != '(' || inner[len(inner)-1] != ')' {
		return nil, fmt.Errorf("组合规则的条件要写成 ((类型,内容),(类型,内容))")
	}
	var subs []universalRule
	for _, item := range splitRuleFields(inner[1 : len(inner)-1]) {
		if len(item) < 2 || item[0] != '(' || item[len(item)-1] != ')' {
			return nil, fmt.Errorf("组合规则的条件 %q 要用括号括起来", item)
		}
		parts := splitRuleFields(item[1 : len(item)-1])
		if len(parts) < 2 {
			return nil, fmt.Errorf("组合规则的条件 %q 格式无效", item)
		}
		sub := universalRule{kind: canonicalRuleKind(parts[0], parts[1]), payload: parts[1], options: parts[2:]}
		if isLogicalRuleKind(sub.kind) {
			nested, err := parseLogicalRulePayload(parts[1])
			if err != nil {
				return nil, err
			}
			sub.sub = nested
		}
		subs = append(subs, sub)
	}
	if len(subs) == 0 {
		return nil, fmt.Errorf("组合规则没有条件")
	}
	return subs, nil
}

func (r universalRule) ruleSetNames() []string {
	var names []string
	if r.kind == "RULE-SET" {
		names = append(names, r.payload)
	}
	for _, sub := range r.sub {
		names = append(names, sub.ruleSetNames()...)
	}
	return names
}

func ruleKindSet(kinds ...string) map[string]bool {
	set := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		set[k] = true
	}
	return set
}

// universalRuleSupport 是各格式能写的规则类型（按规范名）。
var universalRuleSupport = map[string]map[string]bool{
	targetSurge: ruleKindSet("DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "IP-CIDR", "IP-CIDR6",
		"GEOIP", "IP-ASN", "RULE-SET", "USER-AGENT", "URL-REGEX", "PROCESS-NAME", "DST-PORT", "SRC-PORT", "IN-PORT",
		"SRC-IP-CIDR", "NETWORK", "PROTOCOL", "SUBNET", "DEVICE-NAME", "CELLULAR-RADIO", "HOSTNAME-TYPE", "SCRIPT",
		"AND", "OR", "NOT", "MATCH"),
	TargetMihomo: ruleKindSet("DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "DOMAIN-REGEX", "GEOSITE",
		"GEOIP", "IP-CIDR", "IP-CIDR6", "IP-SUFFIX", "IP-ASN", "SRC-GEOIP", "SRC-IP-ASN", "SRC-IP-CIDR", "SRC-IP-SUFFIX",
		"DST-PORT", "SRC-PORT", "IN-PORT", "IN-TYPE", "IN-USER", "IN-NAME", "PROCESS-PATH", "PROCESS-PATH-REGEX",
		"PROCESS-NAME", "PROCESS-NAME-REGEX", "UID", "NETWORK", "DSCP", "RULE-SET", "AND", "OR", "NOT", "MATCH"),
	targetStash: ruleKindSet("DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "GEOSITE", "GEOIP",
		"IP-CIDR", "IP-CIDR6", "IP-ASN", "SRC-IP-CIDR", "DST-PORT", "SRC-PORT", "IN-PORT", "PROCESS-PATH",
		"PROCESS-NAME", "NETWORK", "SCRIPT", "RULE-SET", "AND", "OR", "NOT", "MATCH"),
	TargetTOML: ruleKindSet("DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "IP-CIDR", "IP-CIDR6",
		"RULE-SET", "MATCH"),
	targetSingBox: ruleKindSet("DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "DOMAIN-REGEX",
		"IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR", "DST-PORT", "SRC-PORT", "PROCESS-NAME", "PROCESS-PATH", "NETWORK",
		"PROTOCOL", "RULE-SET", "AND", "OR", "NOT", "MATCH"),
}

// sing-box 嗅探得到的协议名
var singBoxProtocols = map[string]string{
	"HTTP": "http", "HTTPS": "tls", "TLS": "tls", "QUIC": "quic", "STUN": "stun", "DNS": "dns",
	"BITTORRENT": "bittorrent", "DTLS": "dtls", "SSH": "ssh", "RDP": "rdp", "NTP": "ntp",
}

// surgeBuiltinRuleSets 是 Surge 内置的规则集，不用声明。
var surgeBuiltinRuleSets = map[string]bool{"SYSTEM": true, "LAN": true}

// ---------- 翻译 ----------

type universalTranslator struct {
	t            *universalTemplate
	target       string
	family       string
	baseOverride string
	warnings     []string

	groups        []*universalGroup
	droppedGroups map[string]bool
	ruleSets      map[string]resolvedRuleSet
	skippedSets   map[string]string
	rules         []universalRule
	match         *universalRule
	usedSets      map[string]bool
}

// TranslateUniversalTemplate 把通用（TOML）模板翻译成 target 格式的原生模板，返回模板与提示。
// 结果再交给该格式原有的生成流程（写入节点、展开 __NODES__ 等）。
func TranslateUniversalTemplate(content, target string, opts UniversalOptions) (string, []string, error) {
	t, err := parseUniversalTemplate(content)
	if err != nil {
		return "", nil, err
	}
	tr := &universalTranslator{
		t:             t,
		target:        target,
		baseOverride:  strings.TrimSpace(opts.Base),
		family:        universalTargetFamily(target),
		droppedGroups: map[string]bool{},
		ruleSets:      map[string]resolvedRuleSet{},
		skippedSets:   map[string]string{},
		usedSets:      map[string]bool{},
	}
	if _, ok := universalRuleSupport[tr.family]; !ok {
		return "", nil, fmt.Errorf("通用模板不能生成 %s 格式", target)
	}
	if err := tr.prepare(); err != nil {
		return "", nil, err
	}

	var out string
	switch tr.family {
	case TargetTOML:
		out, err = tr.toTOML()
	case targetSurge:
		out, err = tr.toSurge(opts.Load)
	case TargetMihomo, targetStash:
		out, err = tr.toYAML(opts.Load)
	case targetSingBox:
		out, err = tr.toSingBox(opts.Load)
	}
	if err != nil {
		return "", tr.warnings, err
	}
	return out, tr.warnings, nil
}

func (tr *universalTranslator) warnf(format string, args ...interface{}) {
	tr.warnings = append(tr.warnings, fmt.Sprintf(format, args...))
}

func (tr *universalTranslator) prepare() error {
	for _, g := range tr.t.groups {
		if universalApplies(g.only, g.except, tr.target) {
			tr.groups = append(tr.groups, g)
		} else {
			tr.droppedGroups[g.name] = true
		}
	}

	declared := map[string]bool{}
	for _, rs := range tr.t.ruleSets {
		declared[rs.name] = true
		if !universalApplies(rs.only, rs.except, tr.target) {
			tr.skippedSets[rs.name] = "不用于这个格式"
			continue
		}
		resolved, err := rs.resolve(tr.target)
		if err != nil {
			tr.skippedSets[rs.name] = err.Error()
			continue
		}
		tr.ruleSets[rs.name] = resolved
	}

	for _, entry := range tr.t.rules {
		if !universalApplies(entry.only, entry.except, tr.target) {
			continue
		}
		r, err := parseUniversalRule(entry.text)
		if err != nil {
			return fmt.Errorf("规则 %q: %w", entry.text, err)
		}
		if tr.match != nil {
			tr.warnf("规则 %s 在 MATCH 之后，不会生效，已去掉", entry.text)
			continue
		}
		if tr.droppedGroups[r.policy] {
			// 分组用 only / except 排除了这个格式，指向它的规则随之去掉
			continue
		}
		if reason := tr.unsupportedReason(r); reason != "" {
			tr.warnf("规则 %s：%s，已去掉", entry.text, reason)
			continue
		}
		if reason := tr.missingRuleSet(r, declared); reason != "" {
			tr.warnf("规则 %s：%s，已去掉", entry.text, reason)
			continue
		}
		for _, name := range r.ruleSetNames() {
			tr.usedSets[name] = true
		}
		if r.kind == "MATCH" {
			m := r
			tr.match = &m
			continue
		}
		tr.rules = append(tr.rules, r)
	}
	return nil
}

func (tr *universalTranslator) unsupportedReason(r universalRule) string {
	support := universalRuleSupport[tr.family]
	if !support[r.kind] {
		return "这个格式不支持 " + r.kind + " 规则"
	}
	if tr.family == targetSingBox && r.kind == "PROTOCOL" {
		if _, ok := singBoxProtocols[strings.ToUpper(r.payload)]; !ok {
			return "sing-box 不支持 PROTOCOL," + r.payload
		}
	}
	for _, sub := range r.sub {
		if reason := tr.unsupportedReason(sub); reason != "" {
			return reason
		}
	}
	return ""
}

func (tr *universalTranslator) missingRuleSet(r universalRule, declared map[string]bool) string {
	for _, name := range r.ruleSetNames() {
		if _, ok := tr.ruleSets[name]; ok {
			continue
		}
		if surgeBuiltinRuleSets[name] && !declared[name] {
			if tr.family == targetSurge {
				continue
			}
			return "规则集 " + name + " 是 Surge 内置的"
		}
		if reason, ok := tr.skippedSets[name]; ok {
			return "规则集 " + name + " " + reason
		}
		return "规则集 " + name + " 没有在 [[rule_sets]] 里声明"
	}
	return ""
}

// policy 把策略名换成该格式认识的写法。
func (tr *universalTranslator) policy(p string) string {
	up := strings.ToUpper(p)
	switch tr.family {
	case TargetTOML:
		if strings.HasPrefix(up, "REJECT") {
			return "REJECT"
		}
	case TargetMihomo, targetStash:
		if up == "REJECT-NO-DROP" || up == "REJECT-TINYGIF" {
			return "REJECT"
		}
	}
	return p
}

func (tr *universalTranslator) ruleOptions(options []string) []string {
	switch tr.family {
	case targetSurge:
		return options
	case TargetMihomo, targetStash:
		var kept []string
		for _, o := range options {
			if strings.EqualFold(o, "no-resolve") {
				kept = append(kept, "no-resolve")
			}
		}
		return kept
	default:
		return nil
	}
}

func (tr *universalTranslator) kindName(kind string) string {
	if tr.family == targetSurge {
		switch kind {
		case "MATCH":
			return "FINAL"
		case "DST-PORT":
			return "DEST-PORT"
		case "NETWORK":
			return "PROTOCOL"
		case "SRC-IP-CIDR":
			return "SRC-IP"
		}
	}
	return kind
}

// ruleCondition 写出规则的条件部分（类型,内容），用于文本格式。
func (tr *universalTranslator) ruleCondition(r universalRule) string {
	if isLogicalRuleKind(r.kind) {
		parts := make([]string, 0, len(r.sub))
		for _, sub := range r.sub {
			parts = append(parts, "("+tr.ruleCondition(sub)+")")
		}
		return r.kind + ",(" + strings.Join(parts, ",") + ")"
	}
	if r.kind == "RULE-SET" && tr.family == targetSurge {
		if rs, ok := tr.ruleSets[r.payload]; ok {
			kind := "RULE-SET"
			if rs.behavior == "domain" {
				kind = "DOMAIN-SET"
			}
			return kind + "," + rs.url
		}
	}
	payload := r.payload
	if r.kind == "NETWORK" && tr.family != targetSurge {
		payload = strings.ToUpper(payload)
	}
	return tr.kindName(r.kind) + "," + payload
}

func (tr *universalTranslator) ruleLine(r universalRule) string {
	parts := []string{tr.ruleCondition(r), tr.policy(r.policy)}
	parts = append(parts, tr.ruleOptions(r.options)...)
	return strings.Join(parts, ",")
}

func (tr *universalTranslator) matchLine() string {
	if tr.match == nil {
		return ""
	}
	parts := []string{tr.kindName("MATCH"), tr.policy(tr.match.policy)}
	parts = append(parts, tr.ruleOptions(tr.match.options)...)
	return strings.Join(parts, ",")
}

// groupFields 返回分组在该格式下的字段：通用字段，加上该格式的专属字段；成员里去掉不用于该格式的分组。
func (tr *universalTranslator) groupFields(g *universalGroup) map[string]interface{} {
	fields := make(map[string]interface{}, len(g.fields))
	for k, v := range g.fields {
		fields[k] = v
	}
	aliases := universalTargetAliases(tr.target)
	for i := len(aliases) - 1; i >= 0; i-- {
		for k, v := range g.perTarget[aliases[i]] {
			fields[k] = v
		}
	}
	members, _ := stringArray(fields, "proxies")
	kept := make([]string, 0, len(members))
	for _, m := range members {
		if !tr.droppedGroups[m] {
			kept = append(kept, m)
		}
	}
	fields["proxies"] = interfaceList(kept)
	return fields
}

func interfaceList(values []string) []interface{} {
	out := make([]interface{}, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// usedRuleSets 按声明顺序返回要输出的规则集：被规则引用的，加上 extra 里的（基础配置引用的）。
func (tr *universalTranslator) usedRuleSets(extra map[string]bool) []resolvedRuleSet {
	var out []resolvedRuleSet
	for _, rs := range tr.t.ruleSets {
		resolved, ok := tr.ruleSets[rs.name]
		if !ok || !(tr.usedSets[rs.name] || extra[rs.name]) {
			continue
		}
		out = append(out, resolved)
	}
	return out
}

func (tr *universalTranslator) ruleSetOptions(name string) map[string]interface{} {
	aliases := universalTargetAliases(tr.target)
	for _, alias := range aliases {
		if settings, ok := tr.t.targets[alias]; ok {
			if opts, ok := settings["rule_set_options"].(map[string]interface{}); ok {
				return substituteRuleSetName(opts, name).(map[string]interface{})
			}
		}
	}
	return nil
}

func substituteRuleSetName(v interface{}, name string) interface{} {
	switch value := v.(type) {
	case string:
		return strings.ReplaceAll(value, "{name}", name)
	case map[string]interface{}:
		out := make(map[string]interface{}, len(value))
		for k, item := range value {
			out[k] = substituteRuleSetName(item, name)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(value))
		for i, item := range value {
			out[i] = substituteRuleSetName(item, name)
		}
		return out
	default:
		return v
	}
}

// loadBase 读取该格式的基础配置：配置策略指定的优先，其次是模板 [targets] 里写的，都没有时用 fallback。
func (tr *universalTranslator) loadBase(load TemplateLoader, fallback string) (string, error) {
	name := tr.baseOverride
	for _, alias := range universalTargetAliases(tr.target) {
		if name != "" {
			break
		}
		if settings, ok := tr.t.targets[alias]; ok {
			if base, _ := settings["base"].(string); strings.TrimSpace(base) != "" {
				name = strings.TrimSpace(base)
				break
			}
		}
	}
	if name == "" {
		return fallback, nil
	}
	if load == nil {
		return "", fmt.Errorf("无法读取基础配置 %s", name)
	}
	content, baseTarget, err := load(name)
	if err != nil {
		return "", fmt.Errorf("读取基础配置 %s 失败: %w", name, err)
	}
	if !universalBaseCompatible(tr.family, baseTarget) {
		return "", fmt.Errorf("基础配置 %s 是 %s 格式，不能用于 %s", name, baseTarget, tr.target)
	}
	return content, nil
}

// universalBaseCompatible：mihomo 与 Stash 的基础配置同为 YAML，可以互用；其余只用同格式的。
func universalBaseCompatible(family, baseTarget string) bool {
	baseFamily := universalTargetFamily(baseTarget)
	switch family {
	case TargetMihomo, targetStash:
		return baseFamily == TargetMihomo || baseFamily == targetStash
	default:
		return baseFamily == family
	}
}

// ---------- TOML ----------

func (tr *universalTranslator) toTOML() (string, error) {
	out := map[string]interface{}{}
	for k, v := range tr.t.doc {
		switch k {
		case "targets", "groups", "rule_sets", "rules":
			continue
		}
		out[k] = v
	}

	rules := make([]interface{}, 0, len(tr.rules)+1)
	for _, r := range tr.rules {
		rules = append(rules, tr.ruleLine(r))
	}
	if line := tr.matchLine(); line != "" {
		rules = append(rules, line)
	}
	out["rules"] = rules

	var sets []interface{}
	for _, rs := range tr.t.ruleSets {
		resolved, ok := tr.ruleSets[rs.name]
		if !ok || !tr.usedSets[rs.name] {
			continue
		}
		item := map[string]interface{}{}
		for k, v := range rs.extra {
			item[k] = v
		}
		item["name"] = rs.name
		item["url"] = resolved.url
		sets = append(sets, item)
	}
	if len(sets) > 0 {
		out["rule_sets"] = sets
	}

	var groups []interface{}
	for _, g := range tr.groups {
		fields := tr.groupFields(g)
		fields["name"] = g.name
		if kind, _ := fields["kind"].(string); kind == "fallback" || kind == "load-balance" {
			tr.warnf("分组 %s：TOML 没有 %s，按 url-test 处理", g.name, kind)
			fields["kind"] = "url-test"
		}
		groups = append(groups, fields)
	}
	if len(groups) > 0 {
		out["groups"] = groups
	}

	data, err := toml.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("输出 TOML 模板失败: %w", err)
	}
	return string(data), nil
}

// ---------- Surge ----------

const defaultSurgeBase = `[General]
loglevel = notify
dns-server = 8.8.8.8, 114.114.114.114

[Proxy]
__NODES__
`

func (tr *universalTranslator) toSurge(load TemplateLoader) (string, error) {
	base, err := tr.loadBase(load, defaultSurgeBase)
	if err != nil {
		return "", err
	}
	groupNames := map[string]bool{}
	groupLines := make([]string, 0, len(tr.groups))
	for _, g := range tr.groups {
		groupNames[g.name] = true
		groupLines = append(groupLines, tr.surgeGroupLine(g))
	}
	ruleLines := make([]string, 0, len(tr.rules))
	for _, r := range tr.rules {
		ruleLines = append(ruleLines, tr.ruleLine(r))
	}
	return tr.mergeSurgeBase(base, groupLines, groupNames, ruleLines, tr.matchLine()), nil
}

func (tr *universalTranslator) surgeGroupLine(g *universalGroup) string {
	fields := tr.groupFields(g)
	kind, _ := fields["kind"].(string)
	parts := []string{kind}
	members, _ := stringArray(fields, "proxies")
	parts = append(parts, members...)
	for _, key := range []string{"filter", "exclude-filter"} {
		pattern, _ := fields[key].(string)
		if pattern == "" {
			continue
		}
		if strings.Contains(pattern, ",") {
			tr.warnf("分组 %s：Surge 分组的 %s 不能带逗号", g.name, key)
		}
		if key == "filter" {
			key = "policy-regex-filter"
		}
		parts = append(parts, key+"="+pattern)
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		switch k {
		case "name", "kind", "proxies", "filter", "exclude-filter", "selected":
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		value := surgeParamValue(fields[k])
		if strings.Contains(value, ",") {
			tr.warnf("分组 %s：Surge 的参数值不能带逗号，%s 已去掉", g.name, k)
			continue
		}
		parts = append(parts, k+"="+value)
	}
	return g.name + " = " + strings.Join(parts, ", ")
}

func surgeParamValue(v interface{}) string {
	switch value := v.(type) {
	case bool:
		return strconv.FormatBool(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case string:
		return value
	default:
		return fmt.Sprint(value)
	}
}

func isSurgeSectionHeader(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")
}

// mergeSurgeBase 把分组和规则并入基础配置：模板的分组在前（同名以模板为准），
// 基础配置自己的规则在前、模板的规则在后，FINAL 用模板的。
func (tr *universalTranslator) mergeSurgeBase(base string, groupLines []string, groupNames map[string]bool, ruleLines []string, matchLine string) string {
	type section struct {
		header string
		lines  []string
	}
	lines := strings.Split(strings.ReplaceAll(base, "\r\n", "\n"), "\n")
	sections := []section{{}}
	for _, line := range lines {
		if isSurgeSectionHeader(line) {
			sections = append(sections, section{header: strings.TrimSpace(line)})
			continue
		}
		sections[len(sections)-1].lines = append(sections[len(sections)-1].lines, line)
	}

	has := map[string]bool{}
	var out []string
	var baseFinal string
	for _, s := range sections {
		if s.header != "" {
			has[s.header] = true
			out = append(out, s.header)
		}
		switch s.header {
		case "[Proxy Group]":
			out = append(out, groupLines...)
			for _, line := range s.lines {
				trimmed := strings.TrimSpace(line)
				if trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ";") {
					if name, ok := surgePolicyName(line); ok && groupNames[name] {
						tr.warnf("基础配置里的分组 %s 与模板同名，以模板为准", name)
						continue
					}
				}
				out = append(out, line)
			}
		case "[Rule]":
			var kept []string
			for _, line := range s.lines {
				trimmed := strings.TrimSpace(line)
				upper := strings.ToUpper(trimmed)
				if strings.HasPrefix(upper, "FINAL,") || strings.HasPrefix(upper, "MATCH,") {
					baseFinal = trimmed
					continue
				}
				kept = append(kept, line)
			}
			for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
				kept = kept[:len(kept)-1]
			}
			out = append(out, kept...)
			out = append(out, ruleLines...)
			out = appendSurgeFinal(out, matchLine, baseFinal)
			out = append(out, "")
		default:
			out = append(out, s.lines...)
		}
	}
	if !has["[Proxy]"] {
		out = append(out, "", "[Proxy]", "__NODES__")
	}
	if !has["[Proxy Group]"] {
		out = append(out, "", "[Proxy Group]")
		out = append(out, groupLines...)
	}
	if !has["[Rule]"] {
		out = append(out, "", "[Rule]")
		out = append(out, ruleLines...)
		out = appendSurgeFinal(out, matchLine, "")
	}
	return strings.Join(out, "\n") + "\n"
}

func appendSurgeFinal(out []string, matchLine, baseFinal string) []string {
	switch {
	case matchLine != "":
		return append(out, matchLine)
	case baseFinal != "":
		return append(out, baseFinal)
	}
	return out
}

// ---------- mihomo / Stash ----------

func (tr *universalTranslator) toYAML(load TemplateLoader) (string, error) {
	base, err := tr.loadBase(load, "")
	if err != nil {
		return "", err
	}
	var doc yaml.Node
	if strings.TrimSpace(base) != "" {
		if err := yaml.Unmarshal([]byte(base), &doc); err != nil {
			return "", fmt.Errorf("解析基础配置失败: %w", err)
		}
	}
	mapping := yamlMappingNode(&doc)
	if mapping == nil {
		mapping = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping}}
	}

	// 分组：模板的在前，基础配置里不同名的保留在后
	groupNames := map[string]bool{}
	groups := make([]interface{}, 0, len(tr.groups))
	for _, g := range tr.groups {
		groupNames[g.name] = true
		groups = append(groups, tr.yamlGroup(g))
	}
	if node := yamlFindInMapping(mapping, "proxy-groups"); node != nil {
		var baseGroups []interface{}
		if err := node.Decode(&baseGroups); err != nil {
			return "", fmt.Errorf("基础配置的 proxy-groups 格式无效: %w", err)
		}
		for _, item := range baseGroups {
			if m, ok := item.(map[string]interface{}); ok {
				if name, _ := m["name"].(string); groupNames[name] {
					tr.warnf("基础配置里的分组 %s 与模板同名，以模板为准", name)
					continue
				}
			}
			groups = append(groups, item)
		}
	}
	if err := setYAMLValue(mapping, "proxy-groups", groups); err != nil {
		return "", err
	}

	// 规则：基础配置自己的在前，模板的在后，MATCH 用模板的
	var baseRules []string
	if node := yamlFindInMapping(mapping, "rules"); node != nil {
		if err := node.Decode(&baseRules); err != nil {
			return "", fmt.Errorf("基础配置的 rules 格式无效: %w", err)
		}
	}
	baseRefs := map[string]bool{}
	rules := make([]string, 0, len(baseRules)+len(tr.rules)+1)
	baseMatch := ""
	for _, line := range baseRules {
		parts := splitRuleFields(line)
		if strings.EqualFold(parts[0], "MATCH") {
			baseMatch = line
			continue
		}
		if strings.EqualFold(parts[0], "RULE-SET") && len(parts) > 1 {
			baseRefs[parts[1]] = true
		}
		rules = append(rules, line)
	}
	for _, r := range tr.rules {
		rules = append(rules, tr.ruleLine(r))
	}
	if line := tr.matchLine(); line != "" {
		rules = append(rules, line)
	} else if baseMatch != "" {
		rules = append(rules, baseMatch)
	}

	// 规则集：基础配置自己的保留，模板的同名覆盖
	providers := map[string]interface{}{}
	if node := yamlFindInMapping(mapping, "rule-providers"); node != nil {
		if err := node.Decode(&providers); err != nil {
			return "", fmt.Errorf("基础配置的 rule-providers 格式无效: %w", err)
		}
	}
	for _, rs := range tr.usedRuleSets(baseRefs) {
		if _, exists := providers[rs.name]; exists {
			tr.warnf("基础配置里的规则集 %s 与模板同名，以模板为准", rs.name)
		}
		provider := map[string]interface{}{
			"type":     "http",
			"behavior": rs.behavior,
			"format":   rs.format,
			"url":      rs.url,
		}
		for k, v := range tr.ruleSetOptions(rs.name) {
			provider[k] = v
		}
		providers[rs.name] = provider
	}
	if len(providers) > 0 {
		if err := setYAMLValue(mapping, "rule-providers", providers); err != nil {
			return "", err
		}
	}
	if err := setYAMLValue(mapping, "rules", rules); err != nil {
		return "", err
	}

	data, err := yaml.Marshal(&doc)
	if err != nil {
		return "", fmt.Errorf("输出模板失败: %w", err)
	}
	return string(data), nil
}

func setYAMLValue(mapping *yaml.Node, key string, value interface{}) error {
	node, err := yamlValueToNode(value)
	if err != nil {
		return fmt.Errorf("生成 %s 失败: %w", key, err)
	}
	yamlSetInMapping(mapping, key, node)
	return nil
}

func (tr *universalTranslator) yamlGroup(g *universalGroup) map[string]interface{} {
	fields := tr.groupFields(g)
	group := map[string]interface{}{"name": g.name}
	for k, v := range fields {
		switch k {
		case "kind":
			group["type"] = v
		case "selected", "name":
		case "proxies":
			members, _ := stringArray(fields, "proxies")
			list := make([]interface{}, 0, len(members))
			for _, m := range members {
				list = append(list, m)
			}
			group["proxies"] = list
		default:
			group[k] = v
		}
	}
	return group
}

// ---------- sing-box ----------

const defaultSingBoxBase = `{
  "log": {"level": "info", "timestamp": true},
  "dns": {"servers": [{"type": "local", "tag": "local"}]},
  "inbounds": [{"type": "tun", "tag": "tun-in", "address": ["172.19.0.1/30"], "auto_route": true, "strict_route": true, "stack": "system"}],
  "endpoints": "__ENDPOINTS__",
  "outbounds": ["__OUTBOUNDS__", {"type": "direct", "tag": "DIRECT"}],
  "route": {
    "auto_detect_interface": true,
    "default_domain_resolver": "local",
    "rules": [{"action": "sniff"}, {"protocol": "dns", "action": "hijack-dns"}]
  }
}`

var bareSingBoxPlaceholder = regexp.MustCompile(`(^|[^"])(__OUTBOUNDS__|__ENDPOINTS__)([^"]|$)`)

func (tr *universalTranslator) toSingBox(load TemplateLoader) (string, error) {
	base, err := tr.loadBase(load, defaultSingBoxBase)
	if err != nil {
		return "", err
	}
	root := map[string]interface{}{}
	quoted := bareSingBoxPlaceholder.ReplaceAllString(base, `$1"$2"$3`)
	if err := json.Unmarshal([]byte(stripJSON5(quoted)), &root); err != nil {
		return "", fmt.Errorf("解析基础配置失败: %w", err)
	}

	// 出站：模板的分组在前，然后是节点占位与基础配置自己的出站（同名以模板为准）
	baseOutbounds, _ := root["outbounds"].([]interface{})
	baseTags := map[string]bool{}
	hasPlaceholder := false
	for _, item := range baseOutbounds {
		switch v := item.(type) {
		case string:
			if v == "__OUTBOUNDS__" {
				hasPlaceholder = true
			}
		case map[string]interface{}:
			if tag, _ := v["tag"].(string); tag != "" {
				baseTags[tag] = true
			}
		}
	}
	groupTags := map[string]bool{}
	outbounds := make([]interface{}, 0, len(tr.groups)+len(baseOutbounds)+2)
	for _, g := range tr.groups {
		groupTags[g.name] = true
		outbounds = append(outbounds, tr.singBoxGroup(g, baseTags))
	}
	if !hasPlaceholder {
		outbounds = append(outbounds, "__OUTBOUNDS__")
	}
	for _, item := range baseOutbounds {
		if m, ok := item.(map[string]interface{}); ok {
			if tag, _ := m["tag"].(string); groupTags[tag] {
				tr.warnf("基础配置里的出站 %s 与模板分组同名，以模板为准", tag)
				continue
			}
		}
		outbounds = append(outbounds, item)
	}
	if !baseTags["DIRECT"] {
		outbounds = append(outbounds, map[string]interface{}{"type": "direct", "tag": "DIRECT"})
	}
	root["outbounds"] = outbounds
	if _, ok := root["endpoints"]; !ok {
		root["endpoints"] = "__ENDPOINTS__"
	}

	route, _ := root["route"].(map[string]interface{})
	if route == nil {
		route = map[string]interface{}{}
	}

	// 规则：基础配置自己的在前（嗅探、DNS 劫持这类），模板的在后
	baseRules, _ := route["rules"].([]interface{})
	rules := append([]interface{}{}, baseRules...)
	var translated []map[string]interface{}
	for _, r := range tr.rules {
		rule, err := tr.singBoxRule(r)
		if err != nil {
			tr.warnf("规则 %s：%s，已去掉", r.text, err.Error())
			continue
		}
		tr.singBoxAction(rule, r.policy)
		translated = appendSingBoxRule(translated, rule)
	}
	for _, rule := range translated {
		rules = append(rules, rule)
	}
	if len(rules) > 0 {
		route["rules"] = rules
	}
	if tr.match != nil {
		if strings.HasPrefix(strings.ToUpper(tr.match.policy), "REJECT") {
			tr.warnf("sing-box 的兜底只能是出站，MATCH,%s 已去掉", tr.match.policy)
		} else {
			route["final"] = tr.match.policy
		}
	}

	// 规则集：被规则引用的，加上基础配置里（DNS 规则、路由规则）引用的
	baseRefs := map[string]bool{}
	collectSingBoxRuleSetRefs(route["rules"], baseRefs)
	if dns, ok := root["dns"].(map[string]interface{}); ok {
		collectSingBoxRuleSetRefs(dns["rules"], baseRefs)
	}
	templateSets := tr.usedRuleSets(baseRefs)
	templateSetNames := map[string]bool{}
	for _, rs := range templateSets {
		templateSetNames[rs.name] = true
	}
	baseSets, _ := route["rule_set"].([]interface{})
	baseSetTags := map[string]bool{}
	sets := make([]interface{}, 0, len(baseSets)+len(templateSets))
	for _, item := range baseSets {
		if m, ok := item.(map[string]interface{}); ok {
			tag, _ := m["tag"].(string)
			if templateSetNames[tag] {
				tr.warnf("基础配置里的规则集 %s 与模板同名，以模板为准", tag)
				continue
			}
			baseSetTags[tag] = true
		}
		sets = append(sets, item)
	}
	for _, rs := range templateSets {
		entry := map[string]interface{}{"type": "remote", "tag": rs.name, "format": rs.format, "url": rs.url}
		for k, v := range tr.ruleSetOptions(rs.name) {
			entry[k] = v
		}
		sets = append(sets, entry)
	}
	for name := range baseRefs {
		if !templateSetNames[name] && !baseSetTags[name] {
			if reason, ok := tr.skippedSets[name]; ok {
				tr.warnf("基础配置引用的规则集 %s %s", name, reason)
			}
		}
	}
	if len(sets) > 0 {
		route["rule_set"] = sets
	}
	root["route"] = route

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return "", fmt.Errorf("输出模板失败: %w", err)
	}
	return buf.String(), nil
}

func (tr *universalTranslator) singBoxGroup(g *universalGroup, baseTags map[string]bool) map[string]interface{} {
	fields := tr.groupFields(g)
	out := map[string]interface{}{"tag": g.name}
	kind, _ := fields["kind"].(string)
	switch kind {
	case "select":
		out["type"] = "selector"
	case "url-test":
		out["type"] = "urltest"
	default:
		tr.warnf("分组 %s：sing-box 没有 %s，按 urltest 处理", g.name, kind)
		out["type"] = "urltest"
	}
	members, _ := stringArray(fields, "proxies")
	outbounds := make([]interface{}, 0, len(members))
	for _, m := range members {
		if strings.HasPrefix(strings.ToUpper(m), "REJECT") && !baseTags[m] {
			tr.warnf("分组 %s：sing-box 没有 %s 出站，已去掉", g.name, m)
			continue
		}
		outbounds = append(outbounds, m)
	}
	out["outbounds"] = outbounds
	for k, v := range fields {
		switch k {
		case "kind", "proxies", "name":
		case "selected":
			out["default"] = v
		case "interval":
			out["interval"] = singBoxDuration(v)
		default:
			out[k] = v
		}
	}
	return out
}

// singBoxDuration 把秒数写成 sing-box 的时长；本来就是字符串的原样保留。
func singBoxDuration(v interface{}) interface{} {
	var seconds int64
	switch value := v.(type) {
	case int64:
		seconds = value
	case float64:
		seconds = int64(value)
	default:
		return v
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%ds", seconds)
}

func (tr *universalTranslator) singBoxRule(r universalRule) (map[string]interface{}, error) {
	list := func(key, value string) map[string]interface{} {
		return map[string]interface{}{key: []interface{}{value}}
	}
	switch r.kind {
	case "DOMAIN":
		return list("domain", r.payload), nil
	case "DOMAIN-SUFFIX":
		return list("domain_suffix", strings.TrimPrefix(r.payload, ".")), nil
	case "DOMAIN-KEYWORD":
		return list("domain_keyword", r.payload), nil
	case "DOMAIN-WILDCARD":
		return list("domain_regex", wildcardToRegex(r.payload)), nil
	case "DOMAIN-REGEX":
		return list("domain_regex", r.payload), nil
	case "IP-CIDR", "IP-CIDR6":
		return list("ip_cidr", r.payload), nil
	case "SRC-IP-CIDR":
		return list("source_ip_cidr", r.payload), nil
	case "DST-PORT", "SRC-PORT":
		key, rangeKey := "port", "port_range"
		if r.kind == "SRC-PORT" {
			key, rangeKey = "source_port", "source_port_range"
		}
		if from, to, ok := strings.Cut(r.payload, "-"); ok {
			return list(rangeKey, strings.TrimSpace(from)+":"+strings.TrimSpace(to)), nil
		}
		port, err := strconv.Atoi(strings.TrimSpace(r.payload))
		if err != nil {
			return nil, fmt.Errorf("端口 %s 无效", r.payload)
		}
		return map[string]interface{}{key: []interface{}{port}}, nil
	case "PROCESS-NAME":
		return list("process_name", r.payload), nil
	case "PROCESS-PATH":
		return list("process_path", r.payload), nil
	case "NETWORK":
		return list("network", strings.ToLower(r.payload)), nil
	case "PROTOCOL":
		return list("protocol", singBoxProtocols[strings.ToUpper(r.payload)]), nil
	case "RULE-SET":
		return list("rule_set", r.payload), nil
	case "AND", "OR":
		subs := make([]interface{}, 0, len(r.sub))
		for _, sub := range r.sub {
			m, err := tr.singBoxRule(sub)
			if err != nil {
				return nil, err
			}
			subs = append(subs, m)
		}
		return map[string]interface{}{"type": "logical", "mode": strings.ToLower(r.kind), "rules": subs}, nil
	case "NOT":
		m, err := tr.singBoxRule(r.sub[0])
		if err != nil {
			return nil, err
		}
		m["invert"] = true
		return m, nil
	}
	return nil, fmt.Errorf("sing-box 不支持 %s 规则", r.kind)
}

func (tr *universalTranslator) singBoxAction(rule map[string]interface{}, policy string) {
	switch strings.ToUpper(policy) {
	case "REJECT", "REJECT-TINYGIF":
		rule["action"] = "reject"
	case "REJECT-DROP":
		rule["action"] = "reject"
		rule["method"] = "drop"
	case "REJECT-NO-DROP":
		rule["action"] = "reject"
		rule["no_drop"] = true
	default:
		rule["outbound"] = policy
	}
}

var singBoxActionKeys = map[string]bool{"action": true, "outbound": true, "method": true, "no_drop": true}

// appendSingBoxRule 追加一条规则；与上一条只差同一个列表字段、动作相同时合并成一条（同一字段内是“或”）。
func appendSingBoxRule(rules []map[string]interface{}, rule map[string]interface{}) []map[string]interface{} {
	if len(rules) == 0 {
		return append(rules, rule)
	}
	prev := rules[len(rules)-1]
	key, ok := singleSingBoxCondition(rule)
	prevKey, prevOK := singleSingBoxCondition(prev)
	if !ok || !prevOK || key != prevKey {
		return append(rules, rule)
	}
	for k := range singBoxActionKeys {
		if fmt.Sprint(prev[k]) != fmt.Sprint(rule[k]) {
			return append(rules, rule)
		}
	}
	prevList, _ := prev[key].([]interface{})
	list, _ := rule[key].([]interface{})
	prev[key] = append(prevList, list...)
	return rules
}

func singleSingBoxCondition(rule map[string]interface{}) (string, bool) {
	key := ""
	for k, v := range rule {
		if singBoxActionKeys[k] {
			continue
		}
		if key != "" {
			return "", false
		}
		if _, ok := v.([]interface{}); !ok {
			return "", false
		}
		key = k
	}
	return key, key != ""
}

func collectSingBoxRuleSetRefs(v interface{}, refs map[string]bool) {
	switch value := v.(type) {
	case []interface{}:
		for _, item := range value {
			collectSingBoxRuleSetRefs(item, refs)
		}
	case map[string]interface{}:
		for k, item := range value {
			if k == "rule_set" {
				switch names := item.(type) {
				case string:
					refs[names] = true
				case []interface{}:
					for _, n := range names {
						if s, ok := n.(string); ok {
							refs[s] = true
						}
					}
				}
				continue
			}
			collectSingBoxRuleSetRefs(item, refs)
		}
	}
}

func wildcardToRegex(pattern string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	return b.String()
}

// UniversalBaseNames 返回通用模板 [targets.<格式>] base 引用的基础配置名称；模板解析失败时返回 nil。
func UniversalBaseNames(content string) []string {
	t, err := parseUniversalTemplate(content)
	if err != nil {
		return nil
	}
	seen := map[string]struct{}{}
	var names []string
	for _, settings := range t.targets {
		base, _ := settings["base"].(string)
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		if _, ok := seen[base]; !ok {
			seen[base] = struct{}{}
			names = append(names, base)
		}
	}
	sort.Strings(names)
	return names
}
