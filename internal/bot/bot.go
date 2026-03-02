package bot

import (
	"context"
	"fmt"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/monitor"
	"github.com/c0mm4nd/telealert/internal/storage"
	"go.uber.org/zap"
)

// Bot represents the Telegram bot
type Bot struct {
	api        *tgbotapi.BotAPI
	storage    *storage.DB
	monitorMgr *monitor.Manager
	log        *zap.Logger

	// Control
	wg     sync.WaitGroup
	closed bool
	mu     sync.Mutex
}

// New creates a new Telegram bot
func New(token string, storage *storage.DB, monitorMgr *monitor.Manager, log *zap.Logger) (*Bot, error) {
	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	log.Info("Telegram bot authorized",
		zap.String("username", api.Self.UserName),
	)

	return &Bot{
		api:        api,
		storage:    storage,
		monitorMgr: monitorMgr,
		log:        log,
	}, nil
}

// Start starts the bot
func (b *Bot) Start(ctx context.Context) {
	b.wg.Add(1)
	go b.run(ctx)

	b.log.Info("Telegram bot started")
}

// run is the main bot loop
func (b *Bot) run(ctx context.Context) {
	defer b.wg.Done()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 10 // Reduced from 60 to 10 seconds for faster shutdown

	updates := b.api.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			b.log.Info("Bot stopped by context")
			// Stop receiving updates immediately
			b.api.StopReceivingUpdates()
			return
		case update := <-updates:
			if update.Message == nil {
				continue
			}

			// Process message
			b.handleMessage(update.Message)
		}
	}
}

// handleMessage handles incoming messages
func (b *Bot) handleMessage(message *tgbotapi.Message) {
	// Get or create user
	user, err := b.storage.GetOrCreateUser(
		message.From.ID,
		message.From.UserName,
		message.From.FirstName,
		message.From.LastName,
		message.From.LanguageCode,
	)

	if err != nil {
		b.log.Error("Failed to get/create user", zap.Error(err))
		return
	}

	// Handle commands
	if message.IsCommand() {
		b.handleCommand(message, user)
		return
	}

	// Handle regular messages
	// TODO: Implement state machine for multi-step interactions
}

// handleCommand handles bot commands
func (b *Bot) handleCommand(message *tgbotapi.Message, user *models.User) {
	command := message.Command()

	b.log.Info("Received command",
		zap.String("command", command),
		zap.Int64("user_id", user.TelegramID),
	)

	var response string

	switch command {
	case "start":
		response = b.handleStart(user)
	case "help":
		response = b.handleHelp()
	case "chains":
		response = b.handleChains()
	case "stats":
		response = b.handleStats()
	default:
		response = "未知命令。请使用 /help 查看可用命令。"
	}

	b.sendMessage(message.Chat.ID, response)
}

// handleStart handles /start command
func (b *Bot) handleStart(user *models.User) string {
	return fmt.Sprintf(`👋 欢迎使用 TeleAlert！

TeleAlert 是一个强大的区块链监控告警系统。

您可以监控：
📊 合约事件 - 监听智能合约发出的事件
📈 合约状态 - 调用任意只读方法监控返回值
💸 交易活动 - 监控地址的交易

使用 /help 查看所有命令。

用户 ID: %d
`, user.ID)
}

// handleHelp handles /help command
func (b *Bot) handleHelp() string {
	return `📖 可用命令：

/start - 开始使用
/help - 显示此帮助信息
/chains - 查看支持的区块链
/stats - 查看系统统计
/mymonitors - 查看我的监控（待实现）
/newmonitor - 创建新监控（待实现）

更多功能正在开发中...`
}

// handleChains handles /chains command
func (b *Bot) handleChains() string {
	// Get chains from monitor manager
	// For now, return a placeholder
	return `⛓️ 支持的区块链：

1. Ethereum (ETH)
2. BNB Smart Chain (BNB)
3. Polygon (MATIC)
4. Arbitrum One
5. Optimism
6. Avalanche C-Chain
7. Base

更多链持续添加中...`
}

// handleStats handles /stats command
func (b *Bot) handleStats() string {
	stats := b.monitorMgr.GetStats()

	return fmt.Sprintf(`📊 系统统计：

活跃监控: %d
按类型分布: %v

系统运行正常 ✅`,
		stats["total_monitors"],
		stats["by_type"],
	)
}

// SendAlert sends an alert to a user (implements alert.AlertSender)
func (b *Bot) SendAlert(userID int64, message string) error {
	msg := tgbotapi.NewMessage(userID, message)
	msg.ParseMode = "Markdown"

	_, err := b.api.Send(msg)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	return nil
}

// sendMessage sends a message to a chat
func (b *Bot) sendMessage(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)

	if _, err := b.api.Send(msg); err != nil {
		b.log.Error("Failed to send message",
			zap.Int64("chat_id", chatID),
			zap.Error(err),
		)
	}
}

// Wait waits for the bot to shutdown
func (b *Bot) Wait() {
	b.wg.Wait()
	b.log.Info("Telegram bot stopped")
}

// Stop stops the bot
func (b *Bot) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return
	}
	b.closed = true

	b.log.Info("Stopping bot, waiting for getUpdates to timeout...")
	b.api.StopReceivingUpdates()
}
