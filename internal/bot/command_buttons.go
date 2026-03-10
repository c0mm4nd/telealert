package bot

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/c0mm4nd/telealert/internal/models"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const commandCallbackPrefix = "cmd"

func commandCallbackData(parts ...string) string {
	return strings.Join(append([]string{commandCallbackPrefix}, parts...), ":")
}

func parseCommandCallbackData(data string) ([]string, bool) {
	parts := strings.Split(strings.TrimSpace(data), ":")
	if len(parts) < 2 || parts[0] != commandCallbackPrefix {
		return nil, false
	}
	return parts[1:], true
}

func callbackChatID(callback *tgbotapi.CallbackQuery) int64 {
	if callback != nil && callback.Message != nil && callback.Message.Chat != nil {
		return callback.Message.Chat.ID
	}
	if callback != nil && callback.From != nil {
		return callback.From.ID
	}
	return 0
}

func (b *Bot) handleCommandCallback(callback *tgbotapi.CallbackQuery, user *models.User) bool {
	parts, ok := parseCommandCallbackData(callback.Data)
	if !ok {
		return false
	}

	chatID := callbackChatID(callback)
	switch parts[0] {
	case "menu":
		if len(parts) != 2 {
			b.answerCallbackQuery(callback.ID, "按钮数据无效。")
			return true
		}
		b.executeCommand(chatID, user, parts[1], "")
		b.answerCallbackQuery(callback.ID, "已执行")
		return true
	case "monitor":
		if len(parts) != 3 {
			b.answerCallbackQuery(callback.ID, "按钮数据无效。")
			return true
		}
		action := parts[1]
		monitorID := parts[2]
		switch action {
		case "view":
			b.executeCommand(chatID, user, "monitor", monitorID)
			b.answerCallbackQuery(callback.ID, "已打开详情")
		case "edit":
			b.executeCommand(chatID, user, "editmonitor", monitorID)
			b.answerCallbackQuery(callback.ID, "已进入编辑")
		case "pause":
			b.executeCommand(chatID, user, "pausemonitor", monitorID)
			b.answerCallbackQuery(callback.ID, "已暂停")
		case "resume":
			b.executeCommand(chatID, user, "resumemonitor", monitorID)
			b.answerCallbackQuery(callback.ID, "已恢复")
		case "delete":
			b.sendDeleteMonitorConfirmation(chatID, user, monitorID)
			b.answerCallbackQuery(callback.ID, "请确认删除")
		case "delete_confirm":
			b.executeCommand(chatID, user, "deletemonitor", monitorID)
			b.answerCallbackQuery(callback.ID, "已删除")
		default:
			b.answerCallbackQuery(callback.ID, "暂不支持该操作。")
		}
		return true
	default:
		return false
	}
}

func (b *Bot) executeCommand(chatID int64, user *models.User, command string, args string) {
	switch command {
	case "start":
		b.sendMessageWithInlineKeyboard(chatID, b.handleStart(user), mainMenuKeyboard())
	case "help":
		b.sendMessageWithInlineKeyboard(chatID, b.handleHelp(), mainMenuKeyboard())
	case "chains":
		b.sendMessageWithInlineKeyboard(chatID, b.handleChains(), mainMenuKeyboard())
	case "stats":
		if b.monitorMgr == nil {
			b.sendMessageWithInlineKeyboard(chatID, "统计功能暂不可用。", mainMenuKeyboard())
			return
		}
		b.sendMessageWithInlineKeyboard(chatID, b.handleStats(), mainMenuKeyboard())
	case "recentalerts":
		text := b.handleRecentAlerts(user, args)
		b.sendRecentAlertsMessage(chatID, user, args, text)
	case "mymonitors":
		text := b.handleMyMonitors(user)
		b.sendMyMonitorsMessage(chatID, user, text)
	case "monitor":
		text := b.handleMonitorDetail(user, args)
		b.sendMonitorDetailMessage(chatID, user, args, text)
	case "editmonitor":
		response, started := b.handleEditMonitor(chatID, user, args)
		if started {
			return
		}
		b.sendMessageWithInlineKeyboard(chatID, response, mainMenuKeyboard())
	case "pausemonitor":
		text := b.handlePauseMonitor(user, args)
		b.sendMonitorMutationMessage(chatID, user, args, text, "pausemonitor")
	case "resumemonitor":
		text := b.handleResumeMonitor(user, args)
		b.sendMonitorMutationMessage(chatID, user, args, text, "resumemonitor")
	case "deletemonitor":
		text := b.handleDeleteMonitor(user, args)
		b.sendMonitorMutationMessage(chatID, user, args, text, "deletemonitor")
	case "newmonitor":
		b.startMonitorWizard(chatID, user)
	case "cancel":
		if b.cancelMonitorWizard(user.TelegramID) {
			b.sendMessageWithInlineKeyboard(chatID, "已取消当前监控创建 / 编辑流程。", mainMenuKeyboard())
		} else {
			b.sendMessageWithInlineKeyboard(chatID, "当前没有进行中的创建 / 编辑流程。", mainMenuKeyboard())
		}
	default:
		b.sendMessageWithInlineKeyboard(chatID, "未识别的操作，请使用下方按钮。", mainMenuKeyboard())
	}
}

func (b *Bot) sendMyMonitorsMessage(chatID int64, user *models.User, text string) {
	markup := b.userMonitorsKeyboard(user)
	b.sendMessageWithInlineKeyboard(chatID, text, markup)
}

func (b *Bot) sendRecentAlertsMessage(chatID int64, user *models.User, rawArgs string, text string) {
	markup := b.recentAlertsKeyboard(user, rawArgs)
	b.sendMessageWithInlineKeyboard(chatID, text, markup)
}

func (b *Bot) sendMonitorDetailMessage(chatID int64, user *models.User, rawArgs string, text string) {
	monitorID, _, ok := parseMonitorIDArg(rawArgs, "monitor")
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, text, mainMenuKeyboard())
		return
	}

	config, _, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, text, mainMenuKeyboard())
		return
	}

	b.sendMessageWithInlineKeyboard(chatID, text, monitorDetailKeyboard(config))
}

func (b *Bot) sendMonitorMutationMessage(chatID int64, user *models.User, rawArgs string, text string, command string) {
	monitorID, _, ok := parseMonitorIDArg(rawArgs, command)
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, text, mainMenuKeyboard())
		return
	}

	if command == "deletemonitor" {
		b.sendMessageWithInlineKeyboard(chatID, text, postDeleteKeyboard())
		return
	}

	config, _, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, text, mainMenuKeyboard())
		return
	}

	b.sendMessageWithInlineKeyboard(chatID, text, monitorDetailKeyboard(config))
}

func (b *Bot) sendDeleteMonitorConfirmation(chatID int64, user *models.User, rawArgs string) {
	monitorID, message, ok := parseMonitorIDArg(rawArgs, "deletemonitor")
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, message, mainMenuKeyboard())
		return
	}

	config, message, ok := b.loadOwnedMonitorConfig(user, monitorID)
	if !ok {
		b.sendMessageWithInlineKeyboard(chatID, message, mainMenuKeyboard())
		return
	}

	text := fmt.Sprintf("⚠️ 确认删除监控 #%d：%s？\n删除后将同时清理关联告警历史与去重记录。", config.ID, config.Name)
	b.sendMessageWithInlineKeyboard(chatID, text, deleteConfirmationKeyboard(config.ID))
}

func mainMenuKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
			tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("最近告警", commandCallbackData("menu", "recentalerts")),
			tgbotapi.NewInlineKeyboardButtonData("支持链", commandCallbackData("menu", "chains")),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("系统统计", commandCallbackData("menu", "stats")),
			tgbotapi.NewInlineKeyboardButtonData("帮助", commandCallbackData("menu", "help")),
		),
	)
}

func wizardCancelKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("取消", commandCallbackData("menu", "cancel")),
		),
	)
}

func (b *Bot) userMonitorsKeyboard(user *models.User) tgbotapi.InlineKeyboardMarkup {
	configs, err := b.storage.GetUserMonitorConfigs(user.ID)
	if err != nil || len(configs) == 0 {
		return tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
				tgbotapi.NewInlineKeyboardButtonData("帮助", commandCallbackData("menu", "help")),
			),
		)
	}

	rows := [][]tgbotapi.InlineKeyboardButton{
		{
			tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
			tgbotapi.NewInlineKeyboardButtonData("最近告警", commandCallbackData("menu", "recentalerts")),
		},
	}
	for _, config := range configs {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(monitorListButtonLabel("详情", config), commandCallbackData("monitor", "view", strconv.FormatInt(config.ID, 10))),
			tgbotapi.NewInlineKeyboardButtonData(monitorListButtonLabel("编辑", config), commandCallbackData("monitor", "edit", strconv.FormatInt(config.ID, 10))),
		))
	}

	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func (b *Bot) recentAlertsKeyboard(user *models.User, rawArgs string) tgbotapi.InlineKeyboardMarkup {
	limit, _, ok := parseRecentAlertsLimit(rawArgs)
	if !ok {
		return mainMenuKeyboard()
	}

	alerts, err := b.storage.GetRecentAlerts(user.ID, limit)
	if err != nil || len(alerts) == 0 {
		return tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
				tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
			),
		)
	}

	configs, err := b.storage.GetUserMonitorConfigs(user.ID)
	if err != nil {
		return mainMenuKeyboard()
	}
	configByID := make(map[int64]*models.MonitorConfig, len(configs))
	for _, config := range configs {
		configByID[config.ID] = config
	}

	rows := [][]tgbotapi.InlineKeyboardButton{
		{
			tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
			tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
		},
	}

	seen := make(map[int64]bool)
	orderedIDs := make([]int64, 0, len(alerts))
	for _, alert := range alerts {
		if seen[alert.MonitorConfigID] {
			continue
		}
		seen[alert.MonitorConfigID] = true
		orderedIDs = append(orderedIDs, alert.MonitorConfigID)
	}
	sort.SliceStable(orderedIDs, func(i, j int) bool { return orderedIDs[i] < orderedIDs[j] })

	for _, monitorID := range orderedIDs {
		label := fmt.Sprintf("查看 #%d", monitorID)
		if config, ok := configByID[monitorID]; ok {
			label = monitorListButtonLabel("查看", config)
		}
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(label, commandCallbackData("monitor", "view", strconv.FormatInt(monitorID, 10))),
		))
	}

	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func monitorDetailKeyboard(config *models.MonitorConfig) tgbotapi.InlineKeyboardMarkup {
	toggleLabel := "暂停"
	toggleAction := "pause"
	if !config.IsActive {
		toggleLabel = "恢复"
		toggleAction = "resume"
	}

	monitorID := strconv.FormatInt(config.ID, 10)
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("刷新详情", commandCallbackData("monitor", "view", monitorID)),
			tgbotapi.NewInlineKeyboardButtonData("编辑", commandCallbackData("monitor", "edit", monitorID)),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(toggleLabel, commandCallbackData("monitor", toggleAction, monitorID)),
			tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("最近告警", commandCallbackData("menu", "recentalerts")),
			tgbotapi.NewInlineKeyboardButtonData("删除", commandCallbackData("monitor", "delete", monitorID)),
		),
	)
}

func deleteConfirmationKeyboard(monitorID int64) tgbotapi.InlineKeyboardMarkup {
	rawID := strconv.FormatInt(monitorID, 10)
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("确认删除", commandCallbackData("monitor", "delete_confirm", rawID)),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("返回详情", commandCallbackData("monitor", "view", rawID)),
			tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
		),
	)
}

func postDeleteKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("我的监控", commandCallbackData("menu", "mymonitors")),
			tgbotapi.NewInlineKeyboardButtonData("新建监控", commandCallbackData("menu", "newmonitor")),
		),
	)
}

func monitorListButtonLabel(prefix string, config *models.MonitorConfig) string {
	if config == nil {
		return prefix
	}
	name := strings.TrimSpace(config.Name)
	if name == "" {
		name = fmt.Sprintf("#%d", config.ID)
	}
	name = truncateBotText(name, 18)
	return fmt.Sprintf("%s #%d", prefix, config.ID) + " " + name
}
