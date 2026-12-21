package app

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// BuildTOMLFromDefaultTemplate 使用默认规则生成 TOML v1 配置。
func BuildTOMLFromDefaultTemplate(nodes []*ProxyNode) (string, error) {
	var proxyNames []string
	var buf strings.Builder
	buf.WriteString("version = 1\n")
	buf.WriteString("name = \"RuleFlow\"\n")
	buf.WriteString("mode = \"rule\"\n")
	buf.WriteString("rules = [\n")
	buf.WriteString("  \"IP-CIDR,127.0.0.0/8,DIRECT\",\n")
	buf.WriteString("  \"IP-CIDR,10.0.0.0/8,DIRECT\",\n")
	buf.WriteString("  \"IP-CIDR,192.168.0.0/16,DIRECT\",\n")
	buf.WriteString("  \"DOMAIN-SUFFIX,cn,DIRECT\",\n")
	buf.WriteString("  \"MATCH,Proxy\",\n")
	buf.WriteString("]\n\n")

	for _, n := range nodes {
		if writeTOMLNode(&buf, n) {
			proxyNames = append(proxyNames, n.Name)
		}
	}
	if len(proxyNames) == 0 {
		proxyNames = append(proxyNames, "DIRECT")
	} else {
		proxyNames = append(proxyNames, "DIRECT")
	}

	writeTOMLGroup(&buf, "Proxy", "select", proxyNames, proxyNames[0])
	return buf.String(), nil
}

// BuildTOMLFromTemplateContent 基于 YAML 模板展开分组和规则，并输出 TOML v1 配置。
func BuildTOMLFromTemplateContent(nodes []*ProxyNode, templateContent string) (string, error) {
	yamlText, err := BuildYAMLFromTemplateContent(nodes, templateContent, TargetYAML)
	if err != nil {
		return "", err
	}

	var doc struct {
		ProxyGroups []struct {
			Name    string   `yaml:"name"`
			Type    string   `yaml:"type"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		return "", fmt.Errorf("解析模板分组与规则失败: %w", err)
	}

	var buf strings.Builder
	buf.WriteString("version = 1\n")
	buf.WriteString("name = \"RuleFlow\"\n")
	buf.WriteString("mode = \"rule\"\n")
	if len(doc.Rules) > 0 {
		buf.WriteString("rules = [\n")
		for _, r := range doc.Rules {
			if converted := convertRuleToTOMLLine(r); converted != "" {
				buf.WriteString("  ")
				buf.WriteString(strconv.Quote(converted))
				buf.WriteString(",\n")
			}
		}
		buf.WriteString("]\n")
	}
	buf.WriteString("\n")

	validNodes := make(map[string]bool)
	for _, n := range nodes {
		if writeTOMLNode(&buf, n) {
			validNodes[n.Name] = true
		}
	}
	validGroups := make(map[string]bool)
	for _, g := range doc.ProxyGroups {
		if g.Name != "" {
			validGroups[g.Name] = true
		}
	}

	for _, g := range doc.ProxyGroups {
		if g.Name == "" {
			continue
		}
		kind := "select"
		if strings.EqualFold(g.Type, "url-test") || strings.EqualFold(g.Type, "fallback") {
			kind = "url-test"
		}
		var proxies []string
		for _, p := range g.Proxies {
			if p == "DIRECT" || p == "REJECT" || validNodes[p] || validGroups[p] {
				proxies = append(proxies, p)
			}
		}
		if len(proxies) == 0 {
			proxies = append(proxies, "DIRECT")
		}
		writeTOMLGroup(&buf, g.Name, kind, proxies, proxies[0])
	}

	return buf.String(), nil
}

func convertRuleToTOMLLine(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, ",")
	kind := strings.ToUpper(strings.TrimSpace(parts[0]))
	switch kind {
	case "MATCH", "FINAL":
		if len(parts) >= 2 {
			return fmt.Sprintf("MATCH,%s", strings.TrimSpace(parts[1]))
		}
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR":
		if len(parts) >= 3 {
			return fmt.Sprintf("%s,%s,%s", kind, strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]))
		}
	}
	return ""
}

func writeTOMLGroup(buf *strings.Builder, name, kind string, proxies []string, selected string) {
	buf.WriteString("[[groups]]\n")
	fmt.Fprintf(buf, "name = %s\n", strconv.Quote(name))
	fmt.Fprintf(buf, "kind = %s\n", strconv.Quote(kind))
	buf.WriteString("proxies = [")
	for i, p := range proxies {
		if i > 0 {
			buf.WriteString(", ")
		}
		buf.WriteString(strconv.Quote(p))
	}
	buf.WriteString("]\n")
	fmt.Fprintf(buf, "selected = %s\n\n", strconv.Quote(selected))
}

func writeTOMLNode(buf *strings.Builder, n *ProxyNode) bool {
	if n == nil || n.Name == "" || n.Server == "" || n.Port <= 0 {
		return false
	}
	proto := strings.ToLower(strings.TrimSpace(n.Protocol))
	var out strings.Builder
	out.WriteString("[[nodes]]\n")
	fmt.Fprintf(&out, "name = %s\n", strconv.Quote(n.Name))
	fmt.Fprintf(&out, "server = %s\n", strconv.Quote(n.Server))
	fmt.Fprintf(&out, "port = %d\n", n.Port)

	switch proto {
	case ProtocolTsubasa:
		pw, _ := n.Options["password"].(string)
		if pw == "" {
			return false
		}
		out.WriteString("type = \"tsubasa\"\n")
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(pw))
		fmt.Fprintf(&out, "fec = %t\n", optBool(n.Options, "fec", true))
		fmt.Fprintf(&out, "harq = %t\n", optBool(n.Options, "harq", true))
		fmt.Fprintf(&out, "obfs = %t\n", optBool(n.Options, "obfs", false))
		fmt.Fprintf(&out, "pq = %t\n", optBool(n.Options, "pq", true))
		if paths := optInt(n.Options, "paths", 1); paths > 1 {
			fmt.Fprintf(&out, "paths = %d\n", paths)
		}
	case ProtocolNyx:
		pw, _ := n.Options["password"].(string)
		if pw == "" {
			return false
		}
		out.WriteString("type = \"nyx\"\n")
		fmt.Fprintf(&out, "psk = %s\n", strconv.Quote(pw))
		if sni, _ := n.Options["sni"].(string); sni != "" {
			fmt.Fprintf(&out, "sni = %s\n", strconv.Quote(sni))
		}
		if insecure := optBool(n.Options, "skip-cert-verify", false) || optBool(n.Options, "insecure", false); insecure {
			out.WriteString("insecure = true\n")
		}
	case "anytls":
		pw, _ := n.Options["password"].(string)
		if pw == "" {
			return false
		}
		out.WriteString("type = \"anytls\"\n")
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(pw))
		if sni, _ := n.Options["sni"].(string); sni != "" {
			fmt.Fprintf(&out, "sni = %s\n", strconv.Quote(sni))
		}
		if insecure := optBool(n.Options, "skip-cert-verify", false) || optBool(n.Options, "insecure", false); insecure {
			out.WriteString("insecure = true\n")
		}
	case "ss", "shadowsocks":
		method, _ := n.Options["method"].(string)
		if method == "" {
			method, _ = n.Options["cipher"].(string)
		}
		pw, _ := n.Options["password"].(string)
		if !strings.HasPrefix(method, "2022-") || pw == "" {
			return false
		}
		out.WriteString("type = \"ss2022\"\n")
		fmt.Fprintf(&out, "method = %s\n", strconv.Quote(method))
		fmt.Fprintf(&out, "password = %s\n", strconv.Quote(pw))
	default:
		return false
	}

	out.WriteString("\n")
	buf.WriteString(out.String())
	return true
}

func optBool(opts map[string]interface{}, key string, def bool) bool {
	if opts == nil {
		return def
	}
	if v, ok := opts[key].(bool); ok {
		return v
	}
	return def
}

func optInt(opts map[string]interface{}, key string, def int) int {
	if opts == nil {
		return def
	}
	switch v := opts[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return def
	}
}
