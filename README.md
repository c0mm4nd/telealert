# TeleAlert

TeleAlert 是一个面向 EVM 兼容链的 Telegram 区块链监控告警 Bot，支持监控合约状态、合约事件和地址交易，并将告警实时发送到 Telegram。

如果你只是想直接使用，现在已经部署在 [@c0mm4nd_telealert_bot](https://t.me/c0mm4nd_telealert_bot)。如果你希望使用自己的 Bot Token、RPC、链配置，或私有化部署，也可以自行搭建。

## 在线使用

- 直接打开 [@c0mm4nd_telealert_bot](https://t.me/c0mm4nd_telealert_bot)
- 发送 `/start`
- 按按钮或使用 `/newmonitor` 创建监控

## 功能特性

- 支持四类监控：状态监控、事件监控、交易监控、余额监控
- 状态监控可调用任意合约方法监控返回值变化
- 如配置 `ETHERSCAN_API_KEY`，可优先自动补全已验证只读方法 ABI
- 写方法通过 `eth_call` 本地模拟执行，不会上链
- 内置利率 preset 和常见 DEX pool price / pool transaction preset
- 支持多链 EVM 网络，默认包含 Ethereum、BNB Smart Chain、Polygon、Arbitrum、Optimism、Base、Avalanche 等
- 通过 Telegram 向导交互式创建、编辑、暂停、恢复和删除监控
- 内置告警去重、限流、多 RPC 故障转移、自动重试和运行时状态持久化
- 使用 SQLite 持久化配置和告警历史，部署简单

## 自行搭建

### 前置要求

- Go `1.24+`
- Telegram Bot Token（从 [@BotFather](https://t.me/botfather) 获取）
- 可用的 EVM RPC 节点

### 本地运行

```bash
git clone https://github.com/c0mm4nd/telealert.git
cd telealert
cp .env.example .env
cp configs/config.yaml.example configs/config.yaml
go mod download
go run cmd/telealert/main.go
```

在 `.env` 中至少配置：

```bash
TELEGRAM_BOT_TOKEN=your_bot_token_here
```

可选环境变量：

```bash
TELEALERT_IMAGE=ghcr.io/c0mm4nd/telealert:latest
ALCHEMY_API_KEY=your_alchemy_key
INFURA_API_KEY=your_infura_key
ETHERSCAN_API_KEY=your_etherscan_api_key
ETHERSCAN_API_URL=https://api.etherscan.io/v2/api
```

也可以先编译再运行：

```bash
go build -o telealert cmd/telealert/main.go
./telealert
```

### Docker 部署

```bash
cp .env.example .env
cp configs/config.yaml.example configs/config.yaml
docker compose up -d
```

`docker-compose.yml` 默认使用 `ghcr.io/c0mm4nd/telealert:latest`，并会挂载本地的 `data/`、`logs/`、`backups/` 和 `configs/`。如果要切换到其他 tag 或你自己的镜像，可在 `.env` 中覆盖 `TELEALERT_IMAGE`。

## 镜像发布

仓库已配置 GitHub Actions 自动发布 Docker 镜像到 GHCR：

- push 到 `main` 时发布分支镜像和 `latest`
- push `v*` tag 时发布对应版本 tag

默认镜像地址：

```text
ghcr.io/c0mm4nd/telealert:latest
```

## 常用命令

- `/start`：开始使用
- `/help`：查看帮助
- `/chains`：查看支持链
- `/newmonitor`：新建监控
- `/mymonitors`：查看我的监控
- `/monitor <id>`：查看单个监控详情
- `/editmonitor <id>`：编辑监控
- `/pausemonitor <id>`：暂停监控
- `/resumemonitor <id>`：恢复监控
- `/deletemonitor <id>`：删除监控
- `/recentalerts [n]`：查看最近告警
- `/stats`：查看系统统计
- `/cancel`：取消当前创建或编辑流程

## 监控能力

### 状态监控

适合监控任意合约方法返回值，例如：

- `totalSupply()`
- `paused()`
- `ownerOf(uint256)`
- `balanceOf(address)`

支持条件包括变化、等于、不等于、字符串包含等。

### 事件监控

适合监听合约事件和 topics，例如：

- `Transfer(address,address,uint256)`
- `Approval(address,address,uint256)`

### 交易监控

适合监控某地址的转入、转出或双向交易，也支持最小金额过滤和部分 DEX pool transaction preset。

## 配置文件

- `.env`：敏感配置和外部 API Key
- `configs/config.yaml`：应用运行参数
- `configs/chains.yaml`：支持链和 RPC 列表
- `data/`：SQLite 数据库
- `logs/`：运行日志

## 文档

- [使用指南](./USAGE.md)
- [快速开始：合约状态监控](./docs/quick-start-state-monitoring.md)
- [状态监控示例](./docs/state-monitoring-examples.md)
- [更新日志](./CHANGELOG.md)

## 开发

运行测试：

```bash
go test ./...
```

说明：仓库中包含真实 RPC 集成测试，运行时需要网络可用以及对应外部依赖可访问。

## 许可证

MIT
