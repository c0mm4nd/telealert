# TeleAlert - Telegram区块链监控告警Bot

TeleAlert 是一个基于 Golang 的 Telegram Bot，用于监控 EVM 兼容区块链的链上活动并实时告警。

## 功能特性

- 🔔 **多类型监控**
  - 智能合约事件监控 (Events/Logs)
  - 账户余额监控
  - 交易活动监控

- ⛓️ **多链支持**
  - 支持所有 EVM 兼容区块链
  - 预配置主流链：Ethereum, BSC, Polygon, Arbitrum, Optimism, Avalanche, Base

- 👥 **多用户支持**
  - 每个用户独立的监控配置
  - 数据隔离和权限管理

- 💬 **友好交互**
  - Telegram Bot 交互式配置
  - 实时告警通知
  - 丰富的命令支持

- 🔄 **高可靠性**
  - 多 RPC 端点故障转移
  - 告警去重和节流
  - 自动重试机制

## 快速开始

### 前置要求

- Go 1.22+
- Telegram Bot Token (从 [@BotFather](https://t.me/botfather) 获取)
- RPC 节点访问 (公共节点或私有节点)

### 安装

1. **克隆项目**
```bash
git clone https://github.com/c0mm4nd/telealert.git
cd telealert
```

2. **安装依赖**
```bash
go mod download
```

3. **配置**

创建配置文件:
```bash
cp configs/config.yaml.example configs/config.yaml
```

设置环境变量:
```bash
export TELEGRAM_BOT_TOKEN="your_bot_token_here"
```

或者直接在 `configs/config.yaml` 中配置。

4. **运行**
```bash
go run cmd/telealert/main.go
```

或者编译后运行:
```bash
go build -o telealert cmd/telealert/main.go
./telealert
```

### Docker 部署

```bash
# 构建镜像
docker build -t telealert .

# 运行容器
docker run -d \
  --name telealert \
  -e TELEGRAM_BOT_TOKEN="your_bot_token" \
  -v $(pwd)/data:/root/data \
  -v $(pwd)/logs:/root/logs \
  telealert
```

使用 docker-compose:
```bash
docker-compose up -d
```

## 使用指南

### Telegram Bot 命令

- `/start` - 开始使用并注册
- `/help` - 显示帮助信息
- `/chains` - 查看支持的区块链
- `/newmonitor` - 创建新监控
- `/mymonitors` - 查看我的监控列表
- `/deletemonitor` - 删除监控
- `/pause` - 暂停监控
- `/resume` - 恢复监控
- `/alerts` - 查看最近的告警历史
- `/stats` - 查看统计信息

### 创建监控示例

#### 1. 事件监控

监控 USDC 合约的 Transfer 事件:

```
/newmonitor
→ 选择: 事件监控
→ 选择: Ethereum
→ 输入合约地址: 0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48
→ 选择事件: Transfer
→ 设置检查间隔: 60秒
```

#### 2. 余额监控

监控钱包 ETH 余额变化:

```
/newmonitor
→ 选择: 余额监控
→ 选择: Ethereum
→ 输入地址: 0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb
→ 选择代币: 原生代币 (ETH)
→ 条件: 变化 >= 1 ETH
→ 检查间隔: 300秒
```

#### 3. 交易监控

监控地址的交易活动:

```
/newmonitor
→ 选择: 交易监控
→ 选择: Ethereum
→ 输入地址: 0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb
→ 方向: 双向
→ 最小金额: 1 ETH
→ 检查间隔: 60秒
```

## 项目结构

```
telealert/
├── cmd/telealert/          # 应用入口
├── internal/               # 内部包
│   ├── bot/               # Telegram Bot
│   ├── monitor/           # 监控器
│   ├── chain/             # 区块链客户端
│   ├── alert/             # 告警系统
│   ├── storage/           # 数据存储
│   ├── config/            # 配置管理
│   └── models/            # 数据模型
├── pkg/                   # 公共包
│   ├── logger/            # 日志
│   ├── utils/             # 工具函数
│   └── abi/               # ABI 定义
├── configs/               # 配置文件
├── migrations/            # 数据库迁移
├── data/                  # 数据目录 (SQLite)
└── logs/                  # 日志目录
```

## 配置说明

### 应用配置 (configs/config.yaml)

主要配置项:

- `telegram.bot_token` - Bot Token
- `monitor.max_monitors_per_user` - 每用户最大监控数
- `monitor.default_check_interval` - 默认检查间隔
- `alert.dedup_window` - 告警去重窗口
- `chain.connection_timeout` - RPC 连接超时

### 链配置 (configs/chains.yaml)

支持添加自定义链:

```yaml
chains:
  - chain_id: 1
    name: "Ethereum"
    symbol: "ETH"
    rpc_urls:
      - "https://eth.llamarpc.com"
    explorer_url: "https://etherscan.io"
    decimals: 18
    is_active: true
```

## 开发

### 运行测试

```bash
go test ./...
```

### 编译

```bash
# Linux
GOOS=linux GOARCH=amd64 go build -o telealert-linux cmd/telealert/main.go

# macOS
GOOS=darwin GOARCH=amd64 go build -o telealert-mac cmd/telealert/main.go

# Windows
GOOS=windows GOARCH=amd64 go build -o telealert.exe cmd/telealert/main.go
```

## 贡献

欢迎提交 Issue 和 Pull Request！

## 许可证

MIT License

## 联系方式

- GitHub: [@c0mm4nd](https://github.com/c0mm4nd)

## 致谢

- [go-ethereum](https://github.com/ethereum/go-ethereum) - Ethereum Go 客户端
- [telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api) - Telegram Bot API
- [viper](https://github.com/spf13/viper) - 配置管理
- [zap](https://github.com/uber-go/zap) - 日志库
