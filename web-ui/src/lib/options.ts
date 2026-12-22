/** Select 的选项；value 为 null 表示“全部 / 未选择”。 */
export type SelectOption = { value: string | null; label: string };

const TEMPLATE_BASE = "https://github.com/0xUnixIO/RuleFlow/blob/main/template";

/** 配置输出格式：value 与后端存储值一致，label 用于界面显示。 */
export const TARGETS = [
  { value: "mihomo", label: "Mihomo", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "yaml", label: "YAML", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "toml", label: "TOML", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "stash", label: "Stash", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "surge", label: "Surge", example: `${TEMPLATE_BASE}/surge.conf` },
  { value: "sing-box", label: "Sing-Box", example: `${TEMPLATE_BASE}/sing-box.json` },
];

export function targetLabel(value: string): string {
  return TARGETS.find((t) => t.value === value)?.label ?? value;
}

// 后端支持的节点协议（节点表单与订阅“包含协议”过滤共用）
export const NODE_PROTOCOLS = ["vless", "ss", "anytls", "wireguard", "tailscale", "hysteria2", "tuic", "nyx", "tsubasa"];
