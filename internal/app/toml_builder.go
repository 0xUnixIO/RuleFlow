package app

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// TOML 目标使用原生 TOML 模板。模板就是最终配置本身，服务端只做三件事：
//   - 把订阅节点写进 [[nodes]]（命名与其他目标一致，TOML 表达不了的节点类型不写）；
//   - 展开 [[groups]] 成员里的 __NODES__ 与 filter，丢掉不存在的成员；
//   - 去掉引用了不存在策略的规则。
//
// 其余内容（规则、规则集、其他配置表）原样输出，服务端不需要理解它们；
// /rulesets/ 路径在进入这里之前已补成完整地址。

// defaultTOMLTemplate 是没有指定模板时使用的内置模板。
const defaultTOMLTemplate = `version = 1
name = "RuleFlow"
mode = "rule"
rules = [
  "DOMAIN-SUFFIX,local,DIRECT",
  "IP-CIDR,127.0.0.0/8,DIRECT",
  "IP-CIDR,172.16.0.0/12,DIRECT",
  "IP-CIDR,192.168.0.0/16,DIRECT",
  "IP-CIDR,10.0.0.0/8,DIRECT",
  "DOMAIN-SUFFIX,cn,DIRECT",
  "DOMAIN-KEYWORD,-cn,DIRECT",
  "MATCH,🚀 节点选择",
]

[[groups]]
name = "🚀 节点选择"
kind = "select"
proxies = ["♻️ 自动选择", "DIRECT", "__NODES__"]

[[groups]]
name = "♻️ 自动选择"
kind = "url-test"
proxies = ["__NODES__"]
`

// BuildTOMLFromDefaultTemplate 用内置模板生成 TOML 配置。
func BuildTOMLFromDefaultTemplate(nodes []*ProxyNode) (string, error) {
	return BuildTOMLFromTemplateContent(nodes, defaultTOMLTemplate)
}

// BuildTOMLFromTemplateContent 用原生 TOML 模板生成 TOML 配置。
func BuildTOMLFromTemplateContent(nodes []*ProxyNode, templateContent string) (string, error) {
	doc := map[string]interface{}{}
	if err := toml.Unmarshal([]byte(templateContent), &doc); err != nil {
		return "", fmt.Errorf("解析 TOML 模板失败: %w", err)
	}

	// 节点：命名与其他目标一致；表达不了的类型不写，后面的分组展开也只看写出的节点。
	proxies, _ := buildProxies(nodes)
	var nodesOut strings.Builder
	nodeNames := make([]string, 0, len(proxies))
	for i := range proxies {
		if writeTOMLNode(&nodesOut, &proxies[i]) {
			nodeNames = append(nodeNames, proxies[i].Name)
		}
	}

	// 模板里自带的静态节点保留在前面。
	templateNodes, err := tableArray(doc, "nodes")
	if err != nil {
		return "", err
	}
	known := make(map[string]struct{}, len(nodeNames))
	for _, n := range nodeNames {
		known[n] = struct{}{}
	}
	// Tailscale 通往自己的网络，不是上网的出口：只进用 filter 点名要它的分组，不混进没写 filter 的 __NODES__。
	// 模板里手写的同名节点让位给「节点」页里的，那里才有 auth-key。
	var tailscaleNames []string
	for i, node := range nodes {
		if node.Protocol != ProtocolTailscale {
			continue
		}
		name := ensureNodeName(node, i)
		writeTOMLTailscaleNode(&nodesOut, node, name)
		tailscaleNames = append(tailscaleNames, name)
		known[name] = struct{}{}
		templateNodes = slices.DeleteFunc(templateNodes, func(n map[string]interface{}) bool {
			return n["name"] == name
		})
	}
	for _, n := range templateNodes {
		if name, _ := n["name"].(string); name != "" {
			known[name] = struct{}{}
		}
	}

	groups, err := tableArray(doc, "groups")
	if err != nil {
		return "", err
	}
	for _, g := range groups {
		if name, _ := g["name"].(string); name != "" {
			known[name] = struct{}{}
		}
	}

	var groupsOut strings.Builder
	for _, g := range groups {
		if err := writeTemplateGroup(&groupsOut, g, nodeNames, tailscaleNames, known); err != nil {
			return "", err
		}
	}

	rules, err := stringArray(doc, "rules")
	if err != nil {
		return "", err
	}
	rules = pruneTOMLRules(rules, known)

	delete(doc, "nodes")
	delete(doc, "groups")
	delete(doc, "rules")

	// TOML 要求顶层键值写在所有表之前：先写普通键（version、name、mode 优先），再写 rules，
	// 然后是模板里的其他表，最后是节点与分组。
	head := map[string]interface{}{}
	tables := map[string]interface{}{}
	for k, v := range doc {
		if isTableValue(v) {
			tables[k] = v
		} else {
			head[k] = v
		}
	}
	if _, ok := head["version"]; !ok {
		head["version"] = int64(1)
	}

	var out strings.Builder
	for _, k := range []string{"version", "name", "mode"} {
		if v, ok := head[k]; ok {
			if err := writeTOMLKeyValue(&out, k, v); err != nil {
				return "", err
			}
			delete(head, k)
		}
	}
	for _, k := range sortedKeys(head) {
		if err := writeTOMLKeyValue(&out, k, head[k]); err != nil {
			return "", err
		}
	}
	out.WriteString("rules = [\n")
	for _, r := range rules {
		out.WriteString("  ")
		out.WriteString(strconv.Quote(r))
		out.WriteString(",\n")
	}
	out.WriteString("]\n\n")

	if len(tables) > 0 {
		data, err := toml.Marshal(tables)
		if err != nil {
			return "", fmt.Errorf("输出模板配置失败: %w", err)
		}
		out.Write(data)
		out.WriteString("\n")
	}
	if len(templateNodes) > 0 {
		data, err := toml.Marshal(map[string]interface{}{"nodes": templateNodes})
		if err != nil {
			return "", fmt.Errorf("输出模板节点失败: %w", err)
		}
		out.Write(data)
		out.WriteString("\n")
	}
	out.WriteString(nodesOut.String())
	out.WriteString(groupsOut.String())
	return out.String(), nil
}

// groupNodeMatcher 编译分组里的节点名正则（filter / exclude-filter），没写时返回 nil。
func groupNodeMatcher(g map[string]interface{}, key string) (func(string) bool, error) {
	pattern, _ := g[key].(string)
	if strings.TrimSpace(pattern) == "" {
		return nil, nil
	}
	matcher, err := compileNodeNameMatcher(pattern)
	if err != nil {
		return nil, fmt.Errorf("%s 无效: %w", key, err)
	}
	return matcher, nil
}

// writeTemplateGroup 写出一个模板分组：展开成员，确定 selected，去掉服务端专用的 filter / exclude-filter，
// 其余字段原样保留。
func writeTemplateGroup(buf *strings.Builder, g map[string]interface{}, nodeNames, tailscaleNames []string, known map[string]struct{}) error {
	name, _ := g["name"].(string)
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("TOML 模板中有分组缺少 name")
	}
	kind, _ := g["kind"].(string)
	if kind == "" {
		kind = "select"
	}
	rawMembers, err := stringArray(g, "proxies")
	if err != nil {
		return fmt.Errorf("分组 %s: %w", name, err)
	}
	include, err := groupNodeMatcher(g, "filter")
	if err != nil {
		return fmt.Errorf("分组 %s: %w", name, err)
	}
	if include != nil {
		nodeNames = slices.Concat(nodeNames, tailscaleNames)
	}
	exclude, err := groupNodeMatcher(g, "exclude-filter")
	if err != nil {
		return fmt.Errorf("分组 %s: %w", name, err)
	}
	var filter func(string) bool
	if include != nil || exclude != nil {
		filter = func(n string) bool {
			return (include == nil || include(n)) && (exclude == nil || !exclude(n))
		}
	}
	members := expandGroupMembers(rawMembers, filter, nodeNames, known, kind == "select" || kind == "url-test")

	selected, _ := g["selected"].(string)
	if !containsString(members, selected) {
		selected = members[0]
	}

	buf.WriteString("[[groups]]\n")
	fmt.Fprintf(buf, "name = %s\n", strconv.Quote(name))
	fmt.Fprintf(buf, "kind = %s\n", strconv.Quote(kind))
	buf.WriteString("proxies = [")
	for i, p := range members {
		if i > 0 {
			buf.WriteString(", ")
		}
		buf.WriteString(strconv.Quote(p))
	}
	buf.WriteString("]\n")
	fmt.Fprintf(buf, "selected = %s\n", strconv.Quote(selected))

	extra := make(map[string]interface{})
	for k, v := range g {
		switch k {
		case "name", "kind", "proxies", "selected", "filter", "exclude-filter":
			continue
		}
		if isTableValue(v) {
			return fmt.Errorf("分组 %s 的字段 %s 不能是表", name, k)
		}
		extra[k] = v
	}
	for _, k := range sortedKeys(extra) {
		if err := writeTOMLKeyValue(buf, k, extra[k]); err != nil {
			return err
		}
	}
	buf.WriteString("\n")
	return nil
}

// pruneTOMLRules 去掉策略不存在的规则（例如引用了一个因没有节点而没有写出的节点名）。
func pruneTOMLRules(rules []string, known map[string]struct{}) []string {
	pruned := make([]string, 0, len(rules))
	for _, rule := range rules {
		policy := tomlRulePolicy(rule)
		if policy == "" || builtInProxyName(policy) {
			pruned = append(pruned, rule)
			continue
		}
		if _, ok := known[policy]; ok {
			pruned = append(pruned, rule)
		}
	}
	return pruned
}

// tomlRulePolicy 取出规则的策略名：MATCH 取第二段，其他取最后一段，跳过末尾的 no-resolve 这类选项。
func tomlRulePolicy(rule string) string {
	parts := strings.Split(rule, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) < 2 {
		return ""
	}
	if kind := strings.ToUpper(parts[0]); kind == "MATCH" || kind == "FINAL" {
		return parts[1]
	}
	end := len(parts)
	for end > 2 && isRuleOption(parts[end-1]) {
		end--
	}
	return parts[end-1]
}

func isRuleOption(s string) bool {
	switch strings.ToLower(s) {
	case "no-resolve", "extended-matching", "pre-matching", "src":
		return true
	}
	return false
}

// tableArray 读取一个表数组（[[key]]），不存在时返回空。
func tableArray(doc map[string]interface{}, key string) ([]map[string]interface{}, error) {
	raw, ok := doc[key]
	if !ok {
		return nil, nil
	}
	list, ok := raw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("TOML 模板中 %s 应为 [[%s]] 表数组", key, key)
	}
	out := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		table, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("TOML 模板中 %s 应为 [[%s]] 表数组", key, key)
		}
		out = append(out, table)
	}
	return out, nil
}

// stringArray 读取一个字符串数组，不存在时返回空。
func stringArray(doc map[string]interface{}, key string) ([]string, error) {
	raw, ok := doc[key]
	if !ok {
		return nil, nil
	}
	list, ok := raw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("%s 应为字符串数组", key)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s 应为字符串数组", key)
		}
		out = append(out, s)
	}
	return out, nil
}

// isTableValue 判断一个值在 TOML 中是否要写成表（[key] 或 [[key]]）。
func isTableValue(v interface{}) bool {
	switch t := v.(type) {
	case map[string]interface{}:
		return true
	case []interface{}:
		if len(t) == 0 {
			return false
		}
		for _, item := range t {
			if _, ok := item.(map[string]interface{}); !ok {
				return false
			}
		}
		return true
	}
	return false
}

func writeTOMLKeyValue(buf *strings.Builder, key string, value interface{}) error {
	data, err := toml.Marshal(map[string]interface{}{key: value})
	if err != nil {
		return fmt.Errorf("输出 %s 失败: %w", key, err)
	}
	buf.Write(data)
	return nil
}

func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// writeTOMLNode 写出 TOML 支持的节点（tsubasa、nyx、anytls、ss2022），其余类型返回 false。
func writeTOMLNode(buf *strings.Builder, p *Proxy) bool {
	if p == nil || p.Name == "" || p.Server == "" || p.Port <= 0 || p.Password == "" {
		return false
	}
	var out strings.Builder
	out.WriteString("[[nodes]]\n")
	fmt.Fprintf(&out, "name = %s\n", strconv.Quote(p.Name))
	fmt.Fprintf(&out, "server = %s\n", strconv.Quote(p.Server))
	fmt.Fprintf(&out, "port = %d\n", p.Port)

	switch strings.ToLower(strings.TrimSpace(p.Type)) {
	case ProtocolTsubasa:
		out.WriteString("type = \"tsubasa\"\n")
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(p.Password))
		fmt.Fprintf(&out, "fec = %t\n", boolOr(p.FEC, true))
		fmt.Fprintf(&out, "harq = %t\n", boolOr(p.HARQ, true))
		fmt.Fprintf(&out, "obfs = %t\n", boolOr(p.Obfs, false))
		fmt.Fprintf(&out, "pq = %t\n", boolOr(p.PQ, true))
		if p.Paths > 1 {
			fmt.Fprintf(&out, "paths = %d\n", p.Paths)
		}
		if p.Look != "" && p.SNI != "" {
			fmt.Fprintf(&out, "look = %s\nsni = %s\n", strconv.Quote(p.Look), strconv.Quote(p.SNI))
		}
	case ProtocolNyx:
		out.WriteString("type = \"nyx\"\n")
		fmt.Fprintf(&out, "psk = %s\n", strconv.Quote(p.Password))
		writeTOMLTLS(&out, p)
	case "anytls":
		out.WriteString("type = \"anytls\"\n")
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(p.Password))
		writeTOMLTLS(&out, p)
	case "ss", "shadowsocks":
		if !strings.HasPrefix(p.Cipher, "2022-") {
			return false
		}
		out.WriteString("type = \"ss2022\"\n")
		fmt.Fprintf(&out, "method = %s\n", strconv.Quote(p.Cipher))
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(p.Password))
	default:
		return false
	}

	out.WriteString("\n")
	buf.WriteString(out.String())
	return true
}

// writeTOMLTailscaleNode 写出 Tailscale 节点。没有 auth-key 时，客户端会要求在浏览器里批准设备。
func writeTOMLTailscaleNode(out *strings.Builder, node *ProxyNode, name string) {
	cfg := extractTailscaleConfig(node)
	fmt.Fprintf(out, "[[nodes]]\nname = %s\ntype = \"tailscale\"\n", strconv.Quote(name))
	if cfg.AuthKey != "" {
		fmt.Fprintf(out, "auth_key = %s\n", strconv.Quote(cfg.AuthKey))
	}
	if cfg.ControlURL != "" {
		fmt.Fprintf(out, "control_url = %s\n", strconv.Quote(cfg.ControlURL))
	}
	// 客户端连这台机器来测延迟。
	if u, err := url.Parse(cfg.TestURL); err == nil && u.Hostname() != "" {
		port := u.Port()
		if port == "" {
			port = "80"
		}
		fmt.Fprintf(out, "test = %s\n", strconv.Quote(net.JoinHostPort(u.Hostname(), port)))
	}
	out.WriteString("\n")
}

func writeTOMLTLS(out *strings.Builder, p *Proxy) {
	sni := p.SNI
	if sni == "" {
		sni = p.Servername
	}
	if sni != "" {
		fmt.Fprintf(out, "sni = %s\n", strconv.Quote(sni))
	}
	if p.SkipCertVerify {
		out.WriteString("insecure = true\n")
	}
}

func boolOr(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}
