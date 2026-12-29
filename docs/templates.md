# 规则模板语法

内置模板文件位于 [`template/`](../template/) 目录，可直接下载使用或在 Web 控制台上传自定义模板。

## Clash Meta / Stash（YAML）

在 `proxy-groups` 中支持以下扩展字段，生成时自动处理并从输出中删除。

### `filter` — 节点过滤

```yaml
proxy-groups:
  - name: 🇸🇬 新加坡
    type: url-test
    filter: "SG|新加坡|Singapore"    # 正则，仅匹配的节点进入该组
    proxies: ["__NODES__"]
    url: http://cp.cloudflare.com/generate_204
    interval: 300
```

### `exclude-filter` — 排除节点

```yaml
  - name: 🇸🇬 新加坡（精品线路）
    type: url-test
    filter: "SG|新加坡"
    exclude-filter: "IPLC|BGP|中转"  # 在 filter 结果中再排除
    proxies: ["__NODES__"]
```

### `dialer-proxy` — 链式代理（中转落地）

```yaml
  - name: 🇺🇸 美国 via 新加坡
    type: select
    filter: "US|美国"
    dialer-proxy: "SG|新加坡"        # 正则匹配第一个新加坡节点作为中转
    proxies: ["__NODES__"]
```

`url` 和 `benchmark-url` 可混写；生成时按目标客户端自动规范化（Clash Meta 输出 `url`，Stash 输出 `benchmark-url`）。

## TOML（通用模板）

TOML 模板有两种用法：

- **生成 TOML 配置**：模板就是最终配置。生成时服务端写入订阅节点（`[[nodes]]`，TOML 表达不了的节点类型不写）、展开 `[[groups]]` 成员（`__NODES__`、`filter`、`exclude-filter`；`selected` 不是成员时改为第一个成员）、去掉策略不存在的规则，其余内容原样输出。
- **生成其他格式**：配置策略的输出格式选 Surge、mihomo、Stash 或 sing-box 时，分组、规则、规则集、DNS 翻译成该格式的写法，再按该格式生成。一份 TOML 模板就能给所有格式用。

```toml
[[groups]]
name = "🇺🇸 美国"
kind = "url-test"              # select / url-test / fallback / load-balance
proxies = ["__NODES__"]
filter = "US|美国"             # 正则，仅匹配的节点进入该组
exclude-filter = "测试"        # 在 filter 结果中再排除
url = "http://cp.cloudflare.com/generate_204"
interval = 600                 # 秒
```

### 各格式的设置

日志、入站（TUN）、嗅探、端口、测速地址这类只属于某个格式的设置由服务端按内置默认生成，模板里不用写。DNS 写在 `[dns]`，各格式按自己的写法生成；不写的项用内置默认：

```toml
[dns]
servers = ["https://223.5.5.5/dns-query", "https://doh.pub/dns-query"]   # 默认 DNS：IP、https://、tls://、quic:// 或 system
bootstrap = ["223.5.5.5", "119.29.29.29"]                                # 解析上面 DNS 服务器域名用的 IP
proxy_servers = ["https://1.1.1.1/dns-query"]                            # 经代理查询的 DNS，给走代理的域名用；写 [] 表示不用
fake_ip = true                                                           # mihomo、Stash 是否用 fake-ip
system = ["corp.example.com"]                                            # 交给系统 DNS 并返回真实 IP（含子域名）
real_ip = ["github.com"]                                                 # 返回真实 IP，不用 fake-ip（含子域名）

[dns.hosts]
"router.lan" = "192.168.1.1"
"dns.alidns.com" = ["223.5.5.5", "223.6.6.6"]

[[dns.rules]]                    # 指定域名或规则集用哪个 DNS
rule_set = "tencent"             # 也可写 domain、domain_suffix
server = "https://doh.pub/dns-query"
only = ["surge"]                 # 与规则一样可写 only / except
```

各格式的写法：

| | Surge | mihomo / Stash | sing-box |
|---|---|---|---|
| `servers` / `bootstrap` | `encrypted-dns-server`、`dns-server` | `nameserver`、`default-nameserver` | 默认 DNS（`dns_direct`） |
| `proxy_servers` | — | — | 走代理的域名经兜底出站查询（`dns_proxy`） |
| `system` | `[Host]` 的 `server:system` 与 `always-real-ip` | `nameserver-policy` 的 `system` 与 `fake-ip-filter` | `local` DNS |
| `real_ip` | `always-real-ip` | `fake-ip-filter` | — |
| `hosts` | `[Host]` | `hosts`（只支持整段通配，不支持指向域名） | `hosts` DNS（不支持通配、指向域名） |
| `dns.rules` | `[Host]` | `nameserver-policy`（Stash 不支持按规则集） | DNS 规则 |

sing-box 另外按路由规则的顺序生成 DNS 规则：直连的域名用默认 DNS，走代理的用经代理查询的 DNS。某个格式表达不了的项会去掉并在校验时列出。

`[targets.<格式>]` 里可以给该格式的每个规则集附加字段，`{name}` 换成规则集名：

```toml
[targets.sing-box]
rule_set_options = { update_interval = "1d" }
[targets.mihomo]
rule_set_options = { interval = 86400, path = "./ruleset/{name}.txt" }
```

格式名有 `toml`、`surge`、`mihomo`、`stash`、`sing-box`，`yaml` 输出沿用 `mihomo` 的设置。

### 规则集

```toml
[[rule_sets]]
name = "domestic"
url = "https://ruleset.skk.moe/List/non_ip/domestic.conf"   # 也可写 source = "skk:non_ip/domestic"
[[rule_sets]]
name = "need_direct"
url = "/rulesets/need_direct?target=surge"                 # 也可写 source = "ruleflow:need_direct"
```

`url` 是 ruleset.skk.moe 的列表或本服务的 `/rulesets/` 时，生成各格式时换成该格式的地址：mihomo / Stash 用 Clash 版文本，sing-box 用对应的规则集文件，Surge 的域名集写成 `DOMAIN-SET`。其他地址按 Surge 格式的规则列表处理，sing-box 用不了。`behavior`（classical / domain / ipcidr）一般不用写。只输出被规则引用到的规则集；`/rulesets/` 路径生成时补成完整地址。

### 按格式取舍

```toml
rules = [
  { rule = "RULE-SET,home,DIRECT", only = ["toml"] },
  { rule = "RULE-SET,home,🏠 Home", except = ["toml"] },
  "MATCH,🚀 Proxy",
]

[[groups]]
name = "🏠 Home"
kind = "select"
proxies = ["__NODES__"]
filter = "wireguard-home"
except = ["toml"]              # 不用于 TOML；only = [...] 则只用于这些格式
[groups.mihomo]                # 只加给 mihomo 的字段
hidden = true
```

分组被某个格式排除时，指向它的规则随之去掉。

`only` / `except` 用来让某个格式有意走不同的规则。格式不支持的规则会自动去掉，不用写 `except`，否则以后支持了也不会生效。

### 规则写法

简单的规则写成一行 `类型,内容,策略[,选项]`；要同时满足几个条件时写成表：

```toml
rules = [
  "RULE-SET,domestic,DIRECT",
  { network = "udp", port = 443, policy = "REJECT" },
  { domain_suffix = ["github.com", "gitlab.com"], port = [22, "8000-8100"], policy = "🚀 Proxy" },
  { rule_set = "home", policy = "DIRECT", no_resolve = true, only = ["toml"] },
  "MATCH,🚀 Proxy",
]
```

- 条件有 `network`（`tcp` / `udp`）、`domain`、`domain_suffix`、`domain_keyword`、`domain_wildcard`、`rule_set`、`ip_cidr`、`port`，写在同一条里的都要满足；
- 一个条件写成数组时，命中其中任意一个即可。除端口外会展开成多条规则，最多 64 条，再多请用规则集；
- `no_resolve = true` 只和 `ip_cidr`、`rule_set` 一起用；`only`、`except` 照常可用；
- 其他类型和 `OR`、`NOT` 仍写成一行，如 `{ rule = "GEOIP,CN,DIRECT", only = ["surge"] }`。

生成时换成各格式的写法：

- `MATCH` / `FINAL`、`DEST-PORT` / `DST-PORT`、`PROTOCOL,TCP|UDP` / `NETWORK` 互通；
- `REJECT-DROP`、`REJECT-NO-DROP` 在各格式写成它支持的拒绝方式（sing-box 是 `reject` 动作）；
- 端口写 `443`、`8000-8100`、`>=1000`，多个用 `/` 连接（`22/80`），各格式换成自己的写法，Surge、Stash 拆成 `OR`；
- `no-resolve`、`extended-matching` 这类选项只保留该格式认识的；
- sing-box 写成路由规则，相邻且条件同类、去向相同的合并成一条，`MATCH` 写成 `route.final`。

TOML（Xenon）支持 `DOMAIN` 系列、`IP-CIDR`、`RULE-SET`、`DST-PORT`、`NETWORK`（`TCP` / `UDP`）和 `AND`；后三种要 2026-12-29 之后的 Xenon，旧版会跳过它们。

某个格式不支持的规则（例如 TOML、sing-box 没有 `GEOIP`）会去掉。模板页的“校验”会逐个格式生成一遍，列出生成失败的格式和去掉的内容。完整示例见 [`template/config.toml`](../template/config.toml)。

## Surge（INI）

```ini
[Proxy]
__NODES__

[Proxy Group]
🇸🇬 SG = url-test, __NODES__, policy-regex-filter=SG|新加坡, url=http://cp.cloudflare.com/generate_204, interval=300
🤖 AI = select, __NODES__, policy-regex-filter=US|美国, exclude-filter=IPLC|BGP, dialer-proxy=🇸🇬 SG

[Rule]
RULE-SET,https://ruleset.skk.moe/Clash/non_ip/ai.txt,🤖 AI
FINAL,🇸🇬 SG
```

使用 `policy-regex-filter=` 按正则筛选节点。生成后 `policy-regex-filter=`、`exclude-filter=`、`dialer-proxy=` 均不保留；`dialer-proxy` 翻译为节点行的 `underlying-proxy=` 参数。

> `dialer-proxy` 只作用到该组实际展开的节点，中转目标优先按组名匹配，找不到时再按节点名匹配。
