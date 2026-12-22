package app

import (
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// 各格式自己的设置
//
// 通用模板生成 Surge、mihomo、Stash、sing-box 配置时，日志、入站、嗅探、测速地址这类设置用内置默认；
// DNS 按模板的 [dns] 生成，没写的项用内置默认：
//
//	servers        默认 DNS：IP、https://、tls://、quic:// 或 system
//	bootstrap      解析 DNS 服务器域名用的 IP
//	proxy_servers  经代理查询的 DNS，给走代理的域名用；写 [] 表示不用
//	fake_ip        mihomo、Stash 是否用 fake-ip，默认 true
//	system         这些域名（含子域名）交给系统 DNS，并返回真实 IP
//	real_ip        这些域名（含子域名）返回真实 IP，不用 fake-ip
//	hosts          { 域名 = IP、IP 数组或另一个域名 }
//	[[dns.rules]]  指定域名或规则集用哪个 DNS：domain、domain_suffix、rule_set 加 server，可写 only / except

type universalDNS struct {
	servers      []string
	bootstrap    []string
	proxyServers []string
	fakeIP       bool
	system       []string
	realIP       []string
	hosts        []dnsHost
	rules        []*dnsRule
	// raw 是模板里写的 [dns]，生成 TOML 时原样带上
	raw map[string]interface{}
}

type dnsHost struct {
	domain string
	values []string
}

// isAlias：值是另一个域名，而不是 IP。
func (h dnsHost) isAlias() bool {
	return len(h.values) == 1 && net.ParseIP(h.values[0]) == nil
}

type dnsRule struct {
	domains  []string
	suffixes []string
	ruleSets []string
	server   string
	only     []string
	except   []string
}

func (r *dnsRule) empty() bool {
	return len(r.domains)+len(r.suffixes)+len(r.ruleSets) == 0
}

func defaultUniversalDNS() *universalDNS {
	return &universalDNS{
		servers:      []string{"https://223.5.5.5/dns-query", "https://doh.pub/dns-query"},
		bootstrap:    []string{"223.5.5.5", "119.29.29.29"},
		proxyServers: []string{"https://1.1.1.1/dns-query"},
		fakeIP:       true,
	}
}

const dnsFieldNames = "servers、bootstrap、proxy_servers、fake_ip、system、real_ip、hosts、rules"

func parseUniversalDNS(raw interface{}) (*universalDNS, error) {
	d := defaultUniversalDNS()
	if raw == nil {
		return d, nil
	}
	table, ok := raw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("dns 必须是表")
	}
	d.raw = table
	for key, value := range table {
		var err error
		switch key {
		case "servers":
			d.servers, err = dnsServerList(value, "dns.servers", false)
			if err == nil && len(d.servers) == 0 {
				err = fmt.Errorf("dns.servers 不能为空")
			}
		case "proxy_servers":
			d.proxyServers, err = dnsServerList(value, "dns.proxy_servers", false)
		case "bootstrap":
			d.bootstrap, err = dnsServerList(value, "dns.bootstrap", true)
		case "fake_ip":
			b, ok := value.(bool)
			if !ok {
				err = fmt.Errorf("dns.fake_ip 只能是 true 或 false")
			}
			d.fakeIP = b
		case "system":
			d.system, err = dnsDomainList(value, "dns.system", true)
		case "real_ip":
			d.realIP, err = dnsDomainList(value, "dns.real_ip", true)
		case "hosts":
			d.hosts, err = parseDNSHosts(value)
		case "rules":
			d.rules, err = parseDNSRules(value)
		default:
			err = fmt.Errorf("dns 里不认识的字段 %s（可用：%s）", key, dnsFieldNames)
		}
		if err != nil {
			return nil, err
		}
	}
	return d, nil
}

func stringListValue(v interface{}, field string) ([]string, error) {
	switch value := v.(type) {
	case string:
		return []string{strings.TrimSpace(value)}, nil
	case []interface{}:
		out := make([]string, 0, len(value))
		for _, item := range value {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s 只能写字符串", field)
			}
			out = append(out, strings.TrimSpace(s))
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s 必须是字符串或字符串数组", field)
}

func dnsServerList(v interface{}, field string, ipOnly bool) ([]string, error) {
	list, err := stringListValue(v, field)
	if err != nil {
		return nil, err
	}
	for _, s := range list {
		server, err := parseDNSServer(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		if ipOnly && server.scheme != "udp" {
			return nil, fmt.Errorf("%s 只能写 IP：%s", field, s)
		}
	}
	return list, nil
}

type dnsServer struct {
	scheme string // udp、https、tls、quic、system
	host   string
	port   int
	path   string
}

func parseDNSServer(s string) (dnsServer, error) {
	s = strings.TrimSpace(s)
	invalid := fmt.Errorf("DNS 服务器 %q 无效：写 IP、https://、tls://、quic:// 或 system", s)
	if strings.EqualFold(s, "system") {
		return dnsServer{scheme: "system"}, nil
	}
	if !strings.Contains(s, "://") {
		host, port, ok := splitDNSHostPort(s)
		if !ok || net.ParseIP(host) == nil {
			return dnsServer{}, invalid
		}
		return dnsServer{scheme: "udp", host: host, port: port}, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return dnsServer{}, invalid
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https", "tls", "quic":
	default:
		return dnsServer{}, invalid
	}
	port := 0
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return dnsServer{}, invalid
		}
	}
	return dnsServer{scheme: scheme, host: u.Hostname(), port: port, path: u.Path}, nil
}

func splitDNSHostPort(s string) (string, int, bool) {
	if net.ParseIP(s) != nil {
		return s, 0, true
	}
	host, portText, err := net.SplitHostPort(s)
	if err != nil {
		return "", 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, false
	}
	return host, port, true
}

// dnsDomainList 读域名列表；suffix 时去掉开头的 +.、*.、.，统一写成后缀。
func dnsDomainList(v interface{}, field string, suffix bool) ([]string, error) {
	list, err := stringListValue(v, field)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list))
	for _, d := range list {
		d = strings.ToLower(strings.TrimSpace(d))
		if suffix {
			for _, prefix := range []string{"+.", "*.", "."} {
				d = strings.TrimPrefix(d, prefix)
			}
		}
		if d == "" || strings.ContainsAny(d, " ,*") {
			return nil, fmt.Errorf("%s 里的域名 %q 无效", field, d)
		}
		out = append(out, d)
	}
	return out, nil
}

func parseDNSHosts(v interface{}) ([]dnsHost, error) {
	table, ok := v.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("dns.hosts 必须是表：{ 域名 = IP }")
	}
	hosts := make([]dnsHost, 0, len(table))
	for domain, value := range table {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" || strings.ContainsAny(domain, " ,") {
			return nil, fmt.Errorf("dns.hosts 里的域名 %q 无效", domain)
		}
		values, err := stringListValue(value, "dns.hosts."+domain)
		if err != nil {
			return nil, err
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("dns.hosts.%s 不能为空", domain)
		}
		for _, item := range values {
			if net.ParseIP(item) == nil && (len(values) > 1 || item == "" || strings.ContainsAny(item, " ,*")) {
				return nil, fmt.Errorf("dns.hosts.%s 只能写 IP、IP 数组或一个域名", domain)
			}
		}
		hosts = append(hosts, dnsHost{domain: domain, values: values})
	}
	// 不带通配的在前，便于按域名找
	sort.Slice(hosts, func(i, j int) bool {
		wi, wj := strings.Contains(hosts[i].domain, "*"), strings.Contains(hosts[j].domain, "*")
		if wi != wj {
			return !wi
		}
		return hosts[i].domain < hosts[j].domain
	})
	return hosts, nil
}

func parseDNSRules(v interface{}) ([]*dnsRule, error) {
	list, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("dns.rules 必须是表数组（[[dns.rules]]）")
	}
	rules := make([]*dnsRule, 0, len(list))
	for i, item := range list {
		table, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("第 %d 条 DNS 规则必须是表", i+1)
		}
		field := fmt.Sprintf("第 %d 条 DNS 规则的", i+1)
		r := &dnsRule{}
		for key, value := range table {
			var err error
			switch key {
			case "domain":
				r.domains, err = dnsDomainList(value, field+" domain", false)
			case "domain_suffix":
				r.suffixes, err = dnsDomainList(value, field+" domain_suffix", true)
			case "rule_set":
				r.ruleSets, err = stringListValue(value, field+" rule_set")
			case "server":
				s, ok := value.(string)
				if !ok {
					return nil, fmt.Errorf("%s server 必须是字符串", field)
				}
				r.server = strings.TrimSpace(s)
				_, err = parseDNSServer(r.server)
			case "only":
				r.only, err = universalTargetList(value, field+" only")
			case "except":
				r.except, err = universalTargetList(value, field+" except")
			default:
				err = fmt.Errorf("第 %d 条 DNS 规则里不认识的字段 %s（可用：domain、domain_suffix、rule_set、server、only、except）", i+1, key)
			}
			if err != nil {
				return nil, err
			}
		}
		if r.server == "" {
			return nil, fmt.Errorf("第 %d 条 DNS 规则缺少 server", i+1)
		}
		if r.empty() {
			return nil, fmt.Errorf("第 %d 条 DNS 规则要写 domain、domain_suffix 或 rule_set", i+1)
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// prepareDNS 挑出用于这个格式的 DNS 规则，去掉这个格式用不了的规则集。
func (tr *universalTranslator) prepareDNS(declared map[string]bool) {
	for _, rule := range tr.t.dns.rules {
		if !universalApplies(rule.only, rule.except, tr.target) {
			continue
		}
		r := *rule
		r.ruleSets = nil
		for _, name := range rule.ruleSets {
			if _, ok := tr.ruleSets[name]; ok {
				r.ruleSets = append(r.ruleSets, name)
				continue
			}
			if reason, ok := tr.skippedSets[name]; ok {
				tr.warnf("DNS 规则引用的规则集 %s %s，已去掉", name, reason)
			} else if !declared[name] {
				tr.warnf("DNS 规则引用的规则集 %s 没有声明，已去掉", name)
			}
		}
		if r.empty() {
			continue
		}
		tr.dnsRules = append(tr.dnsRules, &r)
	}
}

// dnsRuleSetRefs 是 DNS 规则引用的规则集，要和路由规则用到的一起输出。
func (tr *universalTranslator) dnsRuleSetRefs() map[string]bool {
	refs := map[string]bool{}
	if tr.family == targetStash {
		return refs
	}
	for _, r := range tr.dnsRules {
		for _, name := range r.ruleSets {
			refs[name] = true
		}
	}
	return refs
}

func (tr *universalTranslator) legacyBaseWarning() {
	if len(tr.t.legacyBase) > 0 {
		tr.warnf("基础配置已取消，[targets] 里的 base 不再使用（%s）：各格式的设置由内置默认和 [dns] 生成", strings.Join(tr.t.legacyBase, "、"))
	}
}

// ---------- TOML ----------

// tomlDNS 原样带上模板的 [dns]，只换成这个格式适用的 DNS 规则。
func (tr *universalTranslator) tomlDNS() map[string]interface{} {
	if tr.t.dns.raw == nil {
		return nil
	}
	out := map[string]interface{}{}
	for k, v := range tr.t.dns.raw {
		if k != "rules" {
			out[k] = v
		}
	}
	var rules []interface{}
	for _, r := range tr.dnsRules {
		item := map[string]interface{}{"server": r.server}
		if len(r.domains) > 0 {
			item["domain"] = interfaceList(r.domains)
		}
		if len(r.suffixes) > 0 {
			item["domain_suffix"] = interfaceList(r.suffixes)
		}
		if len(r.ruleSets) > 0 {
			item["rule_set"] = interfaceList(r.ruleSets)
		}
		rules = append(rules, item)
	}
	if len(rules) > 0 {
		out["rules"] = rules
	}
	return out
}

// ---------- Surge ----------

func (tr *universalTranslator) surgeGeneral() [][2]string {
	d := tr.t.dns
	realIP := []string{"*.lan", "*.local"}
	for _, domain := range append(append([]string{}, d.system...), d.realIP...) {
		realIP = append(realIP, domain, "*."+domain)
	}
	var plain, encrypted []string
	for _, s := range append(append([]string{}, d.bootstrap...), d.servers...) {
		server, _ := parseDNSServer(s)
		switch server.scheme {
		case "udp":
			if !containsString(plain, s) {
				plain = append(plain, s)
			}
		case "https", "tls", "quic":
			if !containsString(encrypted, s) {
				encrypted = append(encrypted, s)
			}
		}
	}
	plain = append(plain, "system")
	general := [][2]string{
		{"loglevel", "notify"},
		{"ipv6", "false"},
		{"ipv6-vif", "off"},
		{"hijack-dns", "*:53"},
		{"wifi-assist", "true"},
		{"internet-test-url", "http://cp.cloudflare.com/generate_204"},
		{"proxy-test-url", "http://cp.cloudflare.com/generate_204"},
		{"proxy-test-udp", "www.apple.com@64.6.64.6"},
		{"allow-wifi-access", "false"},
		{"show-error-page-for-reject", "true"},
		{"skip-proxy", "192.168.0.0/16, 10.0.0.0/8, 172.16.0.0/12, 127.0.0.1, localhost, *.local"},
		{"always-real-ip", strings.Join(realIP, ", ")},
		{"dns-server", strings.Join(plain, ", ")},
	}
	if len(encrypted) > 0 {
		general = append(general, [2]string{"encrypted-dns-server", strings.Join(encrypted, ", ")})
	}
	return append(general,
		[2]string{"exclude-simple-hostnames", "true"},
		[2]string{"read-etc-hosts", "true"},
		[2]string{"udp-policy-not-supported-behaviour", "REJECT"},
	)
}

func surgeDNSServer(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "system") {
		return "server:system"
	}
	return "server:" + strings.TrimSpace(s)
}

// surgeHostLines 生成 [Host]：固定解析在前，然后是交给系统 DNS 的域名，最后是 DNS 规则。
func (tr *universalTranslator) surgeHostLines() []string {
	d := tr.t.dns
	var lines []string
	for _, h := range d.hosts {
		lines = append(lines, h.domain+" = "+strings.Join(h.values, ", "))
	}
	for _, domain := range d.system {
		lines = append(lines, domain+" = server:system", "*."+domain+" = server:system")
	}
	for _, r := range tr.dnsRules {
		server := surgeDNSServer(r.server)
		for _, domain := range r.domains {
			lines = append(lines, domain+" = "+server)
		}
		for _, suffix := range r.suffixes {
			lines = append(lines, suffix+" = "+server, "*."+suffix+" = "+server)
		}
		for _, name := range r.ruleSets {
			lines = append(lines, "RULE-SET:"+tr.ruleSets[name].url+" = "+server)
		}
	}
	return lines
}

// ---------- mihomo / Stash ----------

// yamlPair、yamlMap 按写入顺序输出 YAML 映射。
type yamlPair struct {
	key   string
	value interface{}
}

type yamlMap []yamlPair

func orderedYAMLNode(v interface{}) (*yaml.Node, error) {
	switch value := v.(type) {
	case yamlMap:
		node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, p := range value {
			child, err := orderedYAMLNode(p.value)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: p.key}, child)
		}
		return node, nil
	case []interface{}:
		node := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range value {
			child, err := orderedYAMLNode(item)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, child)
		}
		return node, nil
	default:
		return yamlValueToNode(v)
	}
}

// yamlHostSupported：mihomo、Stash 的 hosts 只认整段通配（*.example.com、+.example.com）。
func yamlHostSupported(domain string) bool {
	rest := domain
	if strings.HasPrefix(rest, "*.") || strings.HasPrefix(rest, "+.") {
		rest = rest[2:]
	}
	return !strings.Contains(rest, "*")
}

func (tr *universalTranslator) yamlSettings() yamlMap {
	d := tr.t.dns
	formatName := "mihomo"
	if tr.family == targetStash {
		formatName = "Stash"
	}

	hosts := yamlMap{}
	for _, h := range d.hosts {
		switch {
		case h.isAlias():
			tr.warnf("hosts %s：%s 不支持指向另一个域名，已去掉", h.domain, formatName)
		case !yamlHostSupported(h.domain):
			tr.warnf("hosts %s：%s 只支持整段通配，已去掉", h.domain, formatName)
		case len(h.values) == 1:
			hosts = append(hosts, yamlPair{h.domain, h.values[0]})
		default:
			hosts = append(hosts, yamlPair{h.domain, interfaceList(h.values)})
		}
	}

	policy := yamlMap{}
	seen := map[string]bool{}
	addPolicy := func(key, server string) {
		if seen[key] {
			tr.warnf("DNS 规则 %s 重复，只保留第一条", key)
			return
		}
		seen[key] = true
		policy = append(policy, yamlPair{key, server})
	}
	for _, domain := range d.system {
		addPolicy("+."+domain, "system")
	}
	for _, r := range tr.dnsRules {
		for _, domain := range r.domains {
			addPolicy(domain, r.server)
		}
		for _, suffix := range r.suffixes {
			addPolicy("+."+suffix, r.server)
		}
		if len(r.ruleSets) > 0 {
			if tr.family == targetStash {
				tr.warnf("DNS 规则 rule_set = %s：Stash 不支持按规则集指定 DNS，已去掉", strings.Join(r.ruleSets, "、"))
			} else {
				addPolicy("rule-set:"+strings.Join(r.ruleSets, ","), r.server)
			}
		}
	}

	dns := yamlMap{
		{"enable", true},
		{"ipv6", false},
		{"listen", "127.0.0.1:1053"},
	}
	if d.fakeIP {
		filter := []interface{}{"+.lan", "+.local"}
		for _, domain := range append(append([]string{}, d.system...), d.realIP...) {
			filter = append(filter, "+."+domain)
		}
		dns = append(dns,
			yamlPair{"enhanced-mode", "fake-ip"},
			yamlPair{"fake-ip-range", "198.18.0.1/16"},
			yamlPair{"fake-ip-filter-mode", "blacklist"},
			yamlPair{"fake-ip-filter", filter},
		)
	} else {
		dns = append(dns, yamlPair{"enhanced-mode", "redir-host"})
	}
	dns = append(dns,
		yamlPair{"prefer-h3", false},
		yamlPair{"respect-rules", true},
		yamlPair{"use-hosts", len(hosts) > 0},
		yamlPair{"use-system-hosts", true},
		yamlPair{"default-nameserver", interfaceList(d.bootstrap)},
		yamlPair{"proxy-server-nameserver", interfaceList(d.servers)},
		yamlPair{"nameserver", interfaceList(d.servers)},
	)
	if len(policy) > 0 {
		dns = append(dns, yamlPair{"nameserver-policy", policy})
	}

	settings := yamlMap{
		{"allow-lan", true},
		{"mode", "rule"},
		{"external-controller", "127.0.0.1:7892"},
		{"port", 7890},
		{"socks-port", 7891},
		{"ipv6", false},
		{"dns", dns},
	}
	if len(hosts) > 0 {
		settings = append(settings, yamlPair{"hosts", hosts})
	}
	return append(settings,
		yamlPair{"sniffer", yamlMap{
			{"enable", true},
			{"sniff", yamlMap{
				{"HTTP", yamlMap{{"ports", []interface{}{80, "8080-8880"}}, {"override-destination", true}}},
				{"TLS", yamlMap{{"ports", []interface{}{443, 8443}}}},
				{"QUIC", yamlMap{{"ports", []interface{}{443, 8443}}}},
			}},
		}},
		yamlPair{"tun", yamlMap{
			{"enable", true},
			{"auto-route", true},
			{"auto-redirect", true},
			{"auto-detect-interface", true},
		}},
		yamlPair{"proxies", []interface{}{}},
	)
}

// ---------- sing-box ----------

// singBoxDNS 生成 sing-box 的 DNS：固定解析、系统 DNS 的域名、DNS 规则在前，
// 然后按路由规则的顺序，直连的域名用默认 DNS，走代理的用经代理查询的 DNS。
func (tr *universalTranslator) singBoxDNS(final string) map[string]interface{} {
	d := tr.t.dns
	servers := []interface{}{map[string]interface{}{"type": "local", "tag": "dns_local"}}
	// tags：DNS 服务器（地址 + 经由的出站）→ 已声明的 tag，同一个服务器只声明一次
	tags := map[string]string{}
	resolver := "dns_local"
	if len(d.bootstrap) > 0 {
		server, _ := parseDNSServer(d.bootstrap[0])
		entry := map[string]interface{}{"type": "udp", "tag": "dns_bootstrap", "server": server.host}
		if server.port != 0 {
			entry["server_port"] = server.port
		}
		servers = append(servers, entry)
		resolver = "dns_bootstrap"
		tags[strings.TrimSpace(d.bootstrap[0])+"\x00"] = "dns_bootstrap"
	}
	add := func(s, tag, detour string) string {
		key := strings.TrimSpace(s) + "\x00" + detour
		if existing, ok := tags[key]; ok {
			return existing
		}
		server, _ := parseDNSServer(s)
		if server.scheme == "system" {
			return "dns_local"
		}
		entry := map[string]interface{}{"type": server.scheme, "tag": tag, "server": server.host}
		if server.port != 0 {
			entry["server_port"] = server.port
		}
		if server.scheme == "https" && server.path != "" && server.path != "/dns-query" {
			entry["path"] = server.path
		}
		if net.ParseIP(server.host) == nil {
			entry["domain_resolver"] = resolver
		}
		if detour != "" {
			entry["detour"] = detour
		}
		servers = append(servers, entry)
		tags[key] = tag
		return tag
	}

	direct := add(d.servers[0], "dns_direct", "")
	proxy := ""
	proxyFinal := final != "" && !strings.EqualFold(final, "DIRECT")
	if len(d.proxyServers) > 0 && proxyFinal {
		proxy = add(d.proxyServers[0], "dns_proxy", final)
	}

	var rules []map[string]interface{}
	predefined := map[string]interface{}{}
	var hostDomains []interface{}
	for _, h := range d.hosts {
		switch {
		case h.isAlias():
			tr.warnf("hosts %s：sing-box 不支持指向另一个域名，已去掉", h.domain)
		case strings.Contains(h.domain, "*"):
			tr.warnf("hosts %s：sing-box 不支持通配，已去掉", h.domain)
		default:
			predefined[h.domain] = interfaceList(h.values)
			hostDomains = append(hostDomains, h.domain)
		}
	}
	if len(predefined) > 0 {
		servers = append(servers, map[string]interface{}{"type": "hosts", "tag": "dns_hosts", "predefined": predefined})
		rules = append(rules, map[string]interface{}{"domain": hostDomains, "server": "dns_hosts"})
	}

	if len(d.system) > 0 {
		rules = appendSingBoxDNSRule(rules, "domain_suffix", d.system, "dns_local")
	}
	for i, r := range tr.dnsRules {
		server := add(r.server, fmt.Sprintf("dns_rule_%d", i+1), "")
		if len(r.domains) > 0 {
			rules = appendSingBoxDNSRule(rules, "domain", r.domains, server)
		}
		if len(r.suffixes) > 0 {
			rules = appendSingBoxDNSRule(rules, "domain_suffix", r.suffixes, server)
		}
		if len(r.ruleSets) > 0 {
			rules = appendSingBoxDNSRule(rules, "rule_set", r.ruleSets, server)
		}
	}

	// 按路由规则推出来的：只看域名条件，只有 IP 段的规则集与拒绝的不管
	for _, r := range tr.rules {
		up := strings.ToUpper(r.policy)
		if strings.HasPrefix(up, "REJECT") {
			continue
		}
		server := direct
		if up != "DIRECT" {
			if proxy == "" {
				continue
			}
			server = proxy
		}
		switch r.kind {
		case "RULE-SET":
			if rs, ok := tr.ruleSets[r.payload]; ok && !rs.ipOnly {
				rules = appendSingBoxDNSRule(rules, "rule_set", []string{r.payload}, server)
			}
		case "DOMAIN":
			rules = appendSingBoxDNSRule(rules, "domain", []string{r.payload}, server)
		case "DOMAIN-SUFFIX":
			rules = appendSingBoxDNSRule(rules, "domain_suffix", []string{strings.TrimPrefix(r.payload, ".")}, server)
		case "DOMAIN-KEYWORD":
			rules = appendSingBoxDNSRule(rules, "domain_keyword", []string{r.payload}, server)
		}
	}

	finalServer := direct
	if proxy != "" {
		finalServer = proxy
	}
	// 末尾和兜底同一个 DNS 的规则可以省掉
	for len(rules) > 0 && rules[len(rules)-1]["server"] == finalServer {
		rules = rules[:len(rules)-1]
	}

	out := map[string]interface{}{
		"servers":         servers,
		"final":           finalServer,
		"strategy":        "prefer_ipv4",
		"reverse_mapping": true,
	}
	if len(rules) > 0 {
		list := make([]interface{}, len(rules))
		for i, r := range rules {
			list[i] = r
		}
		out["rules"] = list
	}
	return out
}

// appendSingBoxDNSRule 追加一条 DNS 规则；与上一条同一个条件、同一个 DNS 时并进上一条。
func appendSingBoxDNSRule(rules []map[string]interface{}, key string, values []string, server string) []map[string]interface{} {
	if n := len(rules); n > 0 {
		prev := rules[n-1]
		if prev["server"] == server && len(prev) == 2 {
			if list, ok := prev[key].([]interface{}); ok {
				for _, v := range values {
					if !containsInterface(list, v) {
						list = append(list, v)
					}
				}
				prev[key] = list
				return rules
			}
		}
	}
	return append(rules, map[string]interface{}{key: interfaceList(values), "server": server})
}

func containsInterface(list []interface{}, v string) bool {
	for _, item := range list {
		if s, ok := item.(string); ok && s == v {
			return true
		}
	}
	return false
}
