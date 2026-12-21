-- 将目标名称 clash-mihomo 改为 mihomo，mihomo-copy 改为 yaml，并新增 toml
-- 先删旧约束再改数据：旧约束不认 mihomo / yaml，先 UPDATE 会违反约束
ALTER TABLE templates DROP CONSTRAINT IF EXISTS templates_target_check;
ALTER TABLE config_policies DROP CONSTRAINT IF EXISTS config_policies_target_check;

UPDATE templates SET target = 'mihomo' WHERE target = 'clash-mihomo';
UPDATE templates SET target = 'yaml' WHERE target = 'mihomo-copy';
UPDATE config_policies SET target = 'mihomo' WHERE target = 'clash-mihomo';
UPDATE config_policies SET target = 'yaml' WHERE target = 'mihomo-copy';

ALTER TABLE templates ADD CONSTRAINT templates_target_check
    CHECK (target IN ('mihomo', 'yaml', 'toml', 'stash', 'surge', 'sing-box', 'loon', 'shadowrocket'));

ALTER TABLE config_policies ADD CONSTRAINT config_policies_target_check
    CHECK (target IN ('mihomo', 'yaml', 'toml', 'stash', 'surge', 'sing-box'));
