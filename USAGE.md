# TeleAlert 使用指南

## 🚀 快速开始

### 启动 Bot
```bash
./scripts/start.sh
```

### 停止 Bot
```bash
./scripts/stop.sh
```

### 查看状态
```bash
./scripts/status.sh
```

### 查看日志
```bash
tail -f ./logs/telealert.log
```

### 诊断问题
```bash
./scripts/diagnose.sh
```

### 重置 Telegram 连接
```bash
./scripts/reset-telegram.sh
```

## 📱 Telegram Bot 命令

在 Telegram 中搜索 `@c0mm4nd_telealert_bot` 并发送以下命令：

- `/start` - 注册用户
- `/help` - 查看帮助信息
- `/chains` - 查看支持的区块链
- `/stats` - 查看系统统计
- `/mymonitors` - 查看我的监控（待实现）
- `/newmonitor` - 创建新监控（待实现）

## 🔧 配置

### 环境变量

编辑 `.env` 文件：

```bash
# Optional: override the default published image used by docker compose
TELEALERT_IMAGE=ghcr.io/c0mm4nd/telealert:latest

TELEGRAM_BOT_TOKEN=your_bot_token_here

# Optional: RPC API Keys for better rate limits
ALCHEMY_API_KEY=your_alchemy_key
INFURA_API_KEY=your_infura_key

# Optional: auto-complete verified read-only method ABI from Etherscan V2
ETHERSCAN_API_KEY=your_etherscan_api_key
ETHERSCAN_API_URL=https://api.etherscan.io/v2/api
```

### 应用配置

编辑 `configs/config.yaml` 来自定义应用设置：

- 数据库路径
- 监控间隔
- 告警限制
- 日志级别
- 等等

### 链配置

编辑 `configs/chains.yaml` 来添加或修改支持的区块链：

```yaml
chains:
  - chain_id: 1
    name: "Ethereum"
    symbol: "ETH"
    rpc_urls:
      - "https://eth.llamarpc.com"
      - "https://ethereum.publicnode.com"
    explorer_url: "https://etherscan.io"
    decimals: 18
```

## 🐛 故障排除

### 问题：Bot 启动后出现 "Conflict" 错误

**原因**：有多个 bot 实例同时运行，或 Telegram 的旧连接还未清除

**解决方案**：
1. 停止所有实例：`./scripts/stop.sh`
2. 等待 60 秒
3. 重置 Telegram：`./scripts/reset-telegram.sh`
4. 重新启动：`./scripts/start.sh`

### 问题：迁移失败 "duplicate column"

**原因**：数据库迁移已部分执行但未记录

**解决方案**：
```bash
# 删除数据库重新开始
rm -f ./data/telealert.db*
./scripts/start.sh
```

### 问题：RPC 连接失败

**原因**：免费 RPC 端点可能有限制或不可用

**解决方案**：
1. 使用自己的 RPC API Key（Alchemy, Infura）
2. 在 `configs/chains.yaml` 中更新 RPC URLs
3. 或者移除该链的配置

### 问题：Bot Token 无效

**原因**：Token 已过期或被撤销

**解决方案**：
1. 在 Telegram 中找到 @BotFather
2. 发送 `/mybots`
3. 选择你的 bot
4. 选择 "API Token" -> "Revoke current token"
5. 复制新 token 并更新 `.env` 文件
6. 重启 bot

## 📊 生产环境部署

### 使用 systemd（推荐）

创建服务文件 `/etc/systemd/system/telealert.service`:

```ini
[Unit]
Description=TeleAlert Blockchain Monitoring Bot
After=network.target

[Service]
Type=simple
User=your_user
WorkingDirectory=/path/to/telealert
ExecStart=/path/to/telealert/telealert
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

启用并启动服务：
```bash
sudo systemctl enable telealert
sudo systemctl start telealert
sudo systemctl status telealert
```

### 使用 Docker Compose

```bash
docker compose up -d
docker compose logs -f
docker compose stop
```

默认会拉取 `ghcr.io/c0mm4nd/telealert:latest`。如需切换镜像或 tag，可在 `.env` 中覆盖 `TELEALERT_IMAGE`。

## 🔒 安全建议

1. **保护 Bot Token**
   - 不要提交 `.env` 文件到 Git
   - 使用环境变量或密钥管理服务

2. **限制用户访问**
   - 在生产环境中实现用户白名单
   - 限制每用户的监控数量

3. **RPC 安全**
   - 使用自己的 RPC 节点或认证 API
   - 不要在配置文件中暴露 API Keys

4. **数据库备份**
   ```bash
   # 定期备份数据库
   cp ./data/telealert.db ./backups/telealert-$(date +%Y%m%d).db
   ```

## 📈 监控和维护

### 查看系统指标

```bash
# 查看内存使用
ps aux | grep telealert

# 查看日志大小
du -sh ./logs/

# 查看数据库大小
du -sh ./data/
```

### 日志轮转

编辑 `/etc/logrotate.d/telealert`:

```
/path/to/telealert/logs/*.log {
    daily
    rotate 7
    compress
    delaycompress
    notifempty
    create 0644 user group
}
```

## 🎯 下一步

- 实现交互式监控创建（`/newmonitor` 命令）
- 添加事件监控和交易监控
- 实现 WebSocket 实时订阅
- 添加 Web 管理界面
- 支持更多区块链网络

## 📞 获取帮助

- 查看 [README.md](README.md) 了解项目概览
- 查看 [docs/](docs/) 目录获取详细文档
- 查看 [CHANGELOG.md](CHANGELOG.md) 了解更新历史
- 查看 [PROJECT_SUMMARY.md](PROJECT_SUMMARY.md) 了解项目架构
