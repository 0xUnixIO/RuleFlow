-- 配置策略新增 mihomo-copy 目标：clash-mihomo 格式，额外保留 Nyx / Tsubasa 节点
ALTER TABLE config_policies DROP CONSTRAINT IF EXISTS config_policies_target_check;
ALTER TABLE config_policies ADD CONSTRAINT config_policies_target_check
    CHECK (target IN ('clash-mihomo', 'mihomo-copy', 'stash', 'surge', 'sing-box'));
