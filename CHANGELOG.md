# Changelog

## v1.2.0 — 2026-12-23

### 修复

- 引擎进程生命周期改为 PID 文件持久化管理，打通跨命令 `start` / `stop` / `status` / `log`
- `start` 启动时自动重定向 stdout/stderr 至 `~/.config/ProxyMan/logs/<engine>.log`，并支持省略配置文件路径
- `stop` 改为先发送 `SIGTERM` 优雅退出，超时后再 `SIGKILL`
- 统一 `v2ray`/`xray` 与 `clash`/`mihomo` 别名归一化
- 修复 Mihomo 单文件 `.gz` 解压失败问题，新增 pure-Go `.gz`/`.tar.gz` 解压及 Zip Slip / Tar Slip 路径边界检查
- 修复 `SystemdServiceTemplate` 与 `WriteTProxyService` 对 Mihomo 误用 Xray 参数的问题
- 实现真正的 SHA256 校验（优先校验 GitHub Release `digest`，回退 `.dgst` / `sha256sums` 文件）
- 修复 GitHub API JSON 解析与 HTTP 超时/镜像回退
- 修复协议链接解析：VMess 数字端口、VLESS Reality/gRPC 参数、SIP002/传统 SS 格式、Hysteria2/TUIC/AnyTLS 认证与查询参数、短链接切片 panic、订阅多格式 base64
- 修复节点库 JSON 损坏时静默覆盖问题（自动备份并告警）
- 修复中文/emoji 节点名按字节截断乱码
- 修复 `config.LoadConfig` 在读取 `workdir` 前提前创建目录的问题
- 修复 `rules.Matcher` 域名后缀边界匹配

### 新增

- `test` 命令调用内核自检配置（`xray run -test` / `mihomo -t`）
- `apply` 新增 `--node` 参数；Xray 未指定时自动选择测速最快节点，并跳过不兼容协议；Mihomo 多节点时生成单个 `Auto` `url-test` 自动测速组
- `split` 在存在已保存节点时基于节点库重生成配置，不再直接覆盖为占位模板
- `system-proxy enable` 支持 `--port` 并自动检测当前运行引擎端口，`disable` 同步清理 `/etc/environment`
- `--dry-run` 覆盖 `install`、`uninstall`、`start`、`stop`、`remove`、`probe`、`config set`、`split`、`system-proxy`
- `--verbose` 改为全局持久选项
- 支持 Linux `amd64` 与 `arm64` 构建与安装脚本
- 补充 `parser`、`node`、`engine`、`config`、`rules` 单元测试及 GitHub Actions CI 工作流

### 变更

- 去重 `node/generate.go` 的 `Write*` 与 `Render*` 逻辑
- 修正 `Makefile` 的 `ldflags` 注入目标包路径与 `dist/` 目录创建
- 修正 `install.sh` 仓库地址、版本号、架构检测与 SHA256 校验

## v1.1.0 — 2026-09-30

### 新增

- 节点库：`import --store` 持久化节点链接与订阅，重复导入自动更新
- `list` 列出已保存节点，`remove <name>` 删除节点
- `probe [name...]` 测量 TCP 握手延迟，按速度排序并缓存结果
- `apply <engine> [mode]` 将节点库写入 Xray / Clash 配置，支持 `full` 与 `china-split`
- `log <engine>` 查看引擎日志，`-f` 实时跟踪
- `--dry-run` 全局预演开关，写操作不落盘

### 修复

- 修复节点库保存时的读写锁死锁
- 修复 `apply --dry-run` 仍实际写盘的问题
- `import` 支持协议由 4 种扩展至 7 种（新增 Hysteria、TUIC、AnyTLS）

### 变更

- 全量应用 gofmt

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - 2024-01-01

### Added

- **Core Features**
  - Xray-core (V2Ray) support with VMess, VLess, Trojan, Shadowsocks protocols
  - Mihomo (Clash Meta) support with VMess, VLess, Trojan, Shadowsocks, HTTP/HTTPS, SOCKS5, Tuic, Hysteria2 protocols
  - Unified CLI for managing both engines
  - Automatic engine download from GitHub releases
  - SHA256 verification for all downloads
  - GitHub mirror acceleration (ghfast.top)

- **Traffic Splitting**
  - Full proxy mode (all traffic through proxy)
  - China-split mode (domestic direct, international through proxy)
  - GEOIP/CN rules for automatic domestic traffic detection
  - GEOSITE rules for domain-based routing

- **Configuration Management**
  - Auto-generated config templates for both engines
  - Xray JSON config with inbound/outbound/routing
  - Mihomo YAML config with DNS, proxies, rules
  - Systemd service file generation

- **System Integration**
  - System proxy configuration (environment variables)
  - Systemd service support
  - Config file editing via $EDITOR

- **Commands**
  - `install` - Install engine binaries
  - `uninstall` - Remove engine binaries
  - `start` - Start engine with config
  - `stop` - Stop running engine
  - `status` - Show engine status
  - `config show/set/edit` - Configuration management
  - `split` - Traffic splitting configuration
  - `test` - Test engine configuration
  - `system-proxy` - System proxy management

- **Testing**
  - Unit tests for config generation
  - Unit tests for service file generation
  - Unit tests for protocol-specific configs

### Security

- SHA256 verification for all downloaded binaries
- Official GitHub release sources only
- Mirror acceleration for faster downloads in China
- Config file isolation per engine

## [Unreleased]

### Planned

- Support for more proxy protocols
- GUI configuration tool
- Multi-user support
- Traffic statistics
- Rule subscription support
- Docker container support

---

## Version History

- **v1.0.0** - Initial release with full protocol support
- **v0.9.0** - Beta testing
- **v0.8.0** - Alpha testing
- **v0.7.0** - Core development
- **v0.6.0** - Feature implementation
- **v0.5.0** - Basic framework
- **v0.4.0** - Design phase
- **v0.3.0** - Architecture planning
- **v0.2.0** - Requirements gathering
- **v0.1.0** - Project inception
