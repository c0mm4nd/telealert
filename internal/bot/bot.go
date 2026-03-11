package bot

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/monitor"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/pkg/utils"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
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

	sessionMu sync.RWMutex
	sessions  map[int64]*monitorWizardSession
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
		sessions:   make(map[int64]*monitorWizardSession),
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
			switch {
			case update.Message != nil:
				b.handleMessage(update.Message)
			case update.CallbackQuery != nil:
				b.handleCallbackQuery(update.CallbackQuery)
			}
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
	if b.handleWizardMessage(message, user) {
		return
	}
}

// handleCallbackQuery handles inline keyboard callbacks.
func (b *Bot) handleCallbackQuery(callback *tgbotapi.CallbackQuery) {
	if callback == nil || callback.From == nil {
		return
	}

	if b.handleWizardCallback(callback) {
		return
	}

	user, err := b.storage.GetOrCreateUser(
		callback.From.ID,
		callback.From.UserName,
		callback.From.FirstName,
		callback.From.LastName,
		callback.From.LanguageCode,
	)
	if err != nil {
		b.log.Error("Failed to get/create user from callback", zap.Error(err))
		b.answerCallbackQuery(callback.ID, "用户初始化失败")
		return
	}

	if b.handleCommandCallback(callback, user) {
		return
	}

	b.answerCallbackQuery(callback.ID, "暂不支持该操作。")
}

// handleCommand handles bot commands
func (b *Bot) handleCommand(message *tgbotapi.Message, user *models.User) {
	command := message.Command()
	args := strings.TrimSpace(message.CommandArguments())

	b.log.Info("Received command",
		zap.String("command", command),
		zap.Int64("user_id", user.TelegramID),
	)

	b.executeCommand(message.Chat.ID, user, command, args)
}

// handleStart handles /start command
func (b *Bot) handleStart(user *models.User) string {
	return fmt.Sprintf(`👋 欢迎使用 TeleAlert！

TeleAlert 是一个强大的区块链监控告警系统。

您可以监控：
📊 合约事件 - 监听智能合约发出的事件
📈 合约状态 - 调用任意方法监控返回值，写方法使用本地模拟不上链
💸 交易活动 - 监控地址的交易

使用下方按钮继续。

用户 ID: %d
`, user.ID)
}

// handleHelp handles /help command
func (b *Bot) handleHelp() string {
	return `📖 使用说明：

通过下方按钮可以进入：
- 新建监控
- 我的监控
- 最近告警
- 支持链
- 系统统计

监控详情页可直接点击按钮进行：
- 编辑
- 暂停 / 恢复
- 删除

支持创建：状态 / 余额 / 事件 / 交易 监控。

如已配置 ETHERSCAN_API_KEY，状态监控会优先尝试从 Etherscan 自动补全方法 ABI。写方法会通过 eth_call 本地模拟，不会上链；无返回值时可使用 bool 监控模拟是否成功，也可额外设置 from 地址和 msg.value。

利率 preset 用法：
1. 点击“新建监控”
2. 选择“状态”
3. 选择链
4. 在“合约地址”步骤直接输入：morpho（再选 borrow/supply） / morpho_borrow / morpho_supply(morpho_earn) / aave_supply / aave_borrow / euler_supply / euler_borrow / silo_supply / silo_borrow

DEX Pool preset 用法：
1. Pool 价格：选择“状态”后，在“合约地址”步骤直接输入 uniswap（V3） / uniswap_v4 / uniswap_v2 / pancake / baseswap / alienbase / aerodrome / velodrome / curve / fluid / balancer
2. Pool 交易：选择“交易”后，在“合约地址”步骤直接输入 uniswap_tx（V3） / uniswap_v2_tx / pancake_tx / baseswap_tx / alienbase_tx / aerodrome_tx / velodrome_tx / curve_tx / fluid_tx / balancer_tx

创建或编辑过程中可随时点击“取消”。`
}

// handleChains handles /chains command
func (b *Bot) handleChains() string {
	chains, err := b.storage.GetAllActiveChains()
	if err != nil {
		b.log.Error("Failed to load chains", zap.Error(err))
		return "❌ 获取链列表失败，请稍后重试。"
	}
	if len(chains) == 0 {
		return "当前没有可用的区块链配置。"
	}

	sort.Slice(chains, func(i, j int) bool {
		return chains[i].ChainID < chains[j].ChainID
	})

	var lines []string
	lines = append(lines, "⛓️ 支持的区块链：", "")
	for _, chain := range chains {
		lines = append(lines, fmt.Sprintf("- %d: %s (%s)", chain.ChainID, chain.Name, chain.Symbol))
	}

	return strings.Join(lines, "\n")
}

// handleStats handles /stats command
func (b *Bot) handleStats() string {
	runningStats := b.monitorMgr.GetStats()
	userCount, err := b.storage.CountUsers()
	if err != nil {
		b.log.Error("Failed to count users", zap.Error(err))
	}
	monitorCount, err := b.storage.CountMonitorConfigs()
	if err != nil {
		b.log.Error("Failed to count monitors", zap.Error(err))
	}
	alertCount, err := b.storage.CountAlerts()
	if err != nil {
		b.log.Error("Failed to count alerts", zap.Error(err))
	}
	chains, err := b.storage.GetAllActiveChains()
	if err != nil {
		b.log.Error("Failed to count chains", zap.Error(err))
	}

	return fmt.Sprintf("📊 系统统计：\n\n用户数: %d\n配置监控数: %d\n运行中监控: %d\n支持链数: %d\n累计告警数: %d\n类型分布: %s\n\n系统运行正常 ✅",
		userCount,
		monitorCount,
		runningStats["total_monitors"],
		len(chains),
		alertCount,
		formatTypeStats(runningStats["by_type"]),
	)
}

func (b *Bot) handleRecentAlerts(user *models.User, rawArgs string) string {
	limit, message, ok := parseRecentAlertsLimit(rawArgs)
	if !ok {
		return message
	}

	alerts, err := b.storage.GetRecentAlerts(user.ID, limit)
	if err != nil {
		b.log.Error("Failed to load recent alerts", zap.Error(err), zap.Int64("user_id", user.ID))
		return "❌ 获取最近告警失败，请稍后重试。"
	}
	if len(alerts) == 0 {
		return "暂无告警记录。"
	}

	configs, err := b.storage.GetUserMonitorConfigs(user.ID)
	if err != nil {
		b.log.Error("Failed to load user monitors for recent alerts", zap.Error(err), zap.Int64("user_id", user.ID))
		return "❌ 获取最近告警失败，请稍后重试。"
	}
	monitorByID := make(map[int64]*models.MonitorConfig, len(configs))
	for _, config := range configs {
		monitorByID[config.ID] = config
	}
	chainMap := b.chainMap()

	lines := []string{fmt.Sprintf("🔔 最近告警（最近 %d 条）：", len(alerts)), ""}
	for _, alert := range alerts {
		lines = append(lines, b.formatRecentAlertListItem(alert, monitorByID, chainMap), "")
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (b *Bot) handleMyMonitors(user *models.User) string {
	configs, err := b.storage.GetUserMonitorConfigs(user.ID)
	if err != nil {
		b.log.Error("Failed to load user monitors", zap.Error(err), zap.Int64("user_id", user.ID))
		return "❌ 获取监控列表失败，请稍后重试。"
	}
	if len(configs) == 0 {
		return "你还没有创建任何监控。点击下方“新建监控”开始创建。"
	}

	monitorIDs := make([]int64, 0, len(configs))
	for _, config := range configs {
		monitorIDs = append(monitorIDs, config.ID)
	}
	alertStats, err := b.storage.GetAlertStatsByMonitorIDs(monitorIDs)
	if err != nil {
		b.log.Error("Failed to load monitor alert stats", zap.Error(err), zap.Int64("user_id", user.ID))
		alertStats = map[int64]storage.MonitorAlertStats{}
	}

	chainMap := b.chainMap()
	lines := []string{fmt.Sprintf("📋 你的监控列表（共 %d 个）：", len(configs)), ""}
	for _, config := range configs {
		lines = append(lines, b.formatMonitorSummary(config, chainMap, alertStats[config.ID]), "")
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (b *Bot) handleMonitorDetail(user *models.User, rawArgs string) string {
	args := strings.Fields(strings.TrimSpace(rawArgs))
	if len(args) != 1 {
		return "请选择一个有效监控，或从“我的监控”中进入详情。"
	}

	monitorID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || monitorID <= 0 {
		return "监控 ID 必须是正整数。请从“我的监控”中选择监控。"
	}

	config, err := b.storage.GetMonitorConfig(monitorID)
	if err != nil {
		b.log.Error("Failed to load monitor detail", zap.Error(err), zap.Int64("monitor_id", monitorID), zap.Int64("user_id", user.ID))
		return "❌ 获取监控详情失败，请稍后重试。"
	}
	if config == nil || config.UserID != user.ID {
		return "未找到该监控，或你无权查看。"
	}

	alertStats, err := b.storage.GetAlertStatsByMonitorIDs([]int64{monitorID})
	if err != nil {
		b.log.Error("Failed to load monitor alert stats", zap.Error(err), zap.Int64("monitor_id", monitorID), zap.Int64("user_id", user.ID))
		alertStats = map[int64]storage.MonitorAlertStats{monitorID: {}}
	}

	recentAlerts, err := b.storage.GetRecentAlertsByMonitorID(user.ID, monitorID, 3)
	if err != nil {
		b.log.Error("Failed to load recent alerts by monitor", zap.Error(err), zap.Int64("monitor_id", monitorID), zap.Int64("user_id", user.ID))
		recentAlerts = nil
	}

	return b.formatMonitorDetail(config, b.chainMap(), alertStats[monitorID], recentAlerts)
}

func (b *Bot) handleEditMonitor(chatID int64, user *models.User, rawArgs string) (string, bool) {
	monitorID, message, ok := parseMonitorIDArg(rawArgs, "editmonitor")
	if !ok {
		return message, false
	}

	config, message, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		return message, false
	}

	b.startEditMonitorWizard(chatID, user, config)
	return "", true
}

func (b *Bot) handlePauseMonitor(user *models.User, rawArgs string) string {
	monitorID, message, ok := parseMonitorIDArg(rawArgs, "pausemonitor")
	if !ok {
		return message
	}

	config, message, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		return message
	}
	if !config.IsActive {
		return fmt.Sprintf("监控 #%d 已处于暂停状态。", config.ID)
	}

	hadMonitor := false
	if b.monitorMgr != nil {
		if _, exists := b.monitorMgr.GetMonitor(config.ID); exists {
			hadMonitor = true
			if err := b.monitorMgr.RemoveMonitor(config.ID); err != nil {
				b.log.Error("Failed to remove monitor while pausing", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
				return "❌ 暂停监控失败，请稍后重试。"
			}
		}
	}

	config.IsActive = false
	if err := b.storage.UpdateMonitorConfig(config); err != nil {
		config.IsActive = true
		if hadMonitor && b.monitorMgr != nil {
			_ = b.monitorMgr.AddMonitor(config)
		}
		b.log.Error("Failed to persist paused monitor", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
		return "❌ 暂停监控失败，请稍后重试。"
	}

	return fmt.Sprintf("已暂停监控 #%d：%s", config.ID, config.Name)
}

func (b *Bot) handleResumeMonitor(user *models.User, rawArgs string) string {
	monitorID, message, ok := parseMonitorIDArg(rawArgs, "resumemonitor")
	if !ok {
		return message
	}

	config, message, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		return message
	}

	if config.IsActive {
		if b.monitorMgr != nil {
			if _, exists := b.monitorMgr.GetMonitor(config.ID); !exists {
				if err := b.monitorMgr.AddMonitor(config); err != nil {
					b.log.Error("Failed to attach already-active monitor", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
					return "❌ 恢复监控失败，请稍后重试。"
				}
			}
		}
		return fmt.Sprintf("监控 #%d 已在运行。", config.ID)
	}

	config.IsActive = true
	if err := b.storage.UpdateMonitorConfig(config); err != nil {
		b.log.Error("Failed to persist resumed monitor", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
		return "❌ 恢复监控失败，请稍后重试。"
	}

	if b.monitorMgr != nil {
		if _, exists := b.monitorMgr.GetMonitor(config.ID); !exists {
			if err := b.monitorMgr.AddMonitor(config); err != nil {
				config.IsActive = false
				_ = b.storage.UpdateMonitorConfig(config)
				b.log.Error("Failed to start resumed monitor", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
				return "❌ 恢复监控失败，请稍后重试。"
			}
		}
	}

	return fmt.Sprintf("已恢复监控 #%d：%s", config.ID, config.Name)
}

func (b *Bot) handleDeleteMonitor(user *models.User, rawArgs string) string {
	monitorID, message, ok := parseMonitorIDArg(rawArgs, "deletemonitor")
	if !ok {
		return message
	}

	config, message, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		return message
	}

	hadMonitor := false
	if b.monitorMgr != nil {
		if _, exists := b.monitorMgr.GetMonitor(config.ID); exists {
			hadMonitor = true
			if err := b.monitorMgr.RemoveMonitor(config.ID); err != nil {
				b.log.Error("Failed to remove monitor while deleting", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
				return "❌ 删除监控失败，请稍后重试。"
			}
		}
	}

	if err := b.storage.DeleteMonitorConfig(config.ID); err != nil {
		if hadMonitor && config.IsActive && b.monitorMgr != nil {
			_ = b.monitorMgr.AddMonitor(config)
		}
		b.log.Error("Failed to delete monitor config", zap.Error(err), zap.Int64("monitor_id", config.ID), zap.Int64("user_id", user.ID))
		return "❌ 删除监控失败，请稍后重试。"
	}

	return fmt.Sprintf("已删除监控 #%d：%s", config.ID, config.Name)
}

func parseMonitorIDArg(rawArgs string, command string) (int64, string, bool) {
	args := strings.Fields(strings.TrimSpace(rawArgs))
	if len(args) != 1 {
		return 0, "请选择一个有效监控，或从“我的监控”中选择操作。", false
	}
	monitorID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || monitorID <= 0 {
		return 0, "监控 ID 必须是正整数。请从“我的监控”中选择监控。", false
	}
	return monitorID, "", true
}

func (b *Bot) loadOwnedMonitorConfig(user *models.User, monitorID int64) (*models.MonitorConfig, string, bool) {
	config, err := b.storage.GetMonitorConfig(monitorID)
	if err != nil {
		b.log.Error("Failed to load monitor config", zap.Error(err), zap.Int64("monitor_id", monitorID), zap.Int64("user_id", user.ID))
		return nil, "❌ 获取监控失败，请稍后重试。", false
	}
	if config == nil || config.UserID != user.ID {
		return nil, "未找到该监控，或你无权操作。", false
	}
	return config, "", true
}

func (b *Bot) formatMonitorDetail(config *models.MonitorConfig, chainMap map[int64]*models.Chain, triggerStats storage.MonitorAlertStats, recentAlerts []*models.Alert) string {
	status := b.monitorStatusIcon(config)
	chainName := fmt.Sprintf("Chain %d", config.ChainID)
	if chain, ok := chainMap[config.ChainID]; ok {
		chainName = chain.Name
	}

	lines := []string{
		"🔎 监控详情",
		"",
		fmt.Sprintf("ID: %d", config.ID),
		fmt.Sprintf("状态: %s", status),
		fmt.Sprintf("名称: %s", config.Name),
		fmt.Sprintf("类型: %s", monitorTypeLabel(config.MonitorType)),
		fmt.Sprintf("链: %s", chainName),
		fmt.Sprintf("目标: %s", config.TargetAddress),
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("查询方案: %s", config.QueryPlanSummaryLabel()))
		} else {
			lines = append(lines, fmt.Sprintf("方法: %s", config.MethodSignature))
			if strings.TrimSpace(config.MethodFrom) != "" {
				lines = append(lines, fmt.Sprintf("调用地址: %s", config.MethodFrom))
			}
			if strings.TrimSpace(config.MethodValue) != "" {
				lines = append(lines, fmt.Sprintf("调用金额: %s Wei", config.MethodValue))
			}
		}
		if presetKind, ok := detectRatePresetKind(config); ok {
			if presetArg, ok := extractRatePresetArg(config); ok {
				lines = append(lines, fmt.Sprintf("当前%s: %s", ratePresetParameterLabel(presetKind), presetArg))
			}
		} else if presetKind, ok := detectDEXPresetKind(config); ok {
			if presetArg, ok := extractDEXPresetArg(config); ok {
				lines = append(lines, fmt.Sprintf("当前%s: %s", dexPresetParameterLabel(presetKind), presetArg))
			}
		}
		if strings.TrimSpace(config.ReturnType) != "" {
			lines = append(lines, fmt.Sprintf("返回类型: %s", config.ReturnType))
		}
	case string(models.MonitorTypeBalance):
		if config.TokenAddress == "" {
			lines = append(lines, "资产: 原生币")
		} else {
			lines = append(lines, fmt.Sprintf("代币: %s", config.TokenAddress))
		}
	case string(models.MonitorTypeEvent):
		lines = append(lines, fmt.Sprintf("事件: %s", config.EventSignature))
	case string(models.MonitorTypeTransaction):
		lines = append(lines,
			fmt.Sprintf("方向: %s", config.TxDirection),
			fmt.Sprintf("最小金额: %s Wei", zeroIfEmpty(config.MinValue)),
		)
	}

	if currentValue := b.monitorCurrentValueSummary(config); currentValue != "" {
		lines = append(lines, fmt.Sprintf("当前值: %s", currentValue))
	}
	if config.LastCheckedBlock > 0 && (config.MonitorType == string(models.MonitorTypeEvent) || config.MonitorType == string(models.MonitorTypeTransaction)) {
		lines = append(lines, fmt.Sprintf("最近检查块: %d", config.LastCheckedBlock))
	}
	lines = append(lines,
		fmt.Sprintf("上次查询: %s", formatMonitorSummaryTime(config.LastQueryAt)),
		fmt.Sprintf("上次触发: %s", formatMonitorSummaryTime(triggerStats.LastTriggeredAt)),
		fmt.Sprintf("已查询: %d 次", config.QueryCount),
		fmt.Sprintf("已触发: %d 次", triggerStats.Count),
		fmt.Sprintf("最近错误: %s", formatMonitorDetailError(config.LastError)),
	)
	if config.ThresholdCondition != "" {
		lines = append(lines, fmt.Sprintf("条件: %s", monitorConditionSummary(config)))
	}
	lines = append(lines,
		fmt.Sprintf("间隔: %d 秒", config.CheckInterval),
		fmt.Sprintf("可编辑项: %s", strings.Join(editableFieldLabels(config), " / ")),
		fmt.Sprintf("创建时间: %s", formatMonitorSummaryTime(&config.CreatedAt)),
		fmt.Sprintf("更新时间: %s", formatMonitorSummaryTime(&config.UpdatedAt)),
		"",
		"最近告警：",
	)

	if len(recentAlerts) == 0 {
		lines = append(lines, "暂无")
	} else {
		for _, recentAlert := range recentAlerts {
			lines = append(lines, formatRecentAlertSummary(recentAlert))
		}
	}

	return strings.Join(lines, "\n")
}

// SendAlert sends an alert to a user (implements alert.AlertSender)
func (b *Bot) SendAlert(userID int64, message string) error {
	msg := tgbotapi.NewMessage(userID, message)

	_, err := b.api.Send(msg)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	return nil
}

// sendMessage sends a message to a chat
func (b *Bot) sendMessage(chatID int64, text string) {
	b.sendMessageWithMarkup(chatID, text, nil)
}

func (b *Bot) sendMessageWithInlineKeyboard(chatID int64, text string, markup tgbotapi.InlineKeyboardMarkup) {
	b.sendMessageWithMarkup(chatID, text, markup)
}

func (b *Bot) sendMessageWithMarkup(chatID int64, text string, markup interface{}) {
	if b.api == nil {
		return
	}

	msg := tgbotapi.NewMessage(chatID, text)
	if finalMarkup := b.normalizeReplyMarkup(chatID, markup); finalMarkup != nil {
		msg.ReplyMarkup = finalMarkup
	}

	if _, err := b.api.Send(msg); err != nil {
		b.log.Error("Failed to send message",
			zap.Int64("chat_id", chatID),
			zap.Error(err),
		)
	}
}

func (b *Bot) normalizeReplyMarkup(chatID int64, markup interface{}) interface{} {
	if !b.chatHasActiveSession(chatID) {
		return markup
	}

	cancelMarkup := wizardCancelKeyboard()
	switch typed := markup.(type) {
	case nil:
		return cancelMarkup
	case tgbotapi.InlineKeyboardMarkup:
		return mergeInlineKeyboards(typed, cancelMarkup)
	case *tgbotapi.InlineKeyboardMarkup:
		if typed == nil {
			return cancelMarkup
		}
		return mergeInlineKeyboards(*typed, cancelMarkup)
	default:
		return markup
	}
}

func mergeInlineKeyboards(base tgbotapi.InlineKeyboardMarkup, extra tgbotapi.InlineKeyboardMarkup) tgbotapi.InlineKeyboardMarkup {
	if inlineKeyboardHasCallback(base, commandCallbackData("menu", "cancel")) {
		return base
	}

	rows := make([][]tgbotapi.InlineKeyboardButton, 0, len(base.InlineKeyboard)+len(extra.InlineKeyboard))
	rows = append(rows, base.InlineKeyboard...)
	rows = append(rows, extra.InlineKeyboard...)
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func inlineKeyboardHasCallback(markup tgbotapi.InlineKeyboardMarkup, callbackData string) bool {
	for _, row := range markup.InlineKeyboard {
		for _, button := range row {
			if button.CallbackData != nil && *button.CallbackData == callbackData {
				return true
			}
		}
	}
	return false
}

func (b *Bot) answerCallbackQuery(callbackID string, text string) {
	if b.api == nil || strings.TrimSpace(callbackID) == "" {
		return
	}

	callback := tgbotapi.NewCallback(callbackID, text)
	if _, err := b.api.Request(callback); err != nil {
		b.log.Error("Failed to answer callback query",
			zap.String("callback_id", callbackID),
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

func (b *Bot) getSession(telegramID int64) (*monitorWizardSession, bool) {
	b.sessionMu.RLock()
	defer b.sessionMu.RUnlock()
	session, exists := b.sessions[telegramID]
	return session, exists
}

func (b *Bot) setSession(telegramID int64, session *monitorWizardSession) {
	b.sessionMu.Lock()
	defer b.sessionMu.Unlock()
	b.sessions[telegramID] = session
}

func (b *Bot) clearSession(telegramID int64) {
	b.sessionMu.Lock()
	defer b.sessionMu.Unlock()
	delete(b.sessions, telegramID)
}

func (b *Bot) chatHasActiveSession(chatID int64) bool {
	b.sessionMu.RLock()
	defer b.sessionMu.RUnlock()

	for _, session := range b.sessions {
		if session != nil && session.ChatID == chatID {
			return true
		}
	}
	return false
}

func (b *Bot) chainMap() map[int64]*models.Chain {
	chains, err := b.storage.GetAllActiveChains()
	if err != nil {
		return map[int64]*models.Chain{}
	}

	result := make(map[int64]*models.Chain, len(chains))
	for _, chain := range chains {
		result[chain.ChainID] = chain
	}
	return result
}

func (b *Bot) formatMonitorSummary(config *models.MonitorConfig, chainMap map[int64]*models.Chain, triggerStats storage.MonitorAlertStats) string {
	status := b.monitorStatusIcon(config)

	chainName := fmt.Sprintf("Chain %d", config.ChainID)
	if chain, ok := chainMap[config.ChainID]; ok {
		chainName = chain.Name
	}

	lines := []string{
		fmt.Sprintf("%s #%d [%s] %s", status, config.ID, monitorTypeLabel(config.MonitorType), config.Name),
		fmt.Sprintf("链: %s", chainName),
		fmt.Sprintf("目标: %s", utils.ShortenAddress(config.TargetAddress)),
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("查询方案: %s", config.QueryPlanSummaryLabel()))
		} else {
			lines = append(lines, fmt.Sprintf("方法: %s", config.MethodSignature))
			if strings.TrimSpace(config.MethodFrom) != "" {
				lines = append(lines, fmt.Sprintf("调用地址: %s", utils.ShortenAddress(config.MethodFrom)))
			}
			if strings.TrimSpace(config.MethodValue) != "" {
				lines = append(lines, fmt.Sprintf("调用金额: %s Wei", config.MethodValue))
			}
		}
	case string(models.MonitorTypeBalance):
		if config.TokenAddress == "" {
			lines = append(lines, "资产: 原生币")
		} else {
			lines = append(lines, fmt.Sprintf("代币: %s", utils.ShortenAddress(config.TokenAddress)))
		}
	case string(models.MonitorTypeEvent):
		lines = append(lines, fmt.Sprintf("事件: %s", config.EventSignature))
	case string(models.MonitorTypeTransaction):
		lines = append(lines, fmt.Sprintf("方向: %s", config.TxDirection))
	}

	if currentValue := b.monitorCurrentValueSummary(config); currentValue != "" {
		lines = append(lines, fmt.Sprintf("当前值: %s", currentValue))
	}
	if config.LastCheckedBlock > 0 && (config.MonitorType == string(models.MonitorTypeEvent) || config.MonitorType == string(models.MonitorTypeTransaction)) {
		lines = append(lines, fmt.Sprintf("最近检查块: %d", config.LastCheckedBlock))
	}
	lines = append(lines,
		fmt.Sprintf("上次查询: %s", formatMonitorSummaryTime(config.LastQueryAt)),
		fmt.Sprintf("上次触发: %s", formatMonitorSummaryTime(triggerStats.LastTriggeredAt)),
		fmt.Sprintf("已查询: %d 次", config.QueryCount),
		fmt.Sprintf("已触发: %d 次", triggerStats.Count),
		fmt.Sprintf("最近错误: %s", formatMonitorSummaryError(config.LastError)),
	)

	if config.ThresholdCondition != "" {
		lines = append(lines, fmt.Sprintf("条件: %s", monitorConditionSummary(config)))
	}
	lines = append(lines, fmt.Sprintf("间隔: %d 秒", config.CheckInterval))

	return strings.Join(lines, "\n")
}

func (b *Bot) monitorCurrentValueSummary(config *models.MonitorConfig) string {
	if config.MonitorType != string(models.MonitorTypeState) && config.MonitorType != string(models.MonitorTypeBalance) && config.MonitorType != string(models.MonitorTypeTransaction) && !config.IsStateMonitor() {
		return ""
	}

	if b.monitorMgr != nil && config.MonitorType != string(models.MonitorTypeTransaction) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		currentValue, err := b.monitorMgr.PreviewCurrentValue(ctx, config)
		if err == nil && strings.TrimSpace(currentValue) != "" {
			return currentValue
		}
		if err != nil {
			b.log.Warn("Failed to preview current value for monitor summary",
				zap.Error(err),
				zap.Int64("config_id", config.ID),
			)
		}
	}

	if config.MonitorType == string(models.MonitorTypeBalance) {
		if strings.TrimSpace(config.LastBalance) != "" {
			return config.LastBalance + " (缓存)"
		}
		return "暂无"
	}
	if config.MonitorType == string(models.MonitorTypeTransaction) {
		if strings.TrimSpace(config.LastValue) != "" {
			return config.LastValue + " (缓存)"
		}
		return ""
	}
	if strings.TrimSpace(config.LastValue) != "" {
		return config.LastValue + " (缓存)"
	}
	return "暂无"
}

func formatMonitorSummaryTime(timestamp *time.Time) string {
	if timestamp == nil || timestamp.IsZero() {
		return "从未"
	}
	return timestamp.In(time.Local).Format("2006-01-02 15:04:05")
}

func formatMonitorSummaryError(lastError string) string {
	trimmed := strings.TrimSpace(lastError)
	if trimmed == "" {
		return "无"
	}
	return truncateBotText(trimmed, 80)
}

func (b *Bot) monitorStatusIcon(config *models.MonitorConfig) string {
	status := "⏸️"
	if config.IsActive {
		status = "⚠️"
		if b.monitorMgr != nil {
			if monitorInstance, exists := b.monitorMgr.GetMonitor(config.ID); exists && monitorInstance.IsRunning() {
				status = "✅"
			}
		}
	}
	return status
}

func formatMonitorDetailError(lastError string) string {
	trimmed := strings.TrimSpace(lastError)
	if trimmed == "" {
		return "无"
	}
	return trimmed
}

func parseRecentAlertsLimit(rawArgs string) (int, string, bool) {
	args := strings.Fields(strings.TrimSpace(rawArgs))
	if len(args) == 0 {
		return 5, "", true
	}
	if len(args) != 1 {
		return 0, "告警条数格式不正确，请输入单个正整数。", false
	}
	limit, err := strconv.Atoi(args[0])
	if err != nil || limit <= 0 {
		return 0, "告警条数必须是正整数。", false
	}
	if limit > 20 {
		limit = 20
	}
	return limit, "", true
}

func (b *Bot) formatRecentAlertListItem(alert *models.Alert, monitorByID map[int64]*models.MonitorConfig, chainMap map[int64]*models.Chain) string {
	config := monitorByID[alert.MonitorConfigID]
	monitorName := fmt.Sprintf("监控 #%d", alert.MonitorConfigID)
	monitorType := alert.AlertType
	chainName := "未知链"
	if config != nil {
		monitorName = fmt.Sprintf("%s (#%d)", config.Name, config.ID)
		monitorType = config.MonitorType
		if chain, ok := chainMap[config.ChainID]; ok {
			chainName = chain.Name
		} else {
			chainName = fmt.Sprintf("Chain %d", config.ChainID)
		}
	}

	lines := []string{
		fmt.Sprintf("#%d %s", alert.ID, formatMonitorSummaryTime(&alert.CreatedAt)),
		fmt.Sprintf("监控: %s", monitorName),
		fmt.Sprintf("类型: %s", monitorTypeLabel(monitorType)),
		fmt.Sprintf("链: %s", chainName),
		fmt.Sprintf("标题: %s", alert.Title),
	}
	if alert.BlockNumber > 0 {
		lines = append(lines, fmt.Sprintf("区块: #%d", alert.BlockNumber))
	}
	if strings.TrimSpace(alert.TransactionHash) != "" {
		lines = append(lines, fmt.Sprintf("交易: %s", utils.ShortenAddress(alert.TransactionHash)))
	}
	if summary := truncateBotText(singleLineBotText(alert.Message), 120); summary != "" {
		lines = append(lines, fmt.Sprintf("摘要: %s", summary))
	}

	return strings.Join(lines, "\n")
}

func formatRecentAlertSummary(alert *models.Alert) string {
	parts := []string{formatMonitorSummaryTime(&alert.CreatedAt), alert.Title}
	if alert.BlockNumber > 0 {
		parts = append(parts, fmt.Sprintf("块 #%d", alert.BlockNumber))
	}
	if strings.TrimSpace(alert.TransactionHash) != "" {
		parts = append(parts, utils.ShortenAddress(alert.TransactionHash))
	}

	line := "- " + strings.Join(parts, " | ")
	message := truncateBotText(singleLineBotText(alert.Message), 120)
	if message == "" {
		return line
	}
	return line + "\n  " + message
}

func singleLineBotText(text string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")
	return strings.Join(strings.Fields(replacer.Replace(text)), " ")
}

func truncateBotText(text string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes]) + "..."
}

func formatTypeStats(raw interface{}) string {
	byType, ok := raw.(map[string]int)
	if !ok || len(byType) == 0 {
		return "无"
	}

	types := make([]string, 0, len(byType))
	for monitorType, count := range byType {
		types = append(types, fmt.Sprintf("%s=%d", monitorType, count))
	}
	sort.Strings(types)
	return strings.Join(types, ", ")
}
