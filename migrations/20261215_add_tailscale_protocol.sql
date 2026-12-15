-- 节点协议新增 tailscale（Surge tailscale 策略 / sing-box tailscale endpoint）
ALTER TABLE nodes DROP CONSTRAINT IF EXISTS nodes_protocol_check;
ALTER TABLE nodes ADD CONSTRAINT nodes_protocol_check
    CHECK (protocol IN ('trojan', 'vmess', 'vless', 'ss', 'wireguard', 'anytls', 'hysteria2', 'tuic', 'tailscale'));
COMMENT ON COLUMN nodes.protocol IS '协议类型：trojan, vmess, vless, ss, wireguard, anytls, hysteria2, tuic, tailscale';
