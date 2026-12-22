-- 基础配置已取消：通用（TOML）模板生成其他格式时，各格式的设置由内置默认和模板的 [dns] 生成。
ALTER TABLE config_policies DROP COLUMN IF EXISTS base_template_name;
