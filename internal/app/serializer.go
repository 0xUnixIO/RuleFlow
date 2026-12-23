package app

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

// SerializeNodeURL 将存储的节点数据反向生成分享链接
func SerializeNodeURL(name, protocol, server string, port int, config map[string]interface{}) (string, error) {
	switch protocol {
	case "ss":
		return serializeSS(name, server, port, config)
	case "vless":
		return serializeVLESS(name, server, port, config)
	case "hysteria2":
		return serializeHysteria2(name, server, port, config)
	case "tuic":
		return serializeTUIC(name, server, port, config)
	case "anytls":
		return serializeAnyTLS(name, server, port, config)
	case ProtocolNyx:
		return serializePasswordTLS(ProtocolNyx, name, server, port, config)
	case ProtocolTsubasa:
		return serializeTsubasa(name, server, port, config)
	default:
		return "", fmt.Errorf("不支持序列化协议: %s", protocol)
	}
}

func serializeSS(name, server string, port int, config map[string]interface{}) (string, error) {
	cipher := configStr(config, "cipher")
	password := configStr(config, "password")
	if cipher == "" || password == "" {
		return "", fmt.Errorf("ss 节点缺少 cipher 或 password")
	}
	userInfo := base64.StdEncoding.EncodeToString([]byte(cipher + ":" + password))
	return fmt.Sprintf("ss://%s@%s:%d#%s", userInfo, server, port, url.PathEscape(name)), nil
}

func serializeVLESS(name, server string, port int, config map[string]interface{}) (string, error) {
	uuid := configStr(config, "uuid")
	if uuid == "" {
		return "", fmt.Errorf("vless 节点缺少 uuid")
	}
	q := url.Values{}
	if flow := configStr(config, "flow"); flow != "" {
		q.Set("flow", flow)
	}
	applyTLSParams(q, config)
	applyTransportParams(q, config)
	raw := fmt.Sprintf("vless://%s@%s:%d", uuid, server, port)
	if encoded := q.Encode(); encoded != "" {
		raw += "?" + encoded
	}
	return raw + "#" + url.PathEscape(name), nil
}

func serializeHysteria2(name, server string, port int, config map[string]interface{}) (string, error) {
	password := configStr(config, "password")
	if password == "" {
		return "", fmt.Errorf("hysteria2 节点缺少 password")
	}
	q := url.Values{}
	if tls := configMap(config, "tls"); tls != nil {
		if sni := configStr(tls, "server_name"); sni != "" {
			q.Set("sni", sni)
		}
		if insecure, _ := tls["insecure"].(bool); insecure {
			q.Set("insecure", "1")
		}
	}
	raw := fmt.Sprintf("hysteria2://%s@%s:%d", url.PathEscape(password), server, port)
	if encoded := q.Encode(); encoded != "" {
		raw += "?" + encoded
	}
	return raw + "#" + url.PathEscape(name), nil
}

func serializeTUIC(name, server string, port int, config map[string]interface{}) (string, error) {
	uuid := configStr(config, "uuid")
	password := configStr(config, "password")
	if uuid == "" || password == "" {
		return "", fmt.Errorf("tuic 节点缺少 uuid 或 password")
	}
	q := url.Values{}
	if tls := configMap(config, "tls"); tls != nil {
		if sni := configStr(tls, "server_name"); sni != "" {
			q.Set("sni", sni)
		}
		if insecure, _ := tls["insecure"].(bool); insecure {
			q.Set("insecure", "1")
		}
	}
	raw := fmt.Sprintf("tuic://%s:%s@%s:%d", uuid, password, server, port)
	if encoded := q.Encode(); encoded != "" {
		raw += "?" + encoded
	}
	return raw + "#" + url.PathEscape(name), nil
}

func serializeAnyTLS(name, server string, port int, config map[string]interface{}) (string, error) {
	return serializePasswordTLS("anytls", name, server, port, config)
}

// serializePasswordTLS 生成“密码 + TLS”形式的链接（AnyTLS、Nyx）。
func serializePasswordTLS(protocol, name, server string, port int, config map[string]interface{}) (string, error) {
	password := configStr(config, "password")
	if password == "" {
		return "", fmt.Errorf("%s 节点缺少 password", protocol)
	}
	q := url.Values{}
	if tls := configMap(config, "tls"); tls != nil {
		if sni := configStr(tls, "server_name"); sni != "" {
			q.Set("sni", sni)
		}
		if insecure, _ := tls["insecure"].(bool); insecure {
			q.Set("insecure", "1")
		}
	}
	raw := fmt.Sprintf("%s://%s@%s:%d", protocol, url.PathEscape(password), server, port)
	if encoded := q.Encode(); encoded != "" {
		raw += "?" + encoded
	}
	return raw + "#" + url.PathEscape(name), nil
}

func serializeTsubasa(name, server string, port int, config map[string]interface{}) (string, error) {
	password := configStr(config, "password")
	if password == "" {
		return "", fmt.Errorf("tsubasa 节点缺少 password")
	}
	q := url.Values{}
	for _, key := range []string{"fec", "harq", "pq", "obfs"} {
		if value, ok := config[key].(bool); ok {
			if value {
				q.Set(key, "1")
			} else {
				q.Set(key, "0")
			}
		}
	}
	for _, key := range []string{"look", "sni"} {
		if value := configStr(config, key); value != "" {
			q.Set(key, value)
		}
	}
	raw := fmt.Sprintf("tsubasa://%s@%s:%d", url.PathEscape(password), server, port)
	if encoded := q.Encode(); encoded != "" {
		raw += "?" + encoded
	}
	return raw + "#" + url.PathEscape(name), nil
}

// applyTLSParams 将 TLS 配置写入 query 参数
func applyTLSParams(q url.Values, config map[string]interface{}) {
	tls := configMap(config, "tls")
	if tls == nil {
		return
	}
	enabled, _ := tls["enabled"].(bool)
	if !enabled {
		return
	}

	// 检查是否为 reality
	if reality := configMap(tls, "reality"); reality != nil {
		if realityEnabled, _ := reality["enabled"].(bool); realityEnabled {
			q.Set("security", "reality")
			if pk := configStr(reality, "public_key"); pk != "" {
				q.Set("pbk", pk)
			}
			if sid := configStr(reality, "short_id"); sid != "" {
				q.Set("sid", sid)
			}
		}
	} else {
		q.Set("security", "tls")
	}

	if sni := configStr(tls, "server_name"); sni != "" {
		q.Set("sni", sni)
	}
	if insecure, _ := tls["insecure"].(bool); insecure {
		q.Set("allowInsecure", "1")
	}
	if alpnList, ok := tls["alpn"].([]interface{}); ok && len(alpnList) > 0 {
		parts := make([]string, 0, len(alpnList))
		for _, a := range alpnList {
			if s, ok := a.(string); ok {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			q.Set("alpn", strings.Join(parts, ","))
		}
	}
	if utls := configMap(tls, "utls"); utls != nil {
		if fp := configStr(utls, "fingerprint"); fp != "" {
			q.Set("fp", fp)
		}
	}
}

// applyTransportParams 将 transport 配置写入 query 参数
func applyTransportParams(q url.Values, config map[string]interface{}) {
	transport := configMap(config, "transport")
	if transport == nil {
		return
	}
	transportType := configStr(transport, "type")
	if transportType == "" || transportType == "tcp" {
		return
	}
	q.Set("type", transportType)
	if path := configStr(transport, "path"); path != "" {
		q.Set("path", path)
	}
	if host := configStr(transport, "host"); host != "" {
		q.Set("host", host)
	}
	if sn := configStr(transport, "service_name"); sn != "" {
		q.Set("serviceName", sn)
	}
}

// configStr 从 map 中安全提取字符串
func configStr(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

// configMap 从 map 中安全提取子 map
func configMap(m map[string]interface{}, key string) map[string]interface{} {
	if m == nil {
		return nil
	}
	sub, _ := m[key].(map[string]interface{})
	return sub
}
