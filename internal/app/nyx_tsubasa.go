package app

// Nyx 与 Tsubasa：
// 生成 clash-mihomo 配置时照常输出（type: nyx / type: tsubasa）；
// Stash、Surge、sing-box 不认识这两个类型，生成时跳过，模板分组中的引用随之清理。
//
// 注意：官方 mihomo 遇到不认识的代理类型会拒绝加载整份配置，
// 所以含这两类节点的 clash-mihomo 配置不能给官方 mihomo 用。
const (
	ProtocolNyx     = "nyx"
	ProtocolTsubasa = "tsubasa"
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

// nodesForYAMLTarget 返回目标客户端能用的节点：只有 clash-mihomo 保留 Nyx / Tsubasa。
func nodesForYAMLTarget(nodes []*ProxyNode, target string) []*ProxyNode {
	if target == "clash-mihomo" {
		return nodes
	}
	return withoutNyxTsubasaNodes(nodes)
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
}

func optionalBool(opts map[string]interface{}, key string) *bool {
	value, ok := boolOption(opts, key)
	if !ok {
		return nil
	}
	return &value
}
