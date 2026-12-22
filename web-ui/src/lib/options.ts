/** Select 的选项；value 为 null 表示“全部 / 未选择”。 */
export type SelectOption = { value: string | null; label: string };

const TEMPLATE_BASE = "https://github.com/0xUnixIO/RuleFlow/blob/main/template";

/** 配置输出格式：value 与后端存储值一致，label 用于界面显示。 */
export const TARGETS = [
  { value: "mihomo", label: "Mihomo", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "yaml", label: "YAML", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "toml", label: "TOML", example: `${TEMPLATE_BASE}/config.toml` },
  { value: "stash", label: "Stash", example: `${TEMPLATE_BASE}/clash.yaml` },
  { value: "surge", label: "Surge", example: `${TEMPLATE_BASE}/surge.conf` },
  { value: "sing-box", label: "Sing-Box", example: `${TEMPLATE_BASE}/sing-box.json` },
];

/** 模板类型：TOML 模板是通用模板，可以生成所有输出格式。 */
export const TEMPLATE_TYPES = TARGETS.map((t) => (t.value === "toml" ? { ...t, label: "通用（TOML）" } : t));

/** 某个输出格式可以使用的模板类型：同格式的模板（yaml 与 mihomo 同为 mihomo 格式的 YAML，可以互用），以及通用（TOML）模板。 */
export function templateTargetsFor(target: string): string[] {
  const native = target === "yaml" || target === "mihomo" ? ["mihomo", "yaml"] : [target];
  return native.includes("toml") ? native : [...native, "toml"];
}

/** 可以作为某个输出格式基础配置的模板类型：同格式的模板，mihomo、yaml、Stash 同为 YAML，可以互用。 */
export function baseTemplateTargetsFor(target: string): string[] {
  if (target === "mihomo" || target === "yaml" || target === "stash") return ["mihomo", "yaml", "stash"];
  return target === "toml" ? [] : [target];
}

export function targetLabel(value: string): string {
  return TARGETS.find((t) => t.value === value)?.label ?? value;
}

export function templateTypeLabel(value: string): string {
  return TEMPLATE_TYPES.find((t) => t.value === value)?.label ?? value;
}

// 后端支持的节点协议（节点表单与订阅“包含协议”过滤共用）
export const NODE_PROTOCOLS = ["vless", "ss", "anytls", "wireguard", "tailscale", "hysteria2", "tuic", "nyx", "tsubasa"];
