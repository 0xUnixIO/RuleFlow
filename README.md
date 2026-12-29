<div align="center">

# RuleFlow

**自托管订阅转换服务** — 将代理订阅转换为多客户端配置文件

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go)](https://go.dev/)

</div>

## 🚀 安装

```bash
curl -fsSL https://raw.githubusercontent.com/0xUnixIO/RuleFlow/main/install.sh | sh
```

---

## ✨ 功能

- **多协议** — VLESS、Shadowsocks、AnyTLS、Hysteria2、TUIC v5、WireGuard、Tailscale（Surge / sing-box / toml）、Nyx / Tsubasa（仅 yaml / toml 目标）
- **多客户端** — Clash Meta、Stash、Surge、Sing-Box
- **规则模板** — YAML / INI / TOML 模板，支持节点过滤、分组、链式代理；TOML 通用模板写一份即可生成所有格式
- **可视化控制台** — Web 管理界面，管理订阅、节点、模板、策略
- **高性能** — Redis 缓存、并发同步、定时任务

---

## 📖 使用指南

使用流程、规则模板、卸载方法详见 [docs/使用指南.md](docs/使用指南.md)。

---

## 👨‍💻 开发指南

本地开发环境、技术栈、项目结构等详见 [DEVELOPMENT.md](DEVELOPMENT.md)。

---

## 📄 许可证

本项目采用 [MIT License](LICENSE) 开源协议。

Copyright (c) 2026 [0xUnixIO](https://github.com/0xUnixIO)

