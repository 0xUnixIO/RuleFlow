-- 配置策略可以单独指定基础配置：通用（TOML）模板生成其他格式时并入的同格式模板。
-- 留空时用模板里 [targets.<格式>] base 指定的。
ALTER TABLE config_policies ADD COLUMN IF NOT EXISTS base_template_name TEXT NOT NULL DEFAULT '';
