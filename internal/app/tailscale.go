package app

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ProtocolTailscale 是 Tailscale 节点的协议名。
//
// Tailscale 节点不是传统代理：客户端以 tailnet 成员的身份加入网络，访问 tailnet 内的设备
// 和子网路由。只有 Surge（tailscale 策略）和 sing-box（tailscale endpoint，1.12+）支持，
// 生成 Clash / Stash 配置时会跳过这类节点。
const ProtocolTailscale = "tailscale"

const defaultTailscaleControlURL = "https://controlplane.tailscale.com"

type tailscaleConfig struct {
	SectionName      string   // Surge [Tailscale xxx] 段名，默认使用节点名
	AuthKey          string   // 预授权密钥；为空时 Surge 走交互式登录，sing-box 在日志里输出登录链接
	InteractiveLogin bool     // 仅 Surge
	ControlURL       string   // 控制服务器，默认官方
	Hostname         string   // 设备名，默认由客户端决定
	DNSServers       []string // 仅 Surge
	ExitNode         string   // 出口节点
	TestURL          string   // 仅 Surge 策略行，只支持 http://
	MTU              int      // 仅 Surge
	ListenPort       int      // 仅 Surge
	AcceptRoutes     bool     // 仅 sing-box，默认 true，以便访问其他节点宣告的子网
	Ephemeral        bool     // 仅 sing-box
	StateDirectory   string   // 仅 sing-box
}

func extractTailscaleConfig(node *ProxyNode) tailscaleConfig {
	opts := node.Options
	if opts == nil {
		opts = map[string]interface{}{}
	}

	str := func(keys ...string) string {
		return strings.TrimSpace(stringValueOption(opts, keys...))
	}

	cfg := tailscaleConfig{
		SectionName:      str("section-name", "section_name", "sectionName"),
		AuthKey:          str("auth-key", "auth_key", "authKey"),
		InteractiveLogin: boolValueOption(opts, "interactive-login", "interactive_login", "interactiveLogin"),
		ControlURL:       str("control-url", "control_url", "controlURL"),
		Hostname:         str("hostname"),
		DNSServers:       flexibleStringSliceOption(opts, "dns-server", "dns_server", "dns"),
		ExitNode:         str("exit-node", "exit_node", "exitNode"),
		TestURL:          str("test-url", "test_url", "testURL"),
		MTU:              intValueOption(opts, "mtu"),
		ListenPort:       intValueOption(opts, "listen-port", "listen_port", "listenPort"),
		AcceptRoutes:     true,
		Ephemeral:        boolValueOption(opts, "ephemeral"),
		StateDirectory:   str("state-directory", "state_directory", "stateDirectory"),
	}
	if acceptRoutes, ok := boolOption(opts, "accept-routes", "accept_routes", "acceptRoutes"); ok {
		cfg.AcceptRoutes = acceptRoutes
	}
	return cfg
}

// ValidateTailscaleOptions 校验手动添加的 Tailscale 节点配置。
func ValidateTailscaleOptions(opts map[string]interface{}) error {
	cfg := extractTailscaleConfig(&ProxyNode{Options: opts})
	if cfg.AuthKey != "" && cfg.InteractiveLogin {
		return fmt.Errorf("auth-key 与 interactive-login 不能同时设置")
	}
	if cfg.TestURL != "" && !strings.HasPrefix(strings.ToLower(cfg.TestURL), "http://") {
		return fmt.Errorf("test-url 只支持 http://（Surge 的限制）")
	}
	if _, _, err := TailscaleControlEndpoint(opts); err != nil {
		return err
	}
	return nil
}

// TailscaleControlEndpoint 返回节点所用控制服务器的主机和端口，用来填充节点的 server / port 字段。
func TailscaleControlEndpoint(opts map[string]interface{}) (string, int, error) {
	raw := strings.TrimSpace(stringValueOption(opts, "control-url", "control_url", "controlURL"))
	if raw == "" {
		raw = defaultTailscaleControlURL
	}

	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", 0, fmt.Errorf("control-url 无效: %s", raw)
	}

	port := 443
	if u.Scheme == "http" {
		port = 80
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return "", 0, fmt.Errorf("control-url 端口无效: %s", raw)
		}
		port = n
	}
	return u.Hostname(), port, nil
}

func surgeTailscaleSectionName(cfg tailscaleConfig, name string) string {
	if cfg.SectionName != "" {
		return cfg.SectionName
	}
	return name
}

func surgeTailscaleProxyLine(node *ProxyNode, name string) string {
	cfg := extractTailscaleConfig(node)
	parts := []string{
		fmt.Sprintf("%s = tailscale", name),
		fmt.Sprintf("section-name=%s", surgeTailscaleSectionName(cfg, name)),
	}
	if strings.HasPrefix(strings.ToLower(cfg.TestURL), "http://") {
		parts = append(parts, fmt.Sprintf("test-url=%s", cfg.TestURL))
	}
	return strings.Join(parts, ", ")
}

func surgeTailscaleSection(node *ProxyNode, name string) string {
	if node.Protocol != ProtocolTailscale {
		return ""
	}

	cfg := extractTailscaleConfig(node)
	lines := []string{
		"",
		fmt.Sprintf("[Tailscale %s]", surgeTailscaleSectionName(cfg, name)),
	}
	// Surge 要求每个段恰好有一种登录方式：有 auth-key 用 auth-key，否则走交互式登录。
	if cfg.AuthKey != "" {
		lines = append(lines, fmt.Sprintf("auth-key = %s", cfg.AuthKey))
	} else {
		lines = append(lines, "interactive-login = true")
	}
	if cfg.ControlURL != "" {
		lines = append(lines, fmt.Sprintf("control-url = %s", cfg.ControlURL))
	}
	if cfg.Hostname != "" {
		lines = append(lines, fmt.Sprintf("hostname = %s", cfg.Hostname))
	}
	if len(cfg.DNSServers) > 0 {
		lines = append(lines, fmt.Sprintf("dns-server = %s", strings.Join(cfg.DNSServers, ", ")))
	}
	if cfg.ExitNode != "" {
		lines = append(lines, fmt.Sprintf("exit-node = %s", cfg.ExitNode))
	}
	if cfg.MTU > 0 {
		lines = append(lines, fmt.Sprintf("mtu = %d", cfg.MTU))
	}
	if cfg.ListenPort > 0 {
		lines = append(lines, fmt.Sprintf("listen-port = %d", cfg.ListenPort))
	}
	return strings.Join(lines, "\n") + "\n"
}

func singBoxTailscaleEndpoint(node *ProxyNode, tag string) map[string]interface{} {
	cfg := extractTailscaleConfig(node)
	endpoint := map[string]interface{}{
		"type":          "tailscale",
		"tag":           tag,
		"accept_routes": cfg.AcceptRoutes,
	}
	if cfg.AuthKey != "" {
		endpoint["auth_key"] = cfg.AuthKey
	}
	if cfg.ControlURL != "" {
		endpoint["control_url"] = cfg.ControlURL
	}
	if cfg.Hostname != "" {
		endpoint["hostname"] = cfg.Hostname
	}
	if cfg.ExitNode != "" {
		endpoint["exit_node"] = cfg.ExitNode
	}
	if cfg.Ephemeral {
		endpoint["ephemeral"] = true
	}
	if cfg.StateDirectory != "" {
		endpoint["state_directory"] = cfg.StateDirectory
	}
	if node.DialerProxy != "" {
		endpoint["detour"] = addCountryEmoji(node.DialerProxy)
	}
	return endpoint
}
