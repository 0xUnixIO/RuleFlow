package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func tailscaleHomeNode() *ProxyNode {
	return &ProxyNode{
		Protocol: ProtocolTailscale,
		Name:     "🏠 tailscale-home",
		Server:   "controlplane.tailscale.com",
		Port:     443,
		Options: map[string]interface{}{
			"section-name": "home",
			"auth-key":     "tskey-auth-example",
			"dns-server":   "192.168.100.1",
			"test-url":     "http://192.168.100.1",
		},
	}
}

func TestBuildSurgeTailscaleNode(t *testing.T) {
	templateContent := `[General]
loglevel = notify

[Proxy]
__NODES__

[Proxy Group]
🏠 Home = select, 🏠 tailscale-home, DIRECT

[Rule]
RULE-SET,/rulesets/home?target=surge,🏠 Home,no-resolve
FINAL,DIRECT`

	config, err := BuildSurgeFromTemplateContent([]*ProxyNode{tailscaleHomeNode()}, templateContent)
	if err != nil {
		t.Fatalf("生成 Surge 配置失败: %v", err)
	}

	wantLine := "🏠 tailscale-home = tailscale, section-name=home, test-url=http://192.168.100.1"
	if !strings.Contains(config, wantLine) {
		t.Fatalf("期望生成 tailscale 策略行 %q，实际配置为:\n%s", wantLine, config)
	}
	wantSection := "[Tailscale home]\nauth-key = tskey-auth-example\ndns-server = 192.168.100.1\n"
	if !strings.Contains(config, wantSection) {
		t.Fatalf("期望生成 Tailscale 段 %q，实际配置为:\n%s", wantSection, config)
	}
	if strings.Contains(config, "interactive-login") {
		t.Fatalf("有 auth-key 时不应再输出 interactive-login，实际配置为:\n%s", config)
	}
	sectionIdx := strings.Index(config, "[Tailscale home]")
	if sectionIdx < strings.Index(config, wantLine) || sectionIdx > strings.Index(config, "[Proxy Group]") {
		t.Fatalf("期望 Tailscale 段位于 [Proxy] 与 [Proxy Group] 之间，实际配置为:\n%s", config)
	}
	if !strings.Contains(config, "🏠 Home = select, 🏠 tailscale-home, DIRECT") {
		t.Fatalf("期望分组保留 tailscale 节点，实际配置为:\n%s", config)
	}
	if !strings.Contains(config, "RULE-SET,/rulesets/home?target=surge,🏠 Home,no-resolve") {
		t.Fatalf("期望保留指向 🏠 Home 的规则，实际配置为:\n%s", config)
	}
}

func TestBuildSurgeTailscaleDefaults(t *testing.T) {
	node := &ProxyNode{
		Protocol:    ProtocolTailscale,
		Name:        "TS Office",
		DialerProxy: "Upstream",
		Options: map[string]interface{}{
			"control-url": "https://hs.example.com",
			"test-url":    "https://example.com",
		},
	}

	config, err := BuildSurgeFromTemplateContent([]*ProxyNode{node}, "[Proxy]\n__NODES__\n\n[Proxy Group]\nG = select, TS Office")
	if err != nil {
		t.Fatalf("生成 Surge 配置失败: %v", err)
	}

	wantLine := "TS Office = tailscale, section-name=TS Office, underlying-proxy=Upstream"
	if !strings.Contains(config, wantLine) {
		t.Fatalf("期望段名默认为节点名、https test-url 被忽略，实际配置为:\n%s", config)
	}
	if !strings.Contains(config, "[Tailscale TS Office]\ninteractive-login = true\ncontrol-url = https://hs.example.com\n") {
		t.Fatalf("没有 auth-key 时应输出 interactive-login，实际配置为:\n%s", config)
	}
}

func TestBuildSurgeTailscaleSectionWhenTemplateEndsInProxy(t *testing.T) {
	config, err := BuildSurgeFromTemplateContent([]*ProxyNode{tailscaleHomeNode()}, "[Proxy]\n__NODES__")
	if err != nil {
		t.Fatalf("生成 Surge 配置失败: %v", err)
	}
	if !strings.Contains(config, "[Tailscale home]") {
		t.Fatalf("模板以 [Proxy] 结尾时也应输出 Tailscale 段，实际配置为:\n%s", config)
	}
}

func TestBuildSurgeDefaultTemplateTailscale(t *testing.T) {
	config, err := BuildSurgeFromDefaultTemplate([]*ProxyNode{tailscaleHomeNode()})
	if err != nil {
		t.Fatalf("生成 Surge 配置失败: %v", err)
	}
	proxyGroupIdx := strings.Index(config, "[Proxy Group]")
	sectionIdx := strings.Index(config, "[Tailscale home]")
	if sectionIdx < 0 || sectionIdx > proxyGroupIdx {
		t.Fatalf("默认模板也应输出 Tailscale 段，实际配置为:\n%s", config)
	}
}

func TestBuildSingBoxTailscaleEndpoint(t *testing.T) {
	template := `{
  "endpoints": "__ENDPOINTS__",
  "outbounds": [
    {"type": "selector", "tag": "🏠 Home", "outbounds": ["🏠 tailscale-home", "DIRECT"]},
    {"type": "direct", "tag": "DIRECT"}
  ],
  "route": {"rules": [{"ip_cidr": ["192.168.100.0/24"], "outbound": "🏠 tailscale-home"}]}
}`

	config, err := BuildSingBoxFromTemplateContent([]*ProxyNode{tailscaleHomeNode()}, template)
	if err != nil {
		t.Fatalf("生成 sing-box 配置失败: %v", err)
	}

	var root struct {
		Endpoints []map[string]interface{} `json:"endpoints"`
		Outbounds []map[string]interface{} `json:"outbounds"`
		Route     struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal([]byte(config), &root); err != nil {
		t.Fatalf("生成的 sing-box 配置不是合法 JSON: %v\n%s", err, config)
	}

	if len(root.Endpoints) != 1 {
		t.Fatalf("期望 1 个 endpoint，实际配置为:\n%s", config)
	}
	ep := root.Endpoints[0]
	if ep["type"] != "tailscale" || ep["tag"] != "🏠 tailscale-home" || ep["auth_key"] != "tskey-auth-example" || ep["accept_routes"] != true {
		t.Fatalf("tailscale endpoint 字段不符合预期: %v", ep)
	}
	for _, key := range []string{"dns-server", "dns_server", "test_url", "section_name", "server", "server_port"} {
		if _, ok := ep[key]; ok {
			t.Fatalf("sing-box endpoint 不应包含 %s 字段: %v", key, ep)
		}
	}
	for _, ob := range root.Outbounds {
		if ob["type"] == "tailscale" {
			t.Fatalf("tailscale 不应出现在 outbounds 中: %v", ob)
		}
	}
	if len(root.Route.Rules) != 1 {
		t.Fatalf("指向 tailscale endpoint 的规则应被保留，实际配置为:\n%s", config)
	}
}

func TestBuildSingBoxTailscaleAcceptRoutesOverride(t *testing.T) {
	node := tailscaleHomeNode()
	node.Options["accept-routes"] = false
	node.Options["ephemeral"] = true

	ep := singBoxTailscaleEndpoint(node, node.Name)
	if ep["accept_routes"] != false || ep["ephemeral"] != true {
		t.Fatalf("accept-routes / ephemeral 未按配置输出: %v", ep)
	}
}

func TestBuildYAMLSkipsTailscaleNodes(t *testing.T) {
	templateContent := `proxy-groups:
  - name: 🏠 Home
    type: select
    proxies: ["🏠 tailscale-home", "__NODES__"]
proxies: []
rules:
  - MATCH,🏠 Home
`
	nodes := []*ProxyNode{
		tailscaleHomeNode(),
		{
			Protocol: "ss",
			Name:     "SS Node",
			Server:   "ss.example.com",
			Port:     8388,
			Options:  map[string]interface{}{"cipher": "aes-256-gcm", "password": "pwd"},
		},
	}

	for _, target := range []string{"clash-mihomo", "stash"} {
		config, err := BuildYAMLFromTemplateContent(nodes, templateContent, target)
		if err != nil {
			t.Fatalf("[%s] 生成配置失败: %v", target, err)
		}
		if strings.Contains(config, "tailscale") {
			t.Fatalf("[%s] Clash/Stash 配置中不应出现 tailscale 节点，实际配置为:\n%s", target, config)
		}

		var cfg struct {
			Proxies []map[string]interface{} `yaml:"proxies"`
			Groups  []struct {
				Proxies []string `yaml:"proxies"`
			} `yaml:"proxy-groups"`
		}
		if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
			t.Fatalf("[%s] 生成的 YAML 不合法: %v", target, err)
		}
		if len(cfg.Proxies) != 1 || cfg.Proxies[0]["name"] != "SS Node" {
			t.Fatalf("[%s] 期望只保留 SS 节点，实际 proxies: %v", target, cfg.Proxies)
		}
		if len(cfg.Groups) != 1 || strings.Join(cfg.Groups[0].Proxies, ",") != "SS Node" {
			t.Fatalf("[%s] 分组中的 tailscale 引用应被清理，实际: %v", target, cfg.Groups)
		}
	}
}

func TestTailscaleControlEndpoint(t *testing.T) {
	cases := []struct {
		controlURL string
		wantHost   string
		wantPort   int
		wantErr    bool
	}{
		{"", "controlplane.tailscale.com", 443, false},
		{"https://hs.example.com", "hs.example.com", 443, false},
		{"https://hs.example.com:8443/", "hs.example.com", 8443, false},
		{"http://10.0.0.1", "10.0.0.1", 80, false},
		{"ftp://hs.example.com", "", 0, true},
		{"hs.example.com", "", 0, true},
	}
	for _, c := range cases {
		opts := map[string]interface{}{}
		if c.controlURL != "" {
			opts["control-url"] = c.controlURL
		}
		host, port, err := TailscaleControlEndpoint(opts)
		if (err != nil) != c.wantErr {
			t.Fatalf("control-url=%q err = %v, wantErr %v", c.controlURL, err, c.wantErr)
		}
		if !c.wantErr && (host != c.wantHost || port != c.wantPort) {
			t.Fatalf("control-url=%q got %s:%d, want %s:%d", c.controlURL, host, port, c.wantHost, c.wantPort)
		}
	}
}

func TestValidateTailscaleOptions(t *testing.T) {
	if err := ValidateTailscaleOptions(tailscaleHomeNode().Options); err != nil {
		t.Fatalf("合法配置不应报错: %v", err)
	}
	if err := ValidateTailscaleOptions(map[string]interface{}{}); err != nil {
		t.Fatalf("空配置（交互式登录）不应报错: %v", err)
	}
	if err := ValidateTailscaleOptions(map[string]interface{}{"auth-key": "k", "interactive-login": true}); err == nil {
		t.Fatalf("auth-key 与 interactive-login 同时设置应报错")
	}
	if err := ValidateTailscaleOptions(map[string]interface{}{"test-url": "https://x"}); err == nil {
		t.Fatalf("https test-url 应报错")
	}
}

func TestBuildTOMLTailscaleNode(t *testing.T) {
	const template = `version = 1
rules = ["IP-CIDR,192.168.100.0/24,🏠 Home", "MATCH,Proxy"]

[[nodes]]
name = "🏠 tailscale-home"
type = "tailscale"
server = "controlplane.tailscale.com"
port = 443

[[groups]]
name = "Proxy"
kind = "select"
proxies = ["__NODES__", "DIRECT"]

[[groups]]
name = "🏠 Home"
kind = "select"
proxies = ["🏠 tailscale-home", "DIRECT"]
`
	home := tailscaleHomeNode()
	home.Options["control-url"] = "https://hs.example.com"
	out, err := BuildTOMLFromTemplateContent([]*ProxyNode{home, universalTestNodes()[0]}, template)
	if err != nil {
		t.Fatal(err)
	}
	want := "[[nodes]]\nname = \"🏠 tailscale-home\"\ntype = \"tailscale\"\nauth_key = \"tskey-auth-example\"\n" +
		"control_url = \"https://hs.example.com\"\ntest = \"192.168.100.1:80\"\n"
	if !strings.Contains(out, want) {
		t.Fatalf("期望节点带上 auth-key，实际配置为:\n%s", out)
	}
	if strings.Count(out, "tailscale-home") != 3 { // 节点一次，Home 组的 proxies 和 selected
		t.Fatalf("模板里的同名节点应让位，且不应进入 __NODES__，实际配置为:\n%s", out)
	}
	if path := os.Getenv("TS_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildTOMLTailscaleGroupFollowsChosenNodes(t *testing.T) {
	const template = `version = 1
rules = ["IP-CIDR,192.168.100.0/24,🏠 Home", "MATCH,Proxy"]

[[groups]]
name = "Proxy"
kind = "select"
proxies = ["__NODES__"]
exclude-filter = "测试"

[[groups]]
name = "🏠 Home"
kind = "select"
proxies = ["__NODES__", "DIRECT"]
filter = "tailscale"
`
	cc := tailscaleHomeNode()
	cc.Name = "🏠 tailscale-home-cc"
	plain := universalTestNodes()[0]
	build := func(nodes ...*ProxyNode) string {
		t.Helper()
		out, err := BuildTOMLFromTemplateContent(nodes, template)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	chosen := build(plain, cc)
	if !strings.Contains(chosen, "proxies = [\"🏠 tailscale-home-cc\", \"DIRECT\"]\nselected = \"🏠 tailscale-home-cc\"") {
		t.Fatalf("Home 组应放进选中的 Tailscale 节点，实际配置为:\n%s", chosen)
	}
	if strings.Count(chosen, "tailscale-home-cc") != 3 { // 节点一次，Home 组两次
		t.Fatalf("Tailscale 节点不应混进没写 filter 的分组，实际配置为:\n%s", chosen)
	}
	none := build(plain)
	if strings.Contains(none, "tailscale") || !strings.Contains(none, "proxies = [\"DIRECT\"]\nselected = \"DIRECT\"") {
		t.Fatalf("没选 Tailscale 节点时 Home 组应只剩 DIRECT，实际配置为:\n%s", none)
	}
}
