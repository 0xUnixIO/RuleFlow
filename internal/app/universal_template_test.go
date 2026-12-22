package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const universalTestTemplate = `
version = 1
name = "RuleFlow"
mode = "rule"
rules = [
  "RULE-SET,home,🏠 Home,no-resolve",
  { rule = "RULE-SET,home,DIRECT", only = "toml" },
  { rule = "AND,((PROTOCOL,UDP),(DEST-PORT,443)),REJECT-NO-DROP", except = ["toml"] },
  "RULE-SET,reject_drop,REJECT-DROP,pre-matching",
  "RULE-SET,cdn_domainset,🚀 Proxy,extended-matching",
  "DOMAIN-SUFFIX,stripe.com,🚀 Proxy",
  "DOMAIN-SUFFIX,stripecdn.com,🚀 Proxy",
  "RULE-SET,need_direct,DIRECT",
  "RULE-SET,domestic,DIRECT",
  "RULE-SET,SYSTEM,DIRECT",
  "GEOIP,CN,DIRECT,no-resolve",
  "RULE-SET,china_ip,DIRECT",
  "FINAL,🚀 Proxy,dns-failed",
]

[targets.surge]
base = "surge-base"

[targets.sing-box]
base = "singbox-base"
rule_set_options = { update_interval = "1d", http_client = { detour = "🚀 Proxy" } }

[targets.mihomo]
base = "mihomo-base"
rule_set_options = { interval = 86400, path = "./ruleset/{name}.txt" }

[[rule_sets]]
name = "home"
url = "/rulesets/wireguard_home?target=surge"
[[rule_sets]]
name = "reject_drop"
url = "https://ruleset.skk.moe/List/non_ip/reject-drop.conf"
[[rule_sets]]
name = "cdn_domainset"
source = "skk:domainset/cdn"
[[rule_sets]]
name = "need_direct"
source = "ruleflow:need_direct"
[[rule_sets]]
name = "domestic"
url = "https://ruleset.skk.moe/List/non_ip/domestic.conf"
[[rule_sets]]
name = "china_ip"
url = "https://ruleset.skk.moe/List/ip/china_ip.conf"
[[rule_sets]]
name = "unused"
url = "https://ruleset.skk.moe/List/non_ip/global.conf"

[[groups]]
name = "🚀 Proxy"
kind = "select"
proxies = ["⚡ Auto", "🏠 Home", "🧪 Lab", "__NODES__"]

[[groups]]
name = "⚡ Auto"
kind = "url-test"
proxies = ["__NODES__"]
filter = '🇺🇸|🇯🇵'
exclude-filter = '测试'
url = "http://cp.cloudflare.com/generate_204"
interval = 600

[[groups]]
name = "🏠 Home"
kind = "select"
proxies = ["__NODES__"]
filter = 'wireguard-home'
except = ["toml"]
[groups.mihomo]
hidden = true

[[groups]]
name = "🧪 Lab"
kind = "select"
proxies = ["__NODES__"]
filter = '(?i)nyx'
only = ["toml"]
`

const universalSurgeBase = `[General]
loglevel = notify

[Proxy]
__NODES__

[Proxy Group]
🚀 Proxy = select, DIRECT
📦 Extra = select, DIRECT

[Rule]
SRC-IP,192.168.100.178,DIRECT
FINAL,DIRECT

[MITM]
hostname = example.com
`

const universalMihomoBase = `mixed-port: 7890
dns:
  enable: true
  enhanced-mode: fake-ip
proxy-groups:
  - name: 📦 Extra
    type: select
    proxies: [DIRECT]
rule-providers:
  own:
    type: http
    behavior: classical
    format: text
    url: https://example.com/own.txt
rules:
  - RULE-SET,own,DIRECT
  - MATCH,DIRECT
`

const universalSingBoxBase = `{
  // 注释
  "log": {"level": "warn"},
  "dns": {
    "servers": [{"type": "local", "tag": "local"}],
    "rules": [{"rule_set": ["domestic"], "server": "local"}]
  },
  "endpoints": "__ENDPOINTS__",
  "outbounds": ["__OUTBOUNDS__", {"type": "direct", "tag": "DIRECT"}, {"type": "block", "tag": "REJECT"}],
  "route": {
    "rules": [{"action": "sniff"}, {"protocol": "dns", "action": "hijack-dns"}],
    "final": "DIRECT"
  }
}`

func universalTestLoader(t *testing.T) TemplateLoader {
	t.Helper()
	bases := map[string][2]string{
		"surge-base":   {universalSurgeBase, "surge"},
		"mihomo-base":  {universalMihomoBase, "mihomo"},
		"singbox-base": {universalSingBoxBase, "sing-box"},
	}
	return func(name string) (string, string, error) {
		b, ok := bases[name]
		if !ok {
			return "", "", fmt.Errorf("没有这个模板")
		}
		return b[0], b[1], nil
	}
}

func universalTestNodes() []*ProxyNode {
	return []*ProxyNode{
		{Protocol: "ss", Name: "🇺🇸 US 1", Server: "us.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
		{Protocol: "ss", Name: "🇯🇵 JP 测试", Server: "jp.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
		{Protocol: "ss", Name: "🇭🇰 HK 1", Server: "hk.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
	}
}

func translateForTest(t *testing.T, target string) (string, []string) {
	t.Helper()
	out, warnings, err := TranslateUniversalTemplate(universalTestTemplate, target, UniversalOptions{Load: universalTestLoader(t)})
	if err != nil {
		t.Fatalf("翻译 %s 失败: %v", target, err)
	}
	return out, warnings
}

func hasWarning(warnings []string, parts ...string) bool {
	for _, w := range warnings {
		ok := true
		for _, p := range parts {
			if !strings.Contains(w, p) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func TestUniversalTemplateToTOML(t *testing.T) {
	native, warnings := translateForTest(t, TargetTOML)
	out, err := BuildTOMLFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatalf("生成 TOML 失败: %v\n%s", err, native)
	}
	for _, want := range []string{
		`"RULE-SET,home,DIRECT"`,
		`"RULE-SET,reject_drop,REJECT"`,
		`"RULE-SET,cdn_domainset,🚀 Proxy"`,
		`"MATCH,🚀 Proxy"`,
		`url = 'https://ruleset.skk.moe/List/domainset/cdn.conf'`,
		`url = '/rulesets/need_direct?target=surge'`,
		`name = "🧪 Lab"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("TOML 缺少 %s\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"🏠 Home", "AND,", "GEOIP", "SYSTEM", "targets", "unused", "only", "pre-matching", "no-resolve"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("TOML 不应包含 %s\n%s", unwanted, out)
		}
	}
	if !hasWarning(warnings, "GEOIP") || !hasWarning(warnings, "SYSTEM", "Surge 内置") {
		t.Errorf("缺少提示: %v", warnings)
	}
	if hasWarning(warnings, "🏠 Home") {
		t.Errorf("指向被排除分组的规则应直接去掉，不用提示: %v", warnings)
	}
}

// 没有用到通用写法的 TOML 模板，经过翻译后的输出与直接生成完全相同。
func TestUniversalTemplateKeepsPlainTOMLOutput(t *testing.T) {
	plain := `version = 1
name = "RuleFlow"
mode = "rule"
rules = [
  "RULE-SET,lan,DIRECT",
  "DOMAIN-SUFFIX,example.com,🚀 Proxy",
  "MATCH,🚀 Proxy",
]

[[rule_sets]]
name = "lan"
url = "https://ruleset.skk.moe/List/non_ip/lan.conf"

[[groups]]
name = "🚀 Proxy"
kind = "select"
proxies = ["⚡ Auto", "__NODES__"]

[[groups]]
name = "⚡ Auto"
kind = "url-test"
proxies = ["__NODES__"]
filter = '^(?!.*测试)'
`
	direct, err := BuildTOMLFromTemplateContent(universalTestNodes(), plain)
	if err != nil {
		t.Fatal(err)
	}
	native, warnings, err := TranslateUniversalTemplate(plain, TargetTOML, UniversalOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) > 0 {
		t.Errorf("不应有提示: %v", warnings)
	}
	translated, err := BuildTOMLFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatal(err)
	}
	if translated != direct {
		t.Errorf("翻译后输出变了\n--- 直接\n%s\n--- 翻译\n%s", direct, translated)
	}
}

func TestUniversalTemplateToSurge(t *testing.T) {
	native, warnings := translateForTest(t, "surge")
	out, err := BuildSurgeFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatalf("生成 Surge 失败: %v\n%s", err, native)
	}
	for _, want := range []string{
		"🚀 Proxy = select, ⚡ Auto, 🏠 Home, 🇺🇸 US 1, 🇯🇵 JP 测试, 🇭🇰 HK 1",
		"⚡ Auto = url-test, 🇺🇸 US 1, interval=600, url=http://cp.cloudflare.com/generate_204",
		"🏠 Home = select, DIRECT",
		"📦 Extra = select, DIRECT",
		"RULE-SET,/rulesets/wireguard_home?target=surge,🏠 Home,no-resolve",
		"AND,((PROTOCOL,UDP),(DEST-PORT,443)),REJECT-NO-DROP",
		"RULE-SET,https://ruleset.skk.moe/List/non_ip/reject-drop.conf,REJECT-DROP,pre-matching",
		"DOMAIN-SET,https://ruleset.skk.moe/List/domainset/cdn.conf,🚀 Proxy,extended-matching",
		"RULE-SET,SYSTEM,DIRECT",
		"GEOIP,CN,DIRECT,no-resolve",
		"FINAL,🚀 Proxy,dns-failed",
		"[MITM]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Surge 缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "🧪 Lab") || strings.Contains(out, "FINAL,DIRECT") || strings.Contains(out, "🚀 Proxy = select, DIRECT") {
		t.Errorf("Surge 输出有不该有的内容\n%s", out)
	}
	// 基础配置自己的规则在模板规则之前
	if strings.Index(out, "SRC-IP,192.168.100.178") > strings.Index(out, "RULE-SET,/rulesets/wireguard_home") {
		t.Errorf("基础配置的规则应在前\n%s", out)
	}
	if !hasWarning(warnings, "🚀 Proxy", "以模板为准") {
		t.Errorf("缺少同名分组提示: %v", warnings)
	}
}

func TestUniversalTemplateToMihomo(t *testing.T) {
	native, warnings := translateForTest(t, TargetMihomo)
	out, err := BuildYAMLFromTemplateContent(universalTestNodes(), native, TargetMihomo)
	if err != nil {
		t.Fatalf("生成 mihomo 失败: %v\n%s", err, native)
	}
	var cfg struct {
		MixedPort int                               `yaml:"mixed-port"`
		Groups    []map[string]interface{}          `yaml:"proxy-groups"`
		Providers map[string]map[string]interface{} `yaml:"rule-providers"`
		Rules     []string                          `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.MixedPort != 7890 {
		t.Errorf("基础配置的设置丢了\n%s", out)
	}
	wantRules := []string{
		"RULE-SET,own,DIRECT",
		"RULE-SET,home,🏠 Home,no-resolve",
		"AND,((NETWORK,UDP),(DST-PORT,443)),REJECT",
		"RULE-SET,reject_drop,REJECT-DROP",
		"RULE-SET,cdn_domainset,🚀 Proxy",
		"DOMAIN-SUFFIX,stripe.com,🚀 Proxy",
		"DOMAIN-SUFFIX,stripecdn.com,🚀 Proxy",
		"RULE-SET,need_direct,DIRECT",
		"RULE-SET,domestic,DIRECT",
		"GEOIP,CN,DIRECT,no-resolve",
		"RULE-SET,china_ip,DIRECT",
		"MATCH,🚀 Proxy",
	}
	if strings.Join(cfg.Rules, "\n") != strings.Join(wantRules, "\n") {
		t.Errorf("规则不对\n得到:\n%s\n期望:\n%s", strings.Join(cfg.Rules, "\n"), strings.Join(wantRules, "\n"))
	}
	checkProvider := func(name, behavior, url string) {
		p, ok := cfg.Providers[name]
		if !ok {
			t.Errorf("缺少规则集 %s", name)
			return
		}
		if p["behavior"] != behavior || p["url"] != url || p["format"] != "text" {
			t.Errorf("规则集 %s 不对: %v", name, p)
		}
	}
	checkProvider("cdn_domainset", "domain", "https://ruleset.skk.moe/Clash/domainset/cdn.txt")
	checkProvider("china_ip", "ipcidr", "https://ruleset.skk.moe/Clash/ip/china_ip.txt")
	checkProvider("need_direct", "classical", "/rulesets/need_direct?target=clash-classical")
	checkProvider("own", "classical", "https://example.com/own.txt")
	if cfg.Providers["domestic"]["path"] != "./ruleset/domestic.txt" || cfg.Providers["domestic"]["interval"] != 86400 {
		t.Errorf("rule_set_options 没生效: %v", cfg.Providers["domestic"])
	}
	if _, ok := cfg.Providers["unused"]; ok {
		t.Errorf("没被引用的规则集不应输出")
	}
	groups := map[string]map[string]interface{}{}
	for _, g := range cfg.Groups {
		groups[g["name"].(string)] = g
	}
	if groups["🏠 Home"]["hidden"] != true {
		t.Errorf("分组专属字段没生效: %v", groups["🏠 Home"])
	}
	if fmt.Sprint(groups["⚡ Auto"]["proxies"]) != "[🇺🇸 US 1]" {
		t.Errorf("filter / exclude-filter 不对: %v", groups["⚡ Auto"]["proxies"])
	}
	if _, ok := groups["📦 Extra"]; !ok {
		t.Errorf("基础配置的分组丢了")
	}
	if _, ok := groups["🧪 Lab"]; ok {
		t.Errorf("only = toml 的分组不应出现")
	}
	if hasWarning(warnings, "GEOIP") {
		t.Errorf("mihomo 支持 GEOIP: %v", warnings)
	}
}

func TestUniversalTemplateToStashUsesMihomoBaseOnlyWhenNamed(t *testing.T) {
	native, _ := translateForTest(t, "stash")
	if strings.Contains(native, "mixed-port") {
		t.Errorf("stash 没有指定基础配置，不应用 mihomo 的\n%s", native)
	}
	out, err := BuildYAMLFromTemplateContent(universalTestNodes(), native, "stash")
	if err != nil {
		t.Fatalf("生成 Stash 失败: %v\n%s", err, native)
	}
	if !strings.Contains(out, "RULE-SET,reject_drop,REJECT-DROP") || strings.Contains(out, "hidden") {
		t.Errorf("Stash 输出不对\n%s", out)
	}
}

func TestUniversalTemplateToSingBox(t *testing.T) {
	native, warnings := translateForTest(t, "sing-box")
	out, err := BuildSingBoxFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatalf("生成 sing-box 失败: %v\n%s", err, native)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	route := cfg["route"].(map[string]interface{})
	if route["final"] != "🚀 Proxy" {
		t.Errorf("final 不对: %v", route["final"])
	}
	rules, _ := json.Marshal(route["rules"])
	for _, want := range []string{
		`{"action":"sniff"}`,
		`{"outbound":"🏠 Home","rule_set":["home"]}`,
		`{"action":"reject","mode":"and","no_drop":true,"rules":[{"network":["udp"]},{"port":[443]}],"type":"logical"}`,
		`{"action":"reject","method":"drop","rule_set":["reject_drop"]}`,
		`{"domain_suffix":["stripe.com","stripecdn.com"],"outbound":"🚀 Proxy"}`,
		// SYSTEM、GEOIP 去掉后三条相邻，合并成一条
		`{"outbound":"DIRECT","rule_set":["need_direct","domestic","china_ip"]}`,
	} {
		if !strings.Contains(string(rules), want) {
			t.Errorf("sing-box 规则缺少 %s\n%s", want, rules)
		}
	}
	sets := map[string]map[string]interface{}{}
	for _, item := range route["rule_set"].([]interface{}) {
		m := item.(map[string]interface{})
		sets[m["tag"].(string)] = m
	}
	if sets["cdn_domainset"]["url"] != "https://ruleset.skk.moe/sing-box/domainset/cdn.json" || sets["cdn_domainset"]["format"] != "source" {
		t.Errorf("skk 规则集不对: %v", sets["cdn_domainset"])
	}
	if sets["need_direct"]["format"] != "binary" || sets["need_direct"]["url"] != "/rulesets/need_direct?target=sing-box" {
		t.Errorf("本服务规则集不对: %v", sets["need_direct"])
	}
	if sets["domestic"]["update_interval"] != "1d" {
		t.Errorf("rule_set_options 没生效: %v", sets["domestic"])
	}
	if _, ok := sets["unused"]; ok {
		t.Errorf("没被引用的规则集不应输出")
	}
	outbounds := map[string]map[string]interface{}{}
	for _, item := range cfg["outbounds"].([]interface{}) {
		m := item.(map[string]interface{})
		outbounds[m["tag"].(string)] = m
	}
	auto := outbounds["⚡ Auto"]
	if auto["type"] != "urltest" || auto["interval"] != "10m" || fmt.Sprint(auto["outbounds"]) != "[🇺🇸 US 1]" {
		t.Errorf("url-test 分组不对: %v", auto)
	}
	if _, ok := outbounds["🇺🇸 US 1"]; !ok {
		t.Errorf("节点没写进出站")
	}
	if !hasWarning(warnings, "GEOIP") || !hasWarning(warnings, "SYSTEM") {
		t.Errorf("缺少提示: %v", warnings)
	}
}

func TestUniversalTemplateDefaultBases(t *testing.T) {
	tpl := `rules = ["DOMAIN,example.com,🚀 Proxy", "MATCH,DIRECT"]
[[groups]]
name = "🚀 Proxy"
proxies = ["__NODES__"]
`
	for _, target := range UniversalCheckTargets {
		native, _, err := TranslateUniversalTemplate(tpl, target, UniversalOptions{})
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		var out string
		switch target {
		case TargetTOML:
			out, err = BuildTOMLFromTemplateContent(universalTestNodes(), native)
		case "surge":
			out, err = BuildSurgeFromTemplateContent(universalTestNodes(), native)
		case "sing-box":
			out, err = BuildSingBoxFromTemplateContent(universalTestNodes(), native)
		default:
			out, err = BuildYAMLFromTemplateContent(universalTestNodes(), native, target)
		}
		if err != nil {
			t.Fatalf("%s 生成失败: %v\n%s", target, err, native)
		}
		// TOML 只写得出 anytls、ss2022 等节点，测试节点写不进去
		if !strings.Contains(out, "example.com") || (target != TargetTOML && !strings.Contains(out, "US 1")) {
			t.Errorf("%s 输出不完整\n%s", target, out)
		}
	}
}

func TestUniversalTemplateErrors(t *testing.T) {
	cases := map[string]string{
		"不认识":        "[targets.clash]\nbase = \"x\"\n",
		"不能用于 surge": "[targets.surge]\nbase = \"mihomo-base\"\n",
		"没有这个模板":     "[targets.surge]\nbase = \"missing\"\n",
		"source":     "[[rule_sets]]\nname = \"a\"\nsource = \"github:x\"\n",
		"重复声明":       "[[rule_sets]]\nname = \"a\"\nurl = \"https://a\"\n[[rule_sets]]\nname = \"a\"\nurl = \"https://b\"\n",
		"kind":       "[[groups]]\nname = \"g\"\nkind = \"relay\"\n",
		"组合规则":       "rules = [\"AND,(DOMAIN,a),DIRECT\"]\n",
		"缺少策略":       "rules = [\"DOMAIN,a\"]\n",
		"不认识的字段":     "rules = [{ rule = \"DOMAIN,a,DIRECT\", on = \"surge\" }]\n",
	}
	for want, tpl := range cases {
		_, _, err := TranslateUniversalTemplate(tpl, "surge", UniversalOptions{Load: universalTestLoader(t)})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: 期望错误包含 %q，得到 %v", tpl, want, err)
		}
	}
}

func TestUniversalTemplateRawURLRuleSetSkippedForSingBox(t *testing.T) {
	tpl := `rules = ["RULE-SET,custom,DIRECT", "MATCH,DIRECT"]
[[rule_sets]]
name = "custom"
url = "https://example.com/list.conf"
`
	native, warnings, err := TranslateUniversalTemplate(tpl, "sing-box", UniversalOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(native, "example.com") || !hasWarning(warnings, "custom", "sing-box 读不了") {
		t.Errorf("sing-box 不应使用 Surge 格式的规则列表: %v\n%s", warnings, native)
	}
	surge, _, err := TranslateUniversalTemplate(tpl, "surge", UniversalOptions{})
	if err != nil || !strings.Contains(surge, "RULE-SET,https://example.com/list.conf,DIRECT") {
		t.Errorf("Surge 应原样使用: %v\n%s", err, surge)
	}
}

func TestNodeNameFilterExclude(t *testing.T) {
	names := []string{"🇺🇸 US", "🇯🇵 JP 测试", "🇯🇵 JP", "WireGuard home"}
	pick := func(include, exclude string) []string {
		return expandGroupMembers([]string{"__NODES__"}, nodeNameFilter(include, exclude), names, map[string]struct{}{}, false)
	}
	if got := fmt.Sprint(pick("🇺🇸|🇯🇵", "测试")); got != "[🇺🇸 US 🇯🇵 JP]" {
		t.Errorf("filter + exclude-filter: %s", got)
	}
	if got := fmt.Sprint(pick("", "(?i)wireguard")); got != "[🇺🇸 US 🇯🇵 JP 测试 🇯🇵 JP]" {
		t.Errorf("只有 exclude-filter: %s", got)
	}
}

// YAML 模板的 exclude-filter 由服务端处理（与文档一致），不再原样输出。
func TestYAMLTemplateExcludeFilter(t *testing.T) {
	tpl := "proxy-groups:\n  - name: G\n    type: select\n    filter: \"🇺🇸|🇯🇵\"\n    exclude-filter: 测试\n    proxies: [__NODES__]\nrules:\n  - MATCH,G\n"
	out, err := BuildYAMLFromTemplateContent(universalTestNodes(), tpl, TargetMihomo)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "exclude-filter") || strings.Contains(out, "JP 测试\n          -") {
		t.Errorf("exclude-filter 没处理\n%s", out)
	}
	var cfg struct {
		Groups []struct {
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(cfg.Groups[0].Proxies) != "[🇺🇸 US 1]" {
		t.Errorf("成员不对: %v", cfg.Groups[0].Proxies)
	}
}

func TestSurgeGroupWithoutMembersGetsDirect(t *testing.T) {
	out, err := BuildSurgeFromTemplateContent(universalTestNodes(), "[Proxy]\n__NODES__\n\n[Proxy Group]\nLab = select, __NODES__, policy-regex-filter=nyx, url=http://x\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Lab = select, DIRECT, url=http://x") {
		t.Errorf("空分组应补 DIRECT\n%s", out)
	}
}

// 仓库里的参考模板要能生成所有格式。
func TestReferenceTOMLTemplateBuildsForAllTargets(t *testing.T) {
	data, err := os.ReadFile("../../template/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range UniversalCheckTargets {
		native, _, err := TranslateUniversalTemplate(string(data), target, UniversalOptions{})
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		switch target {
		case TargetTOML:
			_, err = BuildTOMLFromTemplateContent(universalTestNodes(), native)
		case "surge":
			_, err = BuildSurgeFromTemplateContent(universalTestNodes(), native)
		case "sing-box":
			_, err = BuildSingBoxFromTemplateContent(universalTestNodes(), native)
		default:
			_, err = BuildYAMLFromTemplateContent(universalTestNodes(), native, target)
		}
		if err != nil {
			t.Fatalf("%s 生成失败: %v\n%s", target, err, native)
		}
	}
}

// 配置策略指定的基础配置优先于模板里写的。
func TestUniversalTemplateBaseOverride(t *testing.T) {
	load := universalTestLoader(t)
	native, _, err := TranslateUniversalTemplate(universalTestTemplate, "stash", UniversalOptions{Load: load, Base: "mihomo-base"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(native, "mixed-port: 7890") {
		t.Errorf("没有用策略指定的基础配置\n%s", native)
	}
	if _, _, err := TranslateUniversalTemplate(universalTestTemplate, "surge", UniversalOptions{Load: load, Base: "singbox-base"}); err == nil || !strings.Contains(err.Error(), "不能用于 surge") {
		t.Errorf("格式不符的基础配置应报错: %v", err)
	}
}

func TestUniversalBaseNames(t *testing.T) {
	got := UniversalBaseNames("[targets.surge]\nbase = \"S\"\n[targets.mihomo]\nbase = \"Y\"\n[targets.stash]\nbase = \"Y\"\n[targets.sing-box]\nrule_set_options = { a = 1 }\n")
	if fmt.Sprint(got) != "[S Y]" {
		t.Errorf("got %v", got)
	}
	if UniversalBaseNames("not = [toml") != nil {
		t.Error("解析失败应返回 nil")
	}
}
