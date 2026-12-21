package app

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// TOML 输出是 yaml 目标生成结果的转写：节点、分组、规则取自同一份 YAML，
// 节点命名（补国家 emoji）、分组展开与过滤、规则剪枝都只在 YAML 阶段做一次，
// 这里只做格式转换，并丢掉 TOML v1 表达不了的节点类型与规则类型。

// BuildTOMLFromDefaultTemplate 用 yaml 目标的默认模板生成 TOML v1 配置。
func BuildTOMLFromDefaultTemplate(nodes []*ProxyNode) (string, error) {
	yamlText, err := BuildYAMLFromDefaultTemplate(nodes, TargetYAML)
	if err != nil {
		return "", err
	}
	return transcodeYAMLToTOML(yamlText)
}

// BuildTOMLFromTemplateContent 用 YAML 模板（mihomo 格式）生成 TOML v1 配置。
func BuildTOMLFromTemplateContent(nodes []*ProxyNode, templateContent string) (string, error) {
	yamlText, err := BuildYAMLFromTemplateContent(nodes, templateContent, TargetYAML)
	if err != nil {
		return "", err
	}
	return transcodeYAMLToTOML(yamlText)
}

type tomlSourceDoc struct {
	Proxies     []Proxy `yaml:"proxies"`
	ProxyGroups []struct {
		Name    string   `yaml:"name"`
		Type    string   `yaml:"type"`
		Proxies []string `yaml:"proxies"`
	} `yaml:"proxy-groups"`
	Rules []string `yaml:"rules"`
}

// transcodeYAMLToTOML 把 yaml 目标的生成结果转写为 TOML v1。
func transcodeYAMLToTOML(yamlText string) (string, error) {
	var doc tomlSourceDoc
	if err := yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		return "", fmt.Errorf("解析生成结果失败: %w", err)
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

	validNodes := make(map[string]bool, len(doc.Proxies))
	for i := range doc.Proxies {
		if writeTOMLNode(&buf, &doc.Proxies[i]) {
			validNodes[doc.Proxies[i].Name] = true
		}
	}
	validGroups := make(map[string]bool, len(doc.ProxyGroups))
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

// writeTOMLNode 写出 TOML v1 支持的节点（tsubasa、nyx、anytls、ss2022），其余类型返回 false。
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
