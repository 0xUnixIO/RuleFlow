-- 节点协议新增 nyx、tsubasa（只写进 clash-mihomo 配置）；同时去掉已不再支持的 trojan、vmess
ALTER TABLE nodes DROP CONSTRAINT IF EXISTS nodes_protocol_check;
ALTER TABLE nodes ADD CONSTRAINT nodes_protocol_check
    CHECK (protocol IN ('vless', 'ss', 'wireguard', 'anytls', 'hysteria2', 'tuic', 'tailscale', 'nyx', 'tsubasa'));
COMMENT ON COLUMN nodes.protocol IS '协议类型：vless, ss, wireguard, anytls, hysteria2, tuic, tailscale, nyx, tsubasa';
