package app

import "fmt"

// Nyx 与 Tsubasa：
// 只在 yaml（原 mihomo-copy）和 toml 目标中输出（type: nyx / type: tsubasa）；
// mihomo（原 clash-mihomo）、Stash、Surge、sing-box 生成时跳过，模板分组中的引用随之清理。
//
// 官方 mihomo 遇到不认识的代理类型会拒绝加载整份配置，所以不能写进 mihomo。
const (
	ProtocolNyx     = "nyx"
	ProtocolTsubasa = "tsubasa"

	// TargetMihomo 是标准 Mihomo YAML 目标（跳过 Nyx / Tsubasa）。
	TargetMihomo = "mihomo"
	// TargetYAML 是 YAML 目标（原 mihomo-copy，额外保留 Nyx / Tsubasa 节点）。
	TargetYAML = "yaml"
	// TargetTOML 是 TOML v1 目标（额外保留 Nyx / Tsubasa 节点）。
	TargetTOML = "toml"
)

// isNyxOrTsubasa 判断协议是否为 Nyx / Tsubasa。
func isNyxOrTsubasa(protocol string) bool {
	return protocol == ProtocolNyx || protocol == ProtocolTsubasa
}

// withoutNyxTsubasaNodes 去掉 Nyx / Tsubasa 节点，供不认识它们的目标使用。
func withoutNyxTsubasaNodes(nodes []*ProxyNode) []*ProxyNode {
	kept := make([]*ProxyNode, 0, len(nodes))
	for _, node := range nodes {
		if !isNyxOrTsubasa(node.Protocol) {
			kept = append(kept, node)
		}
	}
	return kept
}

// prepareYAMLTarget 校验 YAML 目标，返回该目标能用的节点和实际采用的 YAML 格式。
// yaml 目标按 mihomo 格式生成，只是多保留 Nyx / Tsubasa 节点。
func prepareYAMLTarget(nodes []*ProxyNode, target string) ([]*ProxyNode, string, error) {
	switch target {
	case TargetMihomo, "clash-mihomo", "stash":
		adapted := target
		if adapted == "clash-mihomo" {
			adapted = TargetMihomo
		}
		return withoutNyxTsubasaNodes(nodes), adapted, nil
	case TargetYAML, "mihomo-copy":
		return nodes, TargetMihomo, nil
	default:
		return nil, "", fmt.Errorf("不支持的目标类型: %s (支持: %s, %s, %s, stash)", target, TargetMihomo, TargetYAML, TargetTOML)
	}
}

// addNyxFields：Nyx 跑在真实 TLS 1.3 上，字段与 AnyTLS 相同（password、sni、alpn、client-fingerprint、skip-cert-verify）。
func addNyxFields(proxy *Proxy, opts map[string]interface{}) {
	if password, ok := opts["password"].(string); ok {
		proxy.Password = password
	}
	applyTLSFields(proxy, opts)
	// TLS 是协议本身的一部分，不需要单独的 tls 开关
	proxy.TLS = false
}

// addTsubasaFields：Tsubasa 是 UDP 隧道，只转发 UDP。
// fec / harq / pq / obfs 只在来源里写明时输出（false 也照样输出），没写的由客户端取默认值。
func addTsubasaFields(proxy *Proxy, opts map[string]interface{}) {
	if password, ok := opts["password"].(string); ok {
		proxy.Password = password
	}
	proxy.FEC = optionalBool(opts, "fec")
	proxy.HARQ = optionalBool(opts, "harq")
	proxy.PQ = optionalBool(opts, "pq")
	proxy.Obfs = optionalBool(opts, "obfs")
	if paths, ok := intOption(opts, "paths"); ok && paths > 0 {
		proxy.Paths = paths
	}
	look, _ := opts["look"].(string)
	sni, _ := opts["sni"].(string)
	if look != "" && sni != "" {
		proxy.Look, proxy.SNI = look, sni
	}
}

func optionalBool(opts map[string]interface{}, key string) *bool {
	value, ok := boolOption(opts, key)
	if !ok {
		return nil
	}
	return &value
}
