package app

import (
	"encoding/base64"
	"encoding/json"
	toml "github.com/pelletier/go-toml/v2"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// pulse 面板订阅里的写法（crates/panel/src/subscription.rs）
const (
	pulseNyxLink     = "nyx://p%40ss@cdn.example.com:443?insecure=1&sni=sni.example.com#Nyx%20Node"
	pulseTsubasaLink = "tsubasa://k%2Bey%2F1@203.0.113.7:20726?fec=1&pq=1&obfs=0#Tsubasa%20Node"
)

func TestParseNyxLink(t *testing.T) {
	node, err := ParseNodeURL(pulseNyxLink)
	if err != nil {
		t.Fatalf("解析 Nyx 链接失败: %v", err)
	}
	if node.Protocol != ProtocolNyx || node.Name != "Nyx Node" || node.Server != "cdn.example.com" || node.Port != 443 {
		t.Fatalf("Nyx 节点基本字段不符: %+v", node)
	}
	if node.Options["password"] != "p@ss" {
		t.Fatalf("Nyx 密码应解码为 p@ss，实际 %v", node.Options["password"])
	}
	tlsObj, ok := extractTLSOptions(node.Options)
	if !ok || tlsObj.ServerName != "sni.example.com" || !tlsObj.Insecure {
		t.Fatalf("Nyx TLS 字段不符: %+v", tlsObj)
	}

	// 没写 sni 时取服务器地址，没写端口时默认 443
	node, err = ParseNodeURL("nyx://pw@host.example.com#N")
	if err != nil {
		t.Fatalf("解析最简 Nyx 链接失败: %v", err)
	}
	if tlsObj, _ := extractTLSOptions(node.Options); node.Port != 443 || tlsObj.ServerName != "host.example.com" || tlsObj.Insecure {
		t.Fatalf("最简 Nyx 链接默认值不符: port=%d tls=%+v", node.Port, tlsObj)
	}
}

func TestParseTsubasaLink(t *testing.T) {
	node, err := ParseNodeURL(pulseTsubasaLink)
	if err != nil {
		t.Fatalf("解析 Tsubasa 链接失败: %v", err)
	}
	if node.Protocol != ProtocolTsubasa || node.Name != "Tsubasa Node" || node.Server != "203.0.113.7" || node.Port != 20726 {
		t.Fatalf("Tsubasa 节点基本字段不符: %+v", node)
	}
	if node.Options["password"] != "k+ey/1" {
		t.Fatalf("Tsubasa 密钥应解码为 k+ey/1，实际 %v", node.Options["password"])
	}
	if node.Options["fec"] != true || node.Options["pq"] != true || node.Options["obfs"] != false {
		t.Fatalf("Tsubasa 开关解析不符: %v", node.Options)
	}
	if _, ok := node.Options["harq"]; ok {
		t.Fatalf("链接没写 harq 时不应记录该项: %v", node.Options)
	}

	for _, bad := range []string{
		"tsubasa://key@203.0.113.7#no-port",
		"tsubasa://@203.0.113.7:20726#no-key",
		"tsubasa://key@203.0.113.7:70000#bad-port",
	} {
		if _, err := ParseNodeURL(bad); err == nil {
			t.Fatalf("应拒绝无效链接 %q", bad)
		}
	}
}

func TestParseSubscriptionKeepsNyxAndTsubasa(t *testing.T) {
	content := strings.Join([]string{
		"ss://MjAyMi1ibGFrZTMtYWVzLTEyOC1nY206YWJjOmRlZg@198.51.100.1:443#SS%20Node",
		pulseNyxLink,
		pulseTsubasaLink,
	}, "\n")
	nodes, err := ParseSubscription(base64.StdEncoding.EncodeToString([]byte(content)))
	if err != nil {
		t.Fatalf("解析订阅失败: %v", err)
	}
	got := make([]string, 0, len(nodes))
	for _, n := range nodes {
		got = append(got, n.Protocol)
	}
	if strings.Join(got, ",") != "ss,nyx,tsubasa" {
		t.Fatalf("期望依次解析出 ss,nyx,tsubasa，实际 %v", got)
	}
}

func TestSerializeNyxAndTsubasaRoundTrip(t *testing.T) {
	for _, link := range []string{pulseNyxLink, pulseTsubasaLink} {
		node, err := ParseNodeURL(link)
		if err != nil {
			t.Fatalf("解析 %q 失败: %v", link, err)
		}
		shareURL, err := SerializeNodeURL(node.Name, node.Protocol, node.Server, node.Port, node.Options)
		if err != nil {
			t.Fatalf("序列化 %s 节点失败: %v", node.Protocol, err)
		}
		again, err := ParseNodeURL(shareURL)
		if err != nil {
			t.Fatalf("重新解析 %q 失败: %v", shareURL, err)
		}
		a, _ := json.Marshal(node)
		b, _ := json.Marshal(again)
		if string(a) != string(b) {
			t.Fatalf("%s 往返后不一致:\n原 %s\n新 %s\n链接 %s", node.Protocol, a, b, shareURL)
		}
	}
}

func nyxTsubasaTestNodes(t *testing.T) []*ProxyNode {
	t.Helper()
	nodes := []*ProxyNode{{
		Protocol: "ss",
		Name:     "SS Node",
		Server:   "198.51.100.1",
		Port:     8388,
		Options:  map[string]interface{}{"cipher": "aes-256-gcm", "password": "pwd"},
	}}
	for _, link := range []string{pulseNyxLink, pulseTsubasaLink} {
		node, err := ParseNodeURL(link)
		if err != nil {
			t.Fatalf("解析 %q 失败: %v", link, err)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

const nyxTsubasaYAMLTemplate = `proxy-groups:
  - name: Select
    type: select
    proxies: ["Nyx Node", "__NODES__"]
proxies: []
rules:
  - MATCH,Select
`

type yamlTestConfig struct {
	Proxies []map[string]interface{} `yaml:"proxies"`
	Groups  []struct {
		Proxies []string `yaml:"proxies"`
	} `yaml:"proxy-groups"`
}

func TestMihomoCopyOutputsNyxAndTsubasa(t *testing.T) {
	config, err := BuildYAMLFromTemplateContent(nyxTsubasaTestNodes(t), nyxTsubasaYAMLTemplate, TargetYAML)
	if err != nil {
		t.Fatalf("生成 mihomo-copy 配置失败: %v", err)
	}
	var cfg yamlTestConfig
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("生成的 YAML 不合法: %v\n%s", err, config)
	}
	if len(cfg.Proxies) != 3 {
		t.Fatalf("期望 3 个节点，实际配置为:\n%s", config)
	}

	nyx := cfg.Proxies[1]
	wantNyx := map[string]interface{}{
		"name": "Nyx Node", "type": "nyx", "server": "cdn.example.com", "port": 443,
		"password": "p@ss", "sni": "sni.example.com", "skip-cert-verify": true, "udp": true,
	}
	if !sameYAMLMap(nyx, wantNyx) {
		t.Fatalf("Nyx 节点字段不符:\n实际 %v\n期望 %v", nyx, wantNyx)
	}

	tsubasa := cfg.Proxies[2]
	wantTsubasa := map[string]interface{}{
		"name": "Tsubasa Node", "type": "tsubasa", "server": "203.0.113.7", "port": 20726,
		"password": "k+ey/1", "udp": true, "fec": true, "pq": true, "obfs": false,
	}
	if !sameYAMLMap(tsubasa, wantTsubasa) {
		t.Fatalf("Tsubasa 节点字段不符:\n实际 %v\n期望 %v", tsubasa, wantTsubasa)
	}

	if len(cfg.Groups) != 1 || strings.Join(cfg.Groups[0].Proxies, ",") != "Nyx Node,SS Node,Tsubasa Node" {
		t.Fatalf("分组应包含全部节点，实际: %v", cfg.Groups)
	}

	// 默认模板同样输出
	config, err = BuildYAMLFromDefaultTemplate(nyxTsubasaTestNodes(t), TargetYAML)
	if err != nil {
		t.Fatalf("默认模板生成失败: %v", err)
	}
	if !strings.Contains(config, "type: nyx") || !strings.Contains(config, "type: tsubasa") {
		t.Fatalf("默认模板应输出 Nyx / Tsubasa 节点，实际配置为:\n%s", config)
	}
}

// 官方 mihomo 与 Stash 不认识 nyx / tsubasa，遇到会拒绝整份配置，所以必须跳过。
func TestClashMihomoAndStashSkipNyxAndTsubasa(t *testing.T) {
	for _, target := range []string{TargetMihomo, "stash"} {
		builds := map[string]func() (string, error){
			"template": func() (string, error) {
				return BuildYAMLFromTemplateContent(nyxTsubasaTestNodes(t), nyxTsubasaYAMLTemplate, target)
			},
			"default": func() (string, error) { return BuildYAMLFromDefaultTemplate(nyxTsubasaTestNodes(t), target) },
		}
		for name, build := range builds {
			config, err := build()
			if err != nil {
				t.Fatalf("[%s/%s] 生成配置失败: %v", target, name, err)
			}
			if strings.Contains(config, "Nyx") || strings.Contains(config, "Tsubasa") {
				t.Fatalf("[%s/%s] 配置不应出现 Nyx / Tsubasa，实际配置为:\n%s", target, name, config)
			}
			var cfg yamlTestConfig
			if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
				t.Fatalf("[%s/%s] 生成的 YAML 不合法: %v", target, name, err)
			}
			if len(cfg.Proxies) != 1 || cfg.Proxies[0]["name"] != "SS Node" {
				t.Fatalf("[%s/%s] 期望只保留 SS 节点，实际 proxies: %v", target, name, cfg.Proxies)
			}
		}
	}
}

// 没有 Nyx / Tsubasa 节点时，mihomo-copy 与 clash-mihomo 的输出逐字节相同（含 VLESS servername、分组字段等适配）。
func TestMihomoCopyMatchesClashMihomoFormat(t *testing.T) {
	templateContent := `port: 7890
proxy-groups:
  - name: Auto
    type: url-test
    proxies: ["__NODES__"]
    benchmark-url: http://cp.cloudflare.com/generate_204
proxies: []
rules:
  - MATCH,Auto
`
	nodes := func() []*ProxyNode {
		vless, err := ParseNodeURL("vless://11111111-2222-3333-4444-555555555555@vless.example.com:443?security=tls&sni=sni.example.com&type=ws&path=%2Fws#VLESS%20Node")
		if err != nil {
			t.Fatalf("解析 VLESS 失败: %v", err)
		}
		return append(nyxTsubasaTestNodes(t)[:1], vless)
	}
	for name, build := range map[string]func(string) (string, error){
		"template": func(target string) (string, error) {
			return BuildYAMLFromTemplateContent(nodes(), templateContent, target)
		},
		"default": func(target string) (string, error) { return BuildYAMLFromDefaultTemplate(nodes(), target) },
	} {
		want, err := build(TargetMihomo)
		if err != nil {
			t.Fatalf("[%s] mihomo 生成失败: %v", name, err)
		}
		got, err := build(TargetYAML)
		if err != nil {
			t.Fatalf("[%s] mihomo-copy 生成失败: %v", name, err)
		}
		if got != want {
			t.Fatalf("[%s] mihomo-copy 应与 clash-mihomo 完全相同:\n--- clash-mihomo\n%s\n--- mihomo-copy\n%s", name, want, got)
		}
		if name == "template" && !strings.Contains(got, "servername: sni.example.com") {
			t.Fatalf("[%s] 应按 clash-mihomo 方式输出 VLESS servername，实际:\n%s", name, got)
		}
	}

	if _, err := BuildYAMLFromDefaultTemplate(nodes(), "loon"); err == nil {
		t.Fatalf("不支持的 YAML 目标应报错")
	}
}

func TestSurgeSkipsNyxAndTsubasa(t *testing.T) {
	templateContent := `[Proxy]
__NODES__

[Proxy Group]
Select = select, __NODES__

[Rule]
FINAL,Select`

	config, err := BuildSurgeFromTemplateContent(nyxTsubasaTestNodes(t), templateContent)
	if err != nil {
		t.Fatalf("生成 Surge 配置失败: %v", err)
	}
	if strings.Contains(config, "Nyx") || strings.Contains(config, "Tsubasa") || strings.Contains(config, "不支持的协议") {
		t.Fatalf("Surge 配置不应出现 Nyx / Tsubasa，实际配置为:\n%s", config)
	}
	if !strings.Contains(config, "SS Node = ss") {
		t.Fatalf("Surge 配置应保留 SS 节点，实际配置为:\n%s", config)
	}

	config, err = BuildSurgeFromDefaultTemplate(nyxTsubasaTestNodes(t))
	if err != nil {
		t.Fatalf("Surge 默认模板生成失败: %v", err)
	}
	if strings.Contains(config, "Nyx") || strings.Contains(config, "Tsubasa") {
		t.Fatalf("Surge 默认模板不应出现 Nyx / Tsubasa，实际配置为:\n%s", config)
	}
}

func TestSingBoxSkipsNyxAndTsubasa(t *testing.T) {
	template := `{
  "outbounds": [
    {"type": "selector", "tag": "Select", "outbounds": ["__NODES__"]},
    "__OUTBOUNDS__",
    {"type": "direct", "tag": "DIRECT"}
  ]
}`
	config, err := BuildSingBoxFromTemplateContent(nyxTsubasaTestNodes(t), template)
	if err != nil {
		t.Fatalf("生成 sing-box 配置失败: %v", err)
	}
	if strings.Contains(config, "Nyx") || strings.Contains(config, "Tsubasa") {
		t.Fatalf("sing-box 配置不应出现 Nyx / Tsubasa，实际配置为:\n%s", config)
	}
	if !strings.Contains(config, `"SS Node"`) {
		t.Fatalf("sing-box 配置应保留 SS 节点，实际配置为:\n%s", config)
	}
}

func TestClashYAMLImportKeepsTsubasaFlags(t *testing.T) {
	content := `proxies:
  - {name: T, type: tsubasa, server: 203.0.113.7, port: 20726, password: key, fec: false, harq: true}
  - {name: N, type: nyx, server: nyx.example.com, port: 443, password: pw, sni: sni.example.com}
`
	nodes, err := ParseSubscription(content)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("解析 Clash YAML 失败: nodes=%d err=%v", len(nodes), err)
	}
	config, err := BuildYAMLFromDefaultTemplate(nodes, TargetYAML)
	if err != nil {
		t.Fatalf("生成配置失败: %v", err)
	}
	var cfg yamlTestConfig
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("生成的 YAML 不合法: %v", err)
	}
	tsubasa, nyx := cfg.Proxies[0], cfg.Proxies[1]
	if tsubasa["fec"] != false || tsubasa["harq"] != true || tsubasa["password"] != "key" {
		t.Fatalf("Tsubasa 开关未原样输出: %v", tsubasa)
	}
	if _, ok := tsubasa["pq"]; ok {
		t.Fatalf("来源没写 pq 时不应输出: %v", tsubasa)
	}
	if nyx["sni"] != "sni.example.com" || nyx["password"] != "pw" {
		t.Fatalf("Nyx 字段未原样输出: %v", nyx)
	}
}

func TestBuildTOMLFromTemplateContent(t *testing.T) {
	config, err := BuildTOMLFromTemplateContent(nyxTsubasaTestNodes(t), nyxTsubasaTOMLTemplate)
	if err != nil {
		t.Fatalf("生成 TOML 配置失败: %v", err)
	}
	for _, want := range []string{
		`version = 1`,
		`type = "nyx"`,
		`type = "tsubasa"`,
		`[[groups]]`,
		`"MATCH,Select"`,
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("TOML 输出缺少 %q:\n%s", want, config)
		}
	}
}

const nyxTsubasaTOMLTemplate = `version = 1
rules = ["MATCH,Select"]

[[groups]]
name = "Select"
kind = "select"
proxies = ["Nyx Node", "__NODES__"]
`

func sameYAMLMap(got, want map[string]interface{}) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

// TOML 模板是原生 TOML：节点按其他目标的命名写进 [[nodes]]，分组展开 __NODES__ 与 filter，
// TOML 表达不了的节点不写、也不进分组；规则、规则集与其他配置表原样输出，只剪掉策略不存在的规则。
func TestTOMLNativeTemplate(t *testing.T) {
	nodes := []*ProxyNode{
		{Protocol: "anytls", Name: "HK GIA LL", Server: "203.0.113.1", Port: 443,
			Options: map[string]interface{}{"password": "pw", "sni": "hk.example.com", "skip-cert-verify": true}},
		{Protocol: "ss", Name: "US AT&T 洛杉矶", Server: "203.0.113.2", Port: 8388,
			Options: map[string]interface{}{"cipher": "2022-blake3-aes-128-gcm", "password": "cHc="}},
		{Protocol: "ss", Name: "US 老 SS", Server: "203.0.113.3", Port: 8388,
			Options: map[string]interface{}{"cipher": "aes-256-gcm", "password": "old"}},
		{Protocol: "vless", Name: "JP VLESS", Server: "203.0.113.4", Port: 443,
			Options: map[string]interface{}{"uuid": "11111111-1111-1111-1111-111111111111"}},
		{Protocol: ProtocolTsubasa, Name: "大阪 Tsubasa", Server: "203.0.113.5", Port: 9000,
			Options: map[string]interface{}{"password": "tk", "obfs": true, "fec": false, "paths": 3}},
		{Protocol: ProtocolNyx, Name: "DediOne Nyx", Server: "203.0.113.6", Port: 8443,
			Options: map[string]interface{}{"password": "nk", "sni": "nyx.example.com"}},
	}
	template := `version = 1
name = "Mine"
mode = "rule"
rules = [
  "DOMAIN-SUFFIX,example.com,HK",
  "RULE-SET,cn,DIRECT",
  "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
  "DOMAIN,gone.example,Gone",
  "MATCH,Proxy",
]

[[rule_sets]]
name = "cn"
url = "https://example.com/rulesets/cn?target=sing-box"

[dns]
servers = ["https://223.5.5.5/dns-query"]

[[groups]]
name = "Proxy"
kind = "select"
proxies = ["HK", "JP", "__NODES__"]

[[groups]]
name = "HK"
kind = "url-test"
proxies = ["__NODES__"]
filter = "🇭🇰"
interval = 300

[[groups]]
name = "JP"
kind = "url-test"
proxies = ["__NODES__"]
filter = "JP VLESS"
selected = "nope"

[[groups]]
name = "NoTest"
kind = "select"
proxies = ["__NODES__"]
filter = "🇭🇰|🇺🇸"
exclude-filter = "AT&T"
`
	config, err := BuildTOMLFromTemplateContent(nodes, template)
	if err != nil {
		t.Fatalf("生成 TOML 配置失败: %v", err)
	}
	for _, want := range []string{
		`name = "🇭🇰 HK GIA LL"`,
		"type = \"anytls\"\npassword = \"pw\"\nsni = \"hk.example.com\"\ninsecure = true\n",
		"name = \"🇺🇸 US AT&T 洛杉矶\"\nserver = \"203.0.113.2\"\nport = 8388\ntype = \"ss2022\"\nmethod = \"2022-blake3-aes-128-gcm\"\npassword = \"cHc=\"\n",
		"type = \"tsubasa\"\npassword = \"tk\"\nfec = false\nharq = true\nobfs = true\npq = true\npaths = 3\n",
		"name = \"DediOne Nyx\"\nserver = \"203.0.113.6\"\nport = 8443\ntype = \"nyx\"\npsk = \"nk\"\nsni = \"nyx.example.com\"\n",
		`proxies = ["HK", "JP", "🇭🇰 HK GIA LL", "🇺🇸 US AT&T 洛杉矶", "🇯🇵 大阪 Tsubasa", "DediOne Nyx"]`,
		"proxies = [\"🇭🇰 HK GIA LL\"]\nselected = \"🇭🇰 HK GIA LL\"\ninterval = 300\n",
		"name = \"JP\"\nkind = \"url-test\"\nproxies = [\"DIRECT\"]\nselected = \"DIRECT\"\n",
		"name = \"NoTest\"\nkind = \"select\"\nproxies = [\"🇭🇰 HK GIA LL\"]\n",
		`"RULE-SET,cn,DIRECT"`,
		`"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve"`,
		`"MATCH,Proxy"`,
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("TOML 输出缺少 %q:\n%s", want, config)
		}
	}
	for _, unwanted := range []string{"老 SS", "JP VLESS", "gone.example", "filter"} {
		if strings.Contains(config, unwanted) {
			t.Fatalf("TOML 输出不应包含 %q:\n%s", unwanted, config)
		}
	}

	// 输出本身是合法 TOML，模板里服务端不认识的表原样保留。
	var parsed struct {
		Version  int64    `toml:"version"`
		Name     string   `toml:"name"`
		Rules    []string `toml:"rules"`
		RuleSets []struct {
			Name string `toml:"name"`
			URL  string `toml:"url"`
		} `toml:"rule_sets"`
		DNS struct {
			Servers []string `toml:"servers"`
		} `toml:"dns"`
		Nodes  []map[string]interface{} `toml:"nodes"`
		Groups []map[string]interface{} `toml:"groups"`
	}
	if err := toml.Unmarshal([]byte(config), &parsed); err != nil {
		t.Fatalf("输出不是合法 TOML: %v\n%s", err, config)
	}
	if parsed.Version != 1 || parsed.Name != "Mine" || len(parsed.Rules) != 4 || len(parsed.Nodes) != 4 || len(parsed.Groups) != 4 {
		t.Fatalf("输出结构不对: %+v", parsed)
	}
	if len(parsed.RuleSets) != 1 || parsed.RuleSets[0].URL != "https://example.com/rulesets/cn?target=sing-box" ||
		len(parsed.DNS.Servers) != 1 {
		t.Fatalf("模板中的其他表没有原样保留: %+v", parsed)
	}

	def, err := BuildTOMLFromDefaultTemplate(nodes)
	if err != nil {
		t.Fatalf("生成默认 TOML 配置失败: %v", err)
	}
	if !strings.Contains(def, `proxies = ["🇭🇰 HK GIA LL", "🇺🇸 US AT&T 洛杉矶", "🇯🇵 大阪 Tsubasa", "DediOne Nyx"]`) ||
		!strings.Contains(def, `"MATCH,🚀 节点选择"`) {
		t.Fatalf("默认模板分组成员与节点名不一致:\n%s", def)
	}
}

// look 与 sni 从链接一路带到 yaml、toml 输出和导出的链接；缺一项就不输出。
func TestTsubasaLook(t *testing.T) {
	const link = "tsubasa://key@203.0.113.7:20726?look=quic&sni=www.example.com#T"
	node, err := parseTsubasaNode(link)
	if err != nil {
		t.Fatal(err)
	}
	var proxy Proxy
	addTsubasaFields(&proxy, node.Options)
	if proxy.Look != "quic" || proxy.SNI != "www.example.com" {
		t.Fatalf("look/sni 没带上: %+v", proxy)
	}
	proxy.Type, proxy.Name, proxy.Server, proxy.Port = ProtocolTsubasa, "T", "203.0.113.7", 20726
	var out strings.Builder
	if !writeTOMLNode(&out, &proxy) || !strings.Contains(out.String(), "look = \"quic\"\nsni = \"www.example.com\"\n") {
		t.Fatalf("TOML 输出缺少 look/sni:\n%s", out.String())
	}
	back, err := serializeTsubasa("T", "203.0.113.7", 20726, node.Options)
	if err != nil || back != link {
		t.Fatalf("导出的链接不一致: %q %v", back, err)
	}
	var half Proxy
	addTsubasaFields(&half, map[string]interface{}{"password": "k", "look": "quic"})
	if half.Look != "" || half.SNI != "" {
		t.Fatalf("缺 sni 时不应输出: %+v", half)
	}
}
