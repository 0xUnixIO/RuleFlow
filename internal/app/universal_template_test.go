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

[dns]
servers = ["https://223.5.5.5/dns-query", "223.6.6.6"]
bootstrap = ["119.29.29.29"]
proxy_servers = ["https://cloudflare-dns.com/dns-query"]
system = ["corp.example", "+.intra.example"]
real_ip = ["github.com"]

[dns.hosts]
"router.lan" = "192.168.1.1"
"dns.alidns.com" = ["223.5.5.5", "223.6.6.6"]
"*-local.corp.example" = "127.0.0.1"
"cdn.example" = "cdn.example.cdn.cloudflare.net"

[[dns.rules]]
domain = "doh.pub"
server = "119.29.29.29"

[[dns.rules]]
rule_set = "domestic"
server = "https://doh.pub/dns-query"
except = ["toml"]

[targets.sing-box]
rule_set_options = { update_interval = "1d", http_client = { detour = "🚀 Proxy" } }

[targets.mihomo]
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

func translateForTest(t *testing.T, target string) (string, []string) {
	t.Helper()
	out, warnings, err := TranslateUniversalTemplate(universalTestTemplate, target)
	if err != nil {
		t.Fatalf("翻译 %s 失败: %v", target, err)
	}
	return out, warnings
}

func buildForTarget(target, native string) (string, error) {
	switch target {
	case TargetTOML:
		return BuildTOMLFromTemplateContent(universalTestNodes(), native)
	case "surge":
		return BuildSurgeFromTemplateContent(universalTestNodes(), native)
	case "sing-box":
		return BuildSingBoxFromTemplateContent(universalTestNodes(), native)
	default:
		return BuildYAMLFromTemplateContent(universalTestNodes(), native, target)
	}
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
		`[dns]`,
		`'doh.pub'`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("TOML 缺少 %s\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"🏠 Home", "AND,", "GEOIP", "SYSTEM", "targets", "unused", "only", "except", "pre-matching", "no-resolve", "doh.pub/dns-query"} {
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

func TestUniversalTemplateToSurge(t *testing.T) {
	native, warnings := translateForTest(t, "surge")
	out, err := BuildSurgeFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatalf("生成 Surge 失败: %v\n%s", err, native)
	}
	for _, want := range []string{
		"[General]",
		"always-real-ip = *.lan, *.local, corp.example, *.corp.example, intra.example, *.intra.example, github.com, *.github.com",
		"dns-server = 119.29.29.29, 223.6.6.6, system",
		"encrypted-dns-server = https://223.5.5.5/dns-query",
		"🚀 Proxy = select, ⚡ Auto, 🏠 Home, 🇺🇸 US 1, 🇯🇵 JP 测试, 🇭🇰 HK 1",
		"⚡ Auto = url-test, 🇺🇸 US 1, interval=600, url=http://cp.cloudflare.com/generate_204",
		"🏠 Home = select, DIRECT",
		"RULE-SET,/rulesets/wireguard_home?target=surge,🏠 Home,no-resolve",
		"AND,((PROTOCOL,UDP),(DEST-PORT,443)),REJECT-NO-DROP",
		"RULE-SET,https://ruleset.skk.moe/List/non_ip/reject-drop.conf,REJECT-DROP,pre-matching",
		"DOMAIN-SET,https://ruleset.skk.moe/List/domainset/cdn.conf,🚀 Proxy,extended-matching",
		"RULE-SET,SYSTEM,DIRECT",
		"GEOIP,CN,DIRECT,no-resolve",
		"FINAL,🚀 Proxy,dns-failed",
		"[Host]\ncdn.example = cdn.example.cdn.cloudflare.net\ndns.alidns.com = 223.5.5.5, 223.6.6.6\nrouter.lan = 192.168.1.1\n*-local.corp.example = 127.0.0.1\n" +
			"corp.example = server:system\n*.corp.example = server:system\nintra.example = server:system\n*.intra.example = server:system\n" +
			"doh.pub = server:119.29.29.29\n" +
			"RULE-SET:https://ruleset.skk.moe/List/non_ip/domestic.conf = server:https://doh.pub/dns-query\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Surge 缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "🧪 Lab") || strings.Contains(out, "[MITM]") || strings.Count(out, "FINAL,") != 1 {
		t.Errorf("Surge 输出有不该有的内容\n%s", out)
	}
	if len(warnings) != 0 {
		t.Errorf("Surge 不应有提示: %v", warnings)
	}
}

func TestUniversalTemplateToMihomo(t *testing.T) {
	native, warnings := translateForTest(t, TargetMihomo)
	out, err := BuildYAMLFromTemplateContent(universalTestNodes(), native, TargetMihomo)
	if err != nil {
		t.Fatalf("生成 mihomo 失败: %v\n%s", err, native)
	}
	var cfg struct {
		Port int `yaml:"port"`
		DNS  struct {
			Mode       string    `yaml:"enhanced-mode"`
			Filter     []string  `yaml:"fake-ip-filter"`
			Default    []string  `yaml:"default-nameserver"`
			Nameserver []string  `yaml:"nameserver"`
			UseHosts   bool      `yaml:"use-hosts"`
			Policy     yaml.Node `yaml:"nameserver-policy"`
		} `yaml:"dns"`
		Hosts     map[string]interface{}            `yaml:"hosts"`
		Groups    []map[string]interface{}          `yaml:"proxy-groups"`
		Providers map[string]map[string]interface{} `yaml:"rule-providers"`
		Rules     []string                          `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 7890 || cfg.DNS.Mode != "fake-ip" || !cfg.DNS.UseHosts {
		t.Errorf("内置设置不对\n%s", out)
	}
	if got := strings.Join(cfg.DNS.Filter, " "); got != "+.lan +.local +.corp.example +.intra.example +.github.com" {
		t.Errorf("fake-ip-filter 不对: %s", got)
	}
	if fmt.Sprint(cfg.DNS.Default) != "[119.29.29.29]" || fmt.Sprint(cfg.DNS.Nameserver) != "[https://223.5.5.5/dns-query 223.6.6.6]" {
		t.Errorf("DNS 服务器不对: %v %v", cfg.DNS.Default, cfg.DNS.Nameserver)
	}
	var policy []string
	for i := 0; i+1 < len(cfg.DNS.Policy.Content); i += 2 {
		policy = append(policy, cfg.DNS.Policy.Content[i].Value+"="+cfg.DNS.Policy.Content[i+1].Value)
	}
	if got := strings.Join(policy, " "); got != "+.corp.example=system +.intra.example=system doh.pub=119.29.29.29 rule-set:domestic=https://doh.pub/dns-query" {
		t.Errorf("nameserver-policy 不对: %s", got)
	}
	if len(cfg.Hosts) != 2 || cfg.Hosts["router.lan"] != "192.168.1.1" {
		t.Errorf("hosts 不对: %v", cfg.Hosts)
	}
	if !hasWarning(warnings, "cdn.example", "另一个域名") || !hasWarning(warnings, "*-local.corp.example", "整段通配") {
		t.Errorf("缺少 hosts 提示: %v", warnings)
	}
	wantRules := []string{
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
	if _, ok := groups["🧪 Lab"]; ok {
		t.Errorf("only = toml 的分组不应出现")
	}
	if hasWarning(warnings, "GEOIP") {
		t.Errorf("mihomo 支持 GEOIP: %v", warnings)
	}
}

func TestUniversalTemplateToStash(t *testing.T) {
	native, warnings := translateForTest(t, "stash")
	out, err := BuildYAMLFromTemplateContent(universalTestNodes(), native, "stash")
	if err != nil {
		t.Fatalf("生成 Stash 失败: %v\n%s", err, native)
	}
	if !strings.Contains(out, "RULE-SET,reject_drop,REJECT-DROP") || strings.Contains(out, "hidden") || strings.Contains(out, "rule-set:") {
		t.Errorf("Stash 输出不对\n%s", out)
	}
	if !hasWarning(warnings, "Stash 不支持按规则集指定 DNS") {
		t.Errorf("缺少提示: %v", warnings)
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
		`{"action":"hijack-dns","protocol":"dns"}`,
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

	dns := cfg["dns"].(map[string]interface{})
	servers, _ := json.Marshal(dns["servers"])
	for _, want := range []string{
		`{"tag":"dns_local","type":"local"}`,
		`{"server":"119.29.29.29","tag":"dns_bootstrap","type":"udp"}`,
		`{"server":"223.5.5.5","tag":"dns_direct","type":"https"}`,
		`{"detour":"🚀 Proxy","domain_resolver":"dns_bootstrap","server":"cloudflare-dns.com","tag":"dns_proxy","type":"https"}`,
		`{"predefined":{"dns.alidns.com":["223.5.5.5","223.6.6.6"],"router.lan":["192.168.1.1"]},"tag":"dns_hosts","type":"hosts"}`,
		`{"domain_resolver":"dns_bootstrap","server":"doh.pub","tag":"dns_rule_2","type":"https"}`,
	} {
		if !strings.Contains(string(servers), want) {
			t.Errorf("sing-box DNS 服务器缺少 %s\n%s", want, servers)
		}
	}
	dnsRules, _ := json.Marshal(dns["rules"])
	wantDNSRules := `[{"domain":["dns.alidns.com","router.lan"],"server":"dns_hosts"},` +
		`{"domain_suffix":["corp.example","intra.example"],"server":"dns_local"},` +
		`{"domain":["doh.pub"],"server":"dns_bootstrap"},` +
		`{"rule_set":["domestic"],"server":"dns_rule_2"},` +
		`{"rule_set":["home","cdn_domainset"],"server":"dns_proxy"},` +
		`{"domain_suffix":["stripe.com","stripecdn.com"],"server":"dns_proxy"},` +
		`{"rule_set":["need_direct","domestic"],"server":"dns_direct"}]`
	if string(dnsRules) != wantDNSRules {
		t.Errorf("sing-box DNS 规则不对\n得到: %s\n期望: %s", dnsRules, wantDNSRules)
	}
	if dns["final"] != "dns_proxy" {
		t.Errorf("DNS 兜底不对: %v", dns["final"])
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
	if !hasWarning(warnings, "GEOIP") || !hasWarning(warnings, "SYSTEM") || !hasWarning(warnings, "cdn.example", "另一个域名") {
		t.Errorf("缺少提示: %v", warnings)
	}
}

// 没写 [dns] 时，各格式用内置的设置也能生成完整配置。
func TestUniversalTemplateBuiltinSettings(t *testing.T) {
	tpl := `rules = ["DOMAIN,example.com,🚀 Proxy", "MATCH,DIRECT"]
[[groups]]
name = "🚀 Proxy"
proxies = ["__NODES__"]
`
	wants := map[string][]string{
		TargetTOML: {"example.com"},
		"surge":    {"dns-server = 223.5.5.5, 119.29.29.29, system", "encrypted-dns-server = https://223.5.5.5/dns-query, https://doh.pub/dns-query", "US 1"},
		"mihomo":   {"enhanced-mode: fake-ip", "- https://doh.pub/dns-query", "US 1"},
		"stash":    {"enhanced-mode: fake-ip", "US 1"},
		"sing-box": {`"final": "dns_direct"`, `"tag": "dns_direct"`, "US 1"},
	}
	for _, target := range UniversalCheckTargets {
		native, warnings, err := TranslateUniversalTemplate(tpl, target)
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		if len(warnings) > 0 {
			t.Errorf("%s 不应有提示: %v", target, warnings)
		}
		out, err := buildForTarget(target, native)
		if err != nil {
			t.Fatalf("%s 生成失败: %v\n%s", target, err, native)
		}
		for _, want := range wants[target] {
			if !strings.Contains(out, want) {
				t.Errorf("%s 缺少 %q\n%s", target, want, out)
			}
		}
		// 兜底直连时不需要经代理的 DNS
		if target == "sing-box" && strings.Contains(out, "dns_proxy") {
			t.Errorf("兜底直连时不应有 dns_proxy\n%s", out)
		}
	}
}

// 旧写法 [targets.<格式>] base 不再使用，只提示，不报错。
func TestUniversalTemplateLegacyBaseIgnored(t *testing.T) {
	tpl := "rules = [\"MATCH,DIRECT\"]\n[targets.surge]\nbase = \"Surge 基础\"\n[targets.mihomo]\nbase = \"Stash 基础\"\n"
	native, warnings, err := TranslateUniversalTemplate(tpl, "surge")
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(warnings, "基础配置已取消", "mihomo、surge") || !strings.Contains(native, "[General]") {
		t.Errorf("旧写法处理不对: %v\n%s", warnings, native)
	}
}

func TestUniversalTemplateErrors(t *testing.T) {
	cases := map[string]string{
		"不认识":                  "[targets.clash]\nrule_set_options = {}\n",
		"可用：rule_set_options":  "[targets.surge]\nbasic = \"x\"\n",
		"source":               "[[rule_sets]]\nname = \"a\"\nsource = \"github:x\"\n",
		"重复声明":                 "[[rule_sets]]\nname = \"a\"\nurl = \"https://a\"\n[[rule_sets]]\nname = \"a\"\nurl = \"https://b\"\n",
		"kind":                 "[[groups]]\nname = \"g\"\nkind = \"relay\"\n",
		"组合规则":                 "rules = [\"AND,(DOMAIN,a),DIRECT\"]\n",
		"缺少策略":                 "rules = [\"DOMAIN,a\"]\n",
		"不认识的字段":               "rules = [{ rule = \"DOMAIN,a,DIRECT\", on = \"surge\" }]\n",
		"dns 里不认识的字段 server":   "[dns]\nserver = \"1.1.1.1\"\n",
		"DNS 服务器":              "[dns]\nservers = [\"udp://1.1.1.1\"]\n",
		"dns.bootstrap 只能写 IP": "[dns]\nbootstrap = [\"https://1.1.1.1/dns-query\"]\n",
		"dns.servers 不能为空":     "[dns]\nservers = []\n",
		"缺少 server":            "[[dns.rules]]\ndomain = \"a.com\"\n",
		"要写 domain":            "[[dns.rules]]\nserver = \"system\"\n",
		"只能写 IP、IP 数组或一个域名": "[dns.hosts]\n\"a.com\" = [\"1.1.1.1\", \"b.com\"]\n",
	}
	for want, tpl := range cases {
		_, _, err := TranslateUniversalTemplate(tpl, "surge")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: 期望错误包含 %q，得到 %v", tpl, want, err)
		}
	}
}

// DNS 规则引用的规则集：没声明、或这个格式用不了的，去掉并提示；只被 DNS 规则引用的也要输出。
func TestUniversalTemplateDNSRuleSets(t *testing.T) {
	tpl := `rules = ["MATCH,DIRECT"]
[[rule_sets]]
name = "alibaba"
url = "https://example.com/alibaba.conf"
[[dns.rules]]
rule_set = ["alibaba", "missing"]
server = "https://dns.alidns.com/dns-query"
`
	native, warnings, err := TranslateUniversalTemplate(tpl, TargetMihomo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(native, "rule-set:alibaba") || !strings.Contains(native, "url: https://example.com/alibaba.conf") {
		t.Errorf("DNS 规则引用的规则集要输出\n%s", native)
	}
	if !hasWarning(warnings, "missing", "没有声明") {
		t.Errorf("缺少提示: %v", warnings)
	}
	native, warnings, err = TranslateUniversalTemplate(tpl, "sing-box")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(native, "alibaba") || !hasWarning(warnings, "alibaba", "sing-box 读不了") {
		t.Errorf("sing-box 用不了 Surge 格式的列表: %v\n%s", warnings, native)
	}
}

func universalTestNodes() []*ProxyNode {
	return []*ProxyNode{
		{Protocol: "ss", Name: "🇺🇸 US 1", Server: "us.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
		{Protocol: "ss", Name: "🇯🇵 JP 测试", Server: "jp.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
		{Protocol: "ss", Name: "🇭🇰 HK 1", Server: "hk.example.com", Port: 8388, Options: map[string]interface{}{"cipher": "aes-128-gcm", "password": "x"}},
	}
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
	native, warnings, err := TranslateUniversalTemplate(plain, TargetTOML)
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

func TestUniversalTemplateRawURLRuleSetSkippedForSingBox(t *testing.T) {
	tpl := `rules = ["RULE-SET,custom,DIRECT", "MATCH,DIRECT"]
[[rule_sets]]
name = "custom"
url = "https://example.com/list.conf"
`
	native, warnings, err := TranslateUniversalTemplate(tpl, "sing-box")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(native, "example.com") || !hasWarning(warnings, "custom", "sing-box 读不了") {
		t.Errorf("sing-box 不应使用 Surge 格式的规则列表: %v\n%s", warnings, native)
	}
	surge, _, err := TranslateUniversalTemplate(tpl, "surge")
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
		native, _, err := TranslateUniversalTemplate(string(data), target)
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

// 本服务的规则集给 mihomo 时按 behavior 选导出格式；只有 IP 段的不用来选 DNS。
func TestUniversalTemplateRuleFlowSourceBehavior(t *testing.T) {
	tpl := `rules = ["RULE-SET,china_ip,DIRECT", "RULE-SET,own,DIRECT", "MATCH,🚀 Proxy"]
[[rule_sets]]
name = "china_ip"
source = "ruleflow:china_ip"
behavior = "ipcidr"
[[rule_sets]]
name = "own"
source = "ruleflow:own"
[[groups]]
name = "🚀 Proxy"
proxies = ["__NODES__"]
`
	native, _, err := TranslateUniversalTemplate(tpl, TargetMihomo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(native, "url: /rulesets/china_ip?target=clash-ipcidr") || !strings.Contains(native, "url: /rulesets/own?target=clash-classical") {
		t.Errorf("导出格式不对\n%s", native)
	}
	native, _, err = TranslateUniversalTemplate(tpl, "sing-box")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(native), &cfg); err != nil {
		t.Fatal(err)
	}
	rules, _ := json.Marshal(cfg["dns"].(map[string]interface{})["rules"])
	if strings.Contains(string(rules), "china_ip") || !strings.Contains(string(rules), `"own"`) {
		t.Errorf("只有 IP 段的规则集不应用来选 DNS: %s", rules)
	}
}

func TestUniversalTemplateTOMLPortAndNetworkRules(t *testing.T) {
	content := `
rules = [
  "AND,((PROTOCOL,UDP),(DEST-PORT,443)),REJECT-NO-DROP",
  "AND,((RULE-SET,git),(AND,((NETWORK,tcp),(DST-PORT,22/8000-8100)))),Proxy",
  "DEST-PORT,22,DIRECT",
  "NETWORK,UDP,Proxy",
  "RULE-SET,git,DIRECT,no-resolve",
  "DEST-PORT,x,DIRECT",
  "AND,((PROTOCOL,QUIC),(DEST-PORT,443)),REJECT",
  "AND,((NETWORK,UDP),(SRC-PORT,53)),REJECT",
  "OR,((NETWORK,UDP),(DST-PORT,53)),REJECT",
  "MATCH,Proxy",
]
[[rule_sets]]
name = "git"
url = "https://example.com/git.list"
[[groups]]
name = "Proxy"
kind = "select"
proxies = ["__NODES__"]
`
	native, warnings, err := TranslateUniversalTemplate(content, TargetTOML)
	if err != nil {
		t.Fatal(err)
	}
	// 写不进 TOML 的四条整条去掉，不留下条件更宽的规则
	if len(warnings) != 4 {
		t.Fatalf("提示应有 4 条: %q", warnings)
	}
	out, err := BuildTOMLFromTemplateContent(universalTestNodes(), native)
	if err != nil {
		t.Fatal(err)
	}
	want := `rules = [
  "AND,((NETWORK,UDP),(DST-PORT,443)),REJECT",
  "AND,((RULE-SET,git),(AND,((NETWORK,TCP),(DST-PORT,22/8000-8100)))),Proxy",
  "DST-PORT,22,DIRECT",
  "NETWORK,UDP,Proxy",
  "RULE-SET,git,DIRECT,no-resolve",
  "MATCH,Proxy",
]`
	if !strings.Contains(out, want) {
		t.Fatalf("规则不对:\n%s", out)
	}
}

func TestUniversalTemplatePortLists(t *testing.T) {
	content := `
rules = [
  "DEST-PORT,22/8000-8100,DIRECT",
  "AND,((NETWORK,UDP),(DST-PORT,53/>=60000)),REJECT",
  "DST-PORT,1-2-3,DIRECT",
  "DST-PORT,70000,DIRECT",
  "MATCH,Proxy",
]
[[groups]]
name = "Proxy"
kind = "select"
proxies = ["__NODES__"]
`
	wants := map[string][]string{
		TargetTOML:   {"DST-PORT,22/8000-8100,DIRECT", "AND,((NETWORK,UDP),(DST-PORT,53/60000-65535)),REJECT"},
		TargetMihomo: {"DST-PORT,22/8000-8100,DIRECT", "AND,((NETWORK,UDP),(DST-PORT,53/60000-65535)),REJECT"},
		"stash":      {"OR,((DST-PORT,22),(DST-PORT,8000-8100)),DIRECT", "AND,((NETWORK,UDP),(OR,((DST-PORT,53),(DST-PORT,60000-65535)))),REJECT"},
		"surge":      {"OR,((DEST-PORT,22),(DEST-PORT,8000-8100)),DIRECT", "AND,((PROTOCOL,UDP),(OR,((DEST-PORT,53),(DEST-PORT,60000-65535)))),REJECT"},
		"sing-box":   {`"port":[22]`, `"port_range":["8000:8100"]`, `"port":[53]`, `"port_range":["60000:65535"]`},
	}
	for target, want := range wants {
		native, warnings, err := TranslateUniversalTemplate(content, target)
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		if len(warnings) != 2 {
			t.Errorf("%s 应提示两条无效端口: %q", target, warnings)
		}
		if target == "sing-box" {
			var v interface{}
			if err := json.Unmarshal([]byte(native), &v); err != nil {
				t.Fatal(err)
			}
			compact, _ := json.Marshal(v)
			native = string(compact)
		}
		for _, w := range want {
			if !strings.Contains(native, w) {
				t.Errorf("%s 缺少 %s\n%s", target, w, native)
			}
		}
	}
}

func TestUniversalTemplateTableRules(t *testing.T) {
	build := func(rules string) string {
		return "rules = [\n" + rules + "\n]\n" + `
[[rule_sets]]
name = "home"
url = "https://ruleset.skk.moe/List/ip/china_ip.conf"
[[groups]]
name = "Proxy"
kind = "select"
proxies = ["__NODES__"]
`
	}
	content := build(`
  { network = "udp", port = 443, policy = "REJECT" },
  { domain_suffix = ["a.test", "b.test"], port = [22, "8000-8100"], policy = "Proxy" },
  { rule_set = "home", policy = "DIRECT", no_resolve = true },
  { ip_cidr = ["1.1.1.0/24", "2001:db8::/32"], network = "tcp", policy = "Proxy", no_resolve = true },
  { domain = "c.test", policy = "DIRECT", only = ["toml"] },
  { policy = "DIRECT", domain = "d.test", except = ["toml"] },
  { rule = "DOMAIN,e.test,DIRECT" },
  "MATCH,Proxy",`)
	common := []string{
		"AND,((NETWORK,UDP),(DST-PORT,443)),REJECT",
		"AND,((DOMAIN-SUFFIX,a.test),(DST-PORT,22/8000-8100)),Proxy",
		"AND,((DOMAIN-SUFFIX,b.test),(DST-PORT,22/8000-8100)),Proxy",
		"RULE-SET,home,DIRECT,no-resolve",
		"AND,((NETWORK,TCP),(IP-CIDR,1.1.1.0/24,no-resolve)),Proxy",
		"AND,((NETWORK,TCP),(IP-CIDR6,2001:db8::/32,no-resolve)),Proxy",
		"DOMAIN,e.test,DIRECT",
		"MATCH,Proxy",
	}
	for target, own := range map[string][2]string{TargetTOML: {"DOMAIN,c.test,DIRECT", "d.test"}, TargetMihomo: {"DOMAIN,d.test,DIRECT", "c.test"}} {
		native, warnings, err := TranslateUniversalTemplate(content, target)
		if err != nil || len(warnings) != 0 {
			t.Fatalf("%s: %v %q", target, err, warnings)
		}
		last := -1
		for _, want := range common {
			at := strings.Index(native, want)
			if at <= last {
				t.Errorf("%s 缺少 %s，或顺序不对\n%s", target, want, native)
			}
			last = at
		}
		if !strings.Contains(native, own[0]) || strings.Contains(native, own[1]) {
			t.Errorf("%s 的 only / except 不对\n%s", target, native)
		}
	}
	for _, target := range []string{"surge", "stash", "sing-box"} {
		if _, warnings, err := TranslateUniversalTemplate(content, target); err != nil || len(warnings) != 0 {
			t.Errorf("%s: %v %q", target, err, warnings)
		}
	}

	for rule, want := range map[string]string{
		`{ prot = 443, policy = "DIRECT" }`:                          "不认识的字段 prot",
		`{ port = 443 }`:                                             "缺少 policy",
		`{ policy = "Proxy" }`:                                       "MATCH,Proxy",
		`{ port = "x", policy = "DIRECT" }`:                          "端口 x 无效",
		`{ port = [], policy = "DIRECT" }`:                           "port 是空的",
		`{ network = "quic", policy = "DIRECT" }`:                    "tcp 或 udp",
		`{ domain = "a,b", policy = "DIRECT" }`:                      "domain 写得不对",
		`{ domain = "a", policy = "DIRECT", no_resolve = true }`:     "no_resolve 只能",
		`{ rule = "DOMAIN,a,DIRECT", policy = "DIRECT" }`:            "不能再写 policy",
		`{ domain = "a", policy = "DIRECT", only = ["clash-typo"] }`: "clash-typo",
	} {
		_, _, err := TranslateUniversalTemplate(build("  "+rule+","), TargetTOML)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "第 1 条规则") {
			t.Errorf("%s 应报错 %q，得到 %v", rule, want, err)
		}
	}
}
