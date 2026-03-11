package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	commonabi "github.com/c0mm4nd/telealert/pkg/abi"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/c0mm4nd/telealert/pkg/utils"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

type monitorWizardStep string

const (
	stepMonitorType       monitorWizardStep = "monitor_type"
	stepChain             monitorWizardStep = "chain"
	stepName              monitorWizardStep = "name"
	stepEditField         monitorWizardStep = "edit_field"
	stepEditName          monitorWizardStep = "edit_name"
	stepTargetAddress     monitorWizardStep = "target_address"
	stepStateMethod       monitorWizardStep = "state_method"
	stepMorphoMode        monitorWizardStep = "morpho_mode"
	stepMorphoMarketID    monitorWizardStep = "morpho_market_id"
	stepProtocolPresetArg monitorWizardStep = "protocol_preset_arg"
	stepStateQueryPlan    monitorWizardStep = "state_query_plan"
	stepStateParams       monitorWizardStep = "state_params"
	stepStateMethodFrom   monitorWizardStep = "state_method_from"
	stepStateMethodValue  monitorWizardStep = "state_method_value"
	stepStateReturnType   monitorWizardStep = "state_return_type"
	stepCondition         monitorWizardStep = "condition"
	stepThreshold         monitorWizardStep = "threshold"
	stepInterval          monitorWizardStep = "interval"
	stepBalanceToken      monitorWizardStep = "balance_token"
	stepEventSignature    monitorWizardStep = "event_signature"
	stepEventTopics       monitorWizardStep = "event_topics"
	stepTxDirection       monitorWizardStep = "tx_direction"
	stepTxMinValue        monitorWizardStep = "tx_min_value"
)

type monitorWizardMode string

type monitorEditField string

const (
	wizardModeCreate monitorWizardMode = "create"
	wizardModeEdit   monitorWizardMode = "edit"
)

const (
	editFieldName           monitorEditField = "name"
	editFieldChain          monitorEditField = "chain"
	editFieldTargetAddress  monitorEditField = "target_address"
	editFieldPresetArg      monitorEditField = "preset_arg"
	editFieldCondition      monitorEditField = "condition"
	editFieldThreshold      monitorEditField = "threshold"
	editFieldInterval       monitorEditField = "interval"
	editFieldMethod         monitorEditField = "method"
	editFieldMethodParams   monitorEditField = "method_params"
	editFieldMethodFrom     monitorEditField = "method_from"
	editFieldMethodValue    monitorEditField = "method_value"
	editFieldReturnType     monitorEditField = "return_type"
	editFieldQueryPlan      monitorEditField = "query_plan"
	editFieldBalanceToken   monitorEditField = "balance_token"
	editFieldEventSignature monitorEditField = "event_signature"
	editFieldEventTopics    monitorEditField = "event_topics"
	editFieldTxDirection    monitorEditField = "tx_direction"
	editFieldTxMinValue     monitorEditField = "tx_min_value"
)

type monitorWizardSession struct {
	TelegramID    int64
	ChatID        int64
	Mode          monitorWizardMode
	Step          monitorWizardStep
	PresetKind    ratePresetKind
	DEXPresetKind dexPresetKind
	EditField     monitorEditField
	Draft         *models.MonitorConfig
	Original      *models.MonitorConfig
}

const (
	wizardCallbackPrefix             = "wiz"
	wizardCallbackActionMonitorType  = "type"
	wizardCallbackActionChain        = "chain"
	wizardCallbackActionEditField    = "field"
	wizardCallbackActionMorphoMode   = "morpho"
	wizardCallbackActionCondition    = "condition"
	wizardCallbackActionTxDirection  = "txdir"
	wizardCallbackActionBalanceToken = "balance"
)

type editFieldOption struct {
	Field monitorEditField
	Label string
}

func wizardCallbackData(action string, value string) string {
	return fmt.Sprintf("%s:%s:%s", wizardCallbackPrefix, action, value)
}

func parseWizardCallbackData(data string) (string, string, bool) {
	parts := strings.SplitN(strings.TrimSpace(data), ":", 3)
	if len(parts) != 3 || parts[0] != wizardCallbackPrefix || parts[1] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func (b *Bot) handleWizardCallback(callback *tgbotapi.CallbackQuery) bool {
	action, value, ok := parseWizardCallbackData(callback.Data)
	if !ok {
		return false
	}

	session, exists := b.getSession(callback.From.ID)
	if !exists {
		b.answerCallbackQuery(callback.ID, "当前没有进行中的操作。")
		return true
	}

	if callback.Message != nil {
		if session.ChatID != 0 && session.ChatID != callback.Message.Chat.ID {
			b.answerCallbackQuery(callback.ID, "这个按钮不属于当前会话。")
			return true
		}
		session.ChatID = callback.Message.Chat.ID
	}

	input, label, ok := b.wizardCallbackInput(session, action, value)
	if !ok {
		b.answerCallbackQuery(callback.ID, "这个按钮已过期，请按最新提示操作。")
		return true
	}

	if err := b.advanceWizard(session, input); err != nil {
		b.log.Warn("Failed to advance monitor wizard from callback",
			zap.Error(err),
			zap.Int64("user_id", callback.From.ID),
			zap.String("action", action),
			zap.String("value", value),
		)
		if session.ChatID != 0 {
			b.sendMessage(session.ChatID, fmt.Sprintf("❌ %s", err.Error()))
		}
		b.answerCallbackQuery(callback.ID, "操作失败")
		return true
	}

	b.answerCallbackQuery(callback.ID, label)
	return true
}

func (b *Bot) wizardCallbackInput(session *monitorWizardSession, action string, value string) (string, string, bool) {
	switch session.Step {
	case stepMonitorType:
		if action != wizardCallbackActionMonitorType {
			return "", "", false
		}
		monitorType, ok := parseMonitorType(value)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", monitorTypeLabel(string(monitorType))), true
	case stepChain:
		if action != wizardCallbackActionChain {
			return "", "", false
		}
		chain, ok := b.findChain(value)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", chain.Name), true
	case stepEditField:
		if action != wizardCallbackActionEditField {
			return "", "", false
		}
		field, ok := parseEditField(value, session.Draft)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", editFieldDisplayLabel(field)), true
	case stepMorphoMode:
		if action != wizardCallbackActionMorphoMode {
			return "", "", false
		}
		presetKind, ok := parseMorphoPresetMode(value)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", morphoModeLabel(presetKind)), true
	case stepBalanceToken:
		if action != wizardCallbackActionBalanceToken || !isNativeBalance(value) {
			return "", "", false
		}
		return value, "已选择：原生币", true
	case stepCondition:
		if action != wizardCallbackActionCondition {
			return "", "", false
		}
		condition, ok := parseCondition(value)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", conditionButtonLabel(condition)), true
	case stepTxDirection:
		if action != wizardCallbackActionTxDirection {
			return "", "", false
		}
		direction, ok := parseTxDirection(value)
		if !ok {
			return "", "", false
		}
		return value, fmt.Sprintf("已选择：%s", txDirectionButtonLabel(direction)), true
	default:
		return "", "", false
	}
}

func (b *Bot) sendMonitorTypePrompt(chatID int64) {
	b.sendMessageWithInlineKeyboard(chatID, monitorTypePrompt(), monitorTypeKeyboard())
}

func (b *Bot) sendChainPrompt(chatID int64, text string) {
	keyboard, ok := b.chainSelectionKeyboard()
	if !ok {
		b.sendMessage(chatID, text)
		return
	}
	b.sendMessageWithInlineKeyboard(chatID, text, keyboard)
}

func (b *Bot) sendEditFieldPrompt(chatID int64, config *models.MonitorConfig) {
	b.sendMessageWithInlineKeyboard(chatID, editFieldPrompt(config), editFieldKeyboard(config))
}

func (b *Bot) sendMorphoModePrompt(chatID int64) {
	b.sendMessageWithInlineKeyboard(chatID, morphoModePrompt(), morphoModeKeyboard())
}

func (b *Bot) sendBalanceTokenPrompt(chatID int64, text string) {
	b.sendMessageWithInlineKeyboard(chatID, text, balanceTokenKeyboard())
}

func (b *Bot) sendConditionPrompt(chatID int64, text string, config *models.MonitorConfig) {
	b.sendMessageWithInlineKeyboard(chatID, text, conditionKeyboard(config))
}

func (b *Bot) sendTxDirectionPrompt(chatID int64, text string) {
	b.sendMessageWithInlineKeyboard(chatID, text, txDirectionKeyboard())
}

func monitorTypePrompt() string {
	return `🛠️ 开始创建监控

请选择监控类型：
- 状态（支持利率 / DEX Pool 价格 preset）
- 余额
- 事件
- 交易（支持 DEX Pool 交易 preset）

可直接点击下面按钮，或回复类型名称。
如果要创建利率 preset，请先选择“状态”，后续在“合约地址”步骤输入 morpho（再选 borrow/supply） / morpho_borrow / morpho_supply(morpho_earn) / aave_supply / aave_borrow / euler_supply / euler_borrow / silo_supply / silo_borrow。
如果要创建 DEX Pool preset，可在“合约地址”步骤输入 uniswap（V3） / uniswap_v4 / uniswap_v2 / pancake / baseswap / alienbase / aerodrome / velodrome / curve / fluid / balancer，或在“交易”监控里输入 uniswap_tx（V3） / uniswap_v2_tx / pancake_tx / baseswap_tx / alienbase_tx / aerodrome_tx / velodrome_tx / curve_tx / fluid_tx / balancer_tx。
可随时点击“取消”按钮结束当前操作。`
}

func monitorTypeKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("状态", wizardCallbackData(wizardCallbackActionMonitorType, "state")),
			tgbotapi.NewInlineKeyboardButtonData("余额", wizardCallbackData(wizardCallbackActionMonitorType, "balance")),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("事件", wizardCallbackData(wizardCallbackActionMonitorType, "event")),
			tgbotapi.NewInlineKeyboardButtonData("交易", wizardCallbackData(wizardCallbackActionMonitorType, "transaction")),
		),
	)
}

func (b *Bot) chainSelectionKeyboard() (tgbotapi.InlineKeyboardMarkup, bool) {
	chains, err := b.storage.GetAllActiveChains()
	if err != nil || len(chains) == 0 {
		return tgbotapi.InlineKeyboardMarkup{}, false
	}

	sort.Slice(chains, func(i, j int) bool {
		return chains[i].ChainID < chains[j].ChainID
	})

	buttons := make([]tgbotapi.InlineKeyboardButton, 0, len(chains))
	for _, chain := range chains {
		buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonData(
			fmt.Sprintf("%s (%d)", chain.Name, chain.ChainID),
			wizardCallbackData(wizardCallbackActionChain, strconv.FormatInt(chain.ChainID, 10)),
		))
	}

	return inlineKeyboardFromButtons(buttons, 2), true
}

func editFieldKeyboard(config *models.MonitorConfig) tgbotapi.InlineKeyboardMarkup {
	options := editableFieldOptions(config)
	buttons := make([]tgbotapi.InlineKeyboardButton, 0, len(options))
	for _, option := range options {
		buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonData(
			option.Label,
			wizardCallbackData(wizardCallbackActionEditField, string(option.Field)),
		))
	}
	return inlineKeyboardFromButtons(buttons, 2)
}

func morphoModeKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Borrow", wizardCallbackData(wizardCallbackActionMorphoMode, "borrow")),
			tgbotapi.NewInlineKeyboardButtonData("Supply / Earn", wizardCallbackData(wizardCallbackActionMorphoMode, "supply")),
		),
	)
}

func balanceTokenKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("原生币", wizardCallbackData(wizardCallbackActionBalanceToken, "native")),
		),
	)
}

func conditionKeyboard(config *models.MonitorConfig) tgbotapi.InlineKeyboardMarkup {
	conditions := supportedConditions(conditionReturnType(config))
	buttons := make([]tgbotapi.InlineKeyboardButton, 0, len(conditions))
	for _, condition := range conditions {
		parsedCondition, ok := parseCondition(condition)
		if !ok {
			continue
		}
		buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonData(
			conditionButtonLabel(parsedCondition),
			wizardCallbackData(wizardCallbackActionCondition, condition),
		))
	}
	return inlineKeyboardFromButtons(buttons, 3)
}

func txDirectionKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("转入", wizardCallbackData(wizardCallbackActionTxDirection, "in")),
			tgbotapi.NewInlineKeyboardButtonData("转出", wizardCallbackData(wizardCallbackActionTxDirection, "out")),
			tgbotapi.NewInlineKeyboardButtonData("双向", wizardCallbackData(wizardCallbackActionTxDirection, "both")),
		),
	)
}

func inlineKeyboardFromButtons(buttons []tgbotapi.InlineKeyboardButton, perRow int) tgbotapi.InlineKeyboardMarkup {
	if perRow <= 0 {
		perRow = 2
	}

	rows := make([][]tgbotapi.InlineKeyboardButton, 0, (len(buttons)+perRow-1)/perRow)
	for i := 0; i < len(buttons); i += perRow {
		end := i + perRow
		if end > len(buttons) {
			end = len(buttons)
		}
		row := append([]tgbotapi.InlineKeyboardButton(nil), buttons[i:end]...)
		rows = append(rows, row)
	}

	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func (b *Bot) startMonitorWizard(chatID int64, user *models.User) {
	b.setSession(user.TelegramID, &monitorWizardSession{
		TelegramID: user.TelegramID,
		ChatID:     chatID,
		Mode:       wizardModeCreate,
		Step:       stepMonitorType,
		Draft: &models.MonitorConfig{
			UserID:      user.ID,
			IsActive:    true,
			TxDirection: models.TxDirectionBoth,
		},
	})

	b.sendMonitorTypePrompt(chatID)
}

func (b *Bot) startEditMonitorWizard(chatID int64, user *models.User, config *models.MonitorConfig) {
	draft := cloneMonitorConfig(config)
	original := cloneMonitorConfig(config)
	b.setSession(user.TelegramID, &monitorWizardSession{
		TelegramID: user.TelegramID,
		ChatID:     chatID,
		Mode:       wizardModeEdit,
		Step:       stepEditField,
		Draft:      draft,
		Original:   original,
	})

	b.sendEditFieldPrompt(chatID, draft)
}

func (b *Bot) cancelMonitorWizard(telegramID int64) bool {
	if _, exists := b.getSession(telegramID); !exists {
		return false
	}
	b.clearSession(telegramID)
	return true
}

func (b *Bot) handleWizardMessage(message *tgbotapi.Message, user *models.User) bool {
	session, exists := b.getSession(user.TelegramID)
	if !exists {
		return false
	}

	text := strings.TrimSpace(message.Text)
	if text == "" {
		b.sendMessage(message.Chat.ID, "请输入有效内容，或点击“取消”按钮结束当前操作。")
		return true
	}

	if err := b.advanceWizard(session, text); err != nil {
		b.log.Warn("Failed to advance monitor wizard",
			zap.Error(err),
			zap.Int64("user_id", user.TelegramID),
		)
		b.sendMessage(message.Chat.ID, fmt.Sprintf("❌ %s", err.Error()))
	}

	return true
}

func (b *Bot) advanceWizard(session *monitorWizardSession, input string) error {
	switch session.Step {
	case stepMonitorType:
		monitorType, ok := parseMonitorType(input)
		if !ok {
			b.sendMonitorTypePrompt(session.ChatID)
			return nil
		}
		session.Draft.MonitorType = string(monitorType)
		session.Step = stepChain
		b.sendChainPrompt(session.ChatID, b.formatChainPrompt())
		return nil

	case stepChain:
		chain, ok := b.findChain(input)
		if !ok {
			if session.Mode == wizardModeEdit && session.EditField == editFieldChain {
				b.sendChainPrompt(session.ChatID, b.editChainPrompt(session.Draft.ChainID))
			} else {
				b.sendChainPrompt(session.ChatID, "未找到对应链，请点击按钮或回复链名称、符号、chain ID。")
			}
			return nil
		}

		if session.Mode == wizardModeEdit && session.EditField == editFieldChain {
			previous := cloneMonitorConfig(session.Draft)
			session.Draft.ChainID = chain.ChainID
			if presetKind, ok := detectRatePresetKind(session.Draft); ok {
				presetArg, ok := extractRatePresetArg(previous)
				if !ok {
					session.Draft = previous
					b.sendMessage(session.ChatID, "读取当前 preset 参数失败，请先检查监控配置。")
					return nil
				}
				if err := rebuildRatePresetConfig(session.Draft, presetKind, presetArg); err != nil {
					session.Draft = previous
					b.sendMessage(session.ChatID, fmt.Sprintf("切换链后重建 preset 失败：%v", err))
					return nil
				}
			} else if dexPresetKind, ok := detectDEXPresetKind(session.Draft); ok {
				presetArg, ok := extractDEXPresetArg(previous)
				if !ok {
					session.Draft = previous
					b.sendMessage(session.ChatID, "读取当前 DEX preset 参数失败，请先检查监控配置。")
					return nil
				}
				if err := rebuildDEXPresetConfig(session.Draft, dexPresetKind, presetArg); err != nil {
					session.Draft = previous
					b.sendMessage(session.ChatID, fmt.Sprintf("切换链后重建 DEX preset 失败：%v", err))
					return nil
				}
			} else if session.Draft.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(session.Draft.QueryPlan) == "" {
				session.Draft.MethodABI = ""
			}
			return b.finishWizard(session)
		}

		session.Draft.ChainID = chain.ChainID
		session.Step = stepName
		b.sendMessage(session.ChatID, "请输入监控名称，或回复 skip 使用自动命名。")
		return nil

	case stepName:
		if !isSkip(input) {
			session.Draft.Name = strings.TrimSpace(input)
		}
		session.Step = stepTargetAddress
		b.sendMessage(session.ChatID, b.targetAddressPrompt(session.Draft.MonitorType))
		return nil

	case stepEditField:
		field, ok := parseEditField(input, session.Draft)
		if !ok {
			b.sendEditFieldPrompt(session.ChatID, session.Draft)
			return nil
		}
		session.EditField = field
		switch field {
		case editFieldName:
			session.Step = stepEditName
			b.sendMessage(session.ChatID, fmt.Sprintf("当前名称：%s\n请输入新的监控名称。", zeroIfEmpty(session.Draft.Name)))
		case editFieldChain:
			session.Step = stepChain
			b.sendChainPrompt(session.ChatID, b.editChainPrompt(session.Draft.ChainID))
		case editFieldTargetAddress:
			session.Step = stepTargetAddress
			b.sendMessage(session.ChatID, editTargetAddressPrompt(session.Draft))
		case editFieldPresetArg:
			session.Step = stepProtocolPresetArg
			if presetKind, ok := detectRatePresetKind(session.Draft); ok {
				session.PresetKind = presetKind
				session.DEXPresetKind = ""
				if isMorphoPresetKind(presetKind) {
					session.Step = stepMorphoMarketID
				}
				b.sendMessage(session.ChatID, editStatePresetArgPrompt(session.Draft))
				return nil
			}
			if dexPresetKind, ok := detectDEXPresetKind(session.Draft); ok {
				session.PresetKind = ""
				session.DEXPresetKind = dexPresetKind
				b.sendMessage(session.ChatID, editStatePresetArgPrompt(session.Draft))
				return nil
			}
			b.sendMessage(session.ChatID, "当前监控不是可识别的 preset。")
			return nil
		case editFieldCondition:
			session.Step = stepCondition
			b.sendConditionPrompt(session.ChatID, editConditionPrompt(b.buildConditionPrompt(session.Draft), session.Draft), session.Draft)
		case editFieldThreshold:
			condition := models.ThresholdCondition(session.Draft.ThresholdCondition)
			if session.Draft.ThresholdCondition == "" {
				b.sendMessage(session.ChatID, "当前监控还未设置条件，请先编辑“条件”。")
				return nil
			}
			if !conditionNeedsValue(condition) {
				b.sendMessage(session.ChatID, fmt.Sprintf("当前条件为 %s，无需单独设置阈值。", session.Draft.ThresholdCondition))
				return nil
			}
			session.Step = stepThreshold
			b.sendMessage(session.ChatID, editThresholdPrompt(session.Draft, condition))
		case editFieldInterval:
			session.Step = stepInterval
			b.sendMessage(session.ChatID, fmt.Sprintf("当前检查间隔：%d 秒\n请输入新的检查间隔（秒），最小 30。", session.Draft.CheckInterval))
		case editFieldMethod:
			session.Step = stepStateMethod
			b.sendMessage(session.ChatID, editMethodPrompt(session.Draft))
		case editFieldMethodParams:
			session.Step = stepStateParams
			b.sendMessage(session.ChatID, editMethodParamsPrompt(session.Draft))
		case editFieldMethodFrom:
			session.Step = stepStateMethodFrom
			b.sendMessage(session.ChatID, editMethodFromPrompt(session.Draft))
		case editFieldMethodValue:
			session.Step = stepStateMethodValue
			b.sendMessage(session.ChatID, editMethodValuePrompt(session.Draft))
		case editFieldReturnType:
			session.Step = stepStateReturnType
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		case editFieldQueryPlan:
			session.Draft.MethodSignature = ""
			session.Draft.MethodABI = ""
			session.Draft.MethodParams = nil
			clearStateMethodCallContext(session.Draft)
			session.Step = stepStateQueryPlan
			b.sendMessage(session.ChatID, editQueryPlanPrompt(session.Draft))
		case editFieldBalanceToken:
			session.Step = stepBalanceToken
			b.sendBalanceTokenPrompt(session.ChatID, editBalanceTokenPrompt(session.Draft))
		case editFieldEventSignature:
			session.Step = stepEventSignature
			b.sendMessage(session.ChatID, editEventSignaturePrompt(session.Draft, b.eventSignaturePrompt()))
		case editFieldEventTopics:
			session.Step = stepEventTopics
			b.sendMessage(session.ChatID, editEventTopicsPrompt(session.Draft))
		case editFieldTxDirection:
			session.Step = stepTxDirection
			b.sendTxDirectionPrompt(session.ChatID, editTxDirectionPrompt(session.Draft))
		case editFieldTxMinValue:
			session.Step = stepTxMinValue
			b.sendMessage(session.ChatID, editTxMinValuePrompt(session.Draft))
		}
		return nil

	case stepEditName:
		name := strings.TrimSpace(input)
		if name == "" {
			b.sendMessage(session.ChatID, "监控名称不能为空。")
			return nil
		}
		session.Draft.Name = name
		return b.finishWizard(session)

	case stepTargetAddress:
		if session.Mode != wizardModeEdit {
			switch session.Draft.MonitorType {
			case string(models.MonitorTypeState):
				if dexPresetKind, ok := parseDEXPresetKind(session.Draft.MonitorType, input); ok {
					session.PresetKind = ""
					session.DEXPresetKind = dexPresetKind
					session.Draft.MethodSignature = dexPresetMethodSignature(dexPresetKind)
					session.Draft.MethodABI = ""
					session.Draft.MethodParams = nil
					clearStateMethodCallContext(session.Draft)
					session.Draft.QueryPlan = ""
					session.Draft.ReturnType = ""
					session.Step = stepProtocolPresetArg
					b.sendMessage(session.ChatID, dexPresetPrompt(dexPresetKind))
					return nil
				}

				if presetKind, ok := parseRatePresetKind(input); ok {
					session.DEXPresetKind = ""
					session.PresetKind = presetKind
					session.Draft.MethodSignature = ratePresetMethodSignature(presetKind)
					session.Draft.MethodABI = ""
					session.Draft.MethodParams = nil
					clearStateMethodCallContext(session.Draft)
					session.Draft.QueryPlan = ""
					session.Draft.ReturnType = ""

					if isMorphoPresetKind(presetKind) {
						morphoAddress, ok := contract.MorphoCoreAddress(session.Draft.ChainID)
						if !ok {
							b.sendMessage(session.ChatID, "当前仅支持 Ethereum / Base 的 Morpho 利率预设。")
							return nil
						}

						session.Draft.TargetAddress = morphoAddress
						if presetKind == ratePresetMorpho {
							session.Step = stepMorphoMode
							b.sendMorphoModePrompt(session.ChatID)
							return nil
						}
						session.Draft.MethodSignature = ratePresetMethodSignature(presetKind)
						session.Step = stepMorphoMarketID
						b.sendMessage(session.ChatID, morphoMarketIDPrompt(presetKind))
						return nil
					}

					session.Step = stepProtocolPresetArg
					b.sendMessage(session.ChatID, ratePresetPrompt(presetKind))
					return nil
				}
			case string(models.MonitorTypeTransaction):
				if dexPresetKind, ok := parseDEXPresetKind(session.Draft.MonitorType, input); ok {
					session.PresetKind = ""
					session.DEXPresetKind = dexPresetKind
					session.Step = stepProtocolPresetArg
					b.sendMessage(session.ChatID, dexPresetPrompt(dexPresetKind))
					return nil
				}
			}
		}

		address := utils.NormalizeAddress(input)
		if address == "" {
			b.sendMessage(session.ChatID, "地址格式不正确，请输入有效的 EVM 地址。")
			return nil
		}
		session.Draft.TargetAddress = address

		if session.Mode == wizardModeEdit {
			if presetKind, ok := detectRatePresetKind(session.Draft); ok && !isMorphoPresetKind(presetKind) {
				if err := rebuildRatePresetConfig(session.Draft, presetKind, address); err != nil {
					b.sendMessage(session.ChatID, fmt.Sprintf("重建 preset 查询方案失败：%v", err))
					return nil
				}
			} else if dexPresetKind, ok := detectDEXPresetKind(session.Draft); ok {
				if err := rebuildDEXPresetConfig(session.Draft, dexPresetKind, address); err != nil {
					b.sendMessage(session.ChatID, fmt.Sprintf("重建 DEX preset 查询方案失败：%v", err))
					return nil
				}
			} else if session.Draft.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(session.Draft.QueryPlan) == "" {
				session.Draft.MethodABI = ""
			}
			return b.finishWizard(session)
		}

		switch session.Draft.MonitorType {
		case string(models.MonitorTypeState):
			session.Step = stepStateMethod
			b.sendMessage(session.ChatID, "请输入方法签名，例如 totalSupply()、balanceOf(address)、owner()。\n如需高级多步查询，请回复 advanced。")
		case string(models.MonitorTypeBalance):
			session.Step = stepBalanceToken
			b.sendBalanceTokenPrompt(session.ChatID, "请输入代币合约地址；如果要监控原生币余额，可点击“原生币”按钮或回复 native。")
		case string(models.MonitorTypeEvent):
			session.Step = stepEventSignature
			b.sendMessage(session.ChatID, b.eventSignaturePrompt())
		case string(models.MonitorTypeTransaction):
			session.Step = stepTxDirection
			b.sendTxDirectionPrompt(session.ChatID, txDirectionPrompt())
		}
		return nil

	case stepMorphoMode:
		presetKind, ok := parseMorphoPresetMode(input)
		if !ok {
			b.sendMorphoModePrompt(session.ChatID)
			return nil
		}
		session.PresetKind = presetKind
		session.Draft.MethodSignature = ratePresetMethodSignature(presetKind)
		session.Step = stepMorphoMarketID
		b.sendMessage(session.ChatID, morphoMarketIDPrompt(presetKind))
		return nil

	case stepStateMethod:
		if isAdvancedQuery(input) {
			session.Draft.MethodSignature = ""
			session.Draft.MethodABI = ""
			session.Draft.MethodParams = nil
			clearStateMethodCallContext(session.Draft)
			session.Draft.QueryPlan = ""
			session.Step = stepStateQueryPlan
			if session.Mode == wizardModeEdit {
				b.sendMessage(session.ChatID, editQueryPlanPrompt(session.Draft))
			} else {
				b.sendMessage(session.ChatID, advancedQueryPlanPrompt())
			}
			return nil
		}

		methodSignature, err := normalizeMethodSignature(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		session.Draft.MethodSignature = methodSignature
		session.Draft.MethodABI = ""
		session.Draft.QueryPlan = ""
		session.Step = stepStateParams
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editMethodParamsPrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "请输入方法参数 JSON 数组；无参数请回复 []。示例：[42] 或 [\"0xabc...\"]")
		}
		return nil

	case stepMorphoMarketID:
		marketID, err := contract.NormalizeBytes32Hex(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}

		var queryPlan string
		switch session.PresetKind {
		case ratePresetMorphoSupply:
			queryPlan, err = contract.BuildMorphoSupplyAPYQueryPlan(marketID)
		default:
			queryPlan, err = contract.BuildMorphoBorrowAPYQueryPlan(marketID)
		}
		if err != nil {
			b.sendMessage(session.ChatID, fmt.Sprintf("生成 Morpho 查询方案失败：%v", err))
			return nil
		}

		session.Draft.QueryPlan = queryPlan
		session.Draft.ReturnType = "uint256"
		if strings.TrimSpace(session.Draft.Name) == "" {
			switch session.PresetKind {
			case ratePresetMorphoSupply:
				session.Draft.Name = fmt.Sprintf("Morpho Earn APY %s", utils.ShortenAddress(marketID))
			default:
				session.Draft.Name = fmt.Sprintf("Morpho Borrow APY %s", utils.ShortenAddress(marketID))
			}
		}
		successMessage := ratePresetSuccessMessage(session.PresetKind)
		session.PresetKind = ""
		if session.Mode == wizardModeEdit && session.EditField == editFieldPresetArg {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendConditionPrompt(session.ChatID, successMessage+b.buildConditionPrompt(session.Draft), session.Draft)
		return nil

	case stepProtocolPresetArg:
		if session.DEXPresetKind != "" {
			if isDEXPricePresetKind(session.DEXPresetKind) {
				targetAddress, queryPlan, returnType, methodParams, _, err := buildDEXStatePreset(session.DEXPresetKind, session.Draft.ChainID, input)
				if err != nil {
					b.sendMessage(session.ChatID, err.Error())
					return nil
				}

				session.Draft.TargetAddress = targetAddress
				session.Draft.MethodSignature = dexPresetMethodSignature(session.DEXPresetKind)
				session.Draft.QueryPlan = queryPlan
				session.Draft.ReturnType = returnType
				session.Draft.MethodABI = ""
				session.Draft.MethodParams = methodParams
				clearStateMethodCallContext(session.Draft)
				if strings.TrimSpace(session.Draft.Name) == "" {
					session.Draft.Name = dexPresetDefaultName(session.DEXPresetKind, targetAddress, methodParams)
				}
				successMessage := dexPresetSuccessMessage(session.DEXPresetKind)
				session.DEXPresetKind = ""
				if session.Mode == wizardModeEdit && session.EditField == editFieldPresetArg {
					return b.finishWizard(session)
				}
				session.Step = stepCondition
				b.sendConditionPrompt(session.ChatID, successMessage+b.buildConditionPrompt(session.Draft), session.Draft)
				return nil
			}

			targetAddress, err := buildDEXTxPreset(session.DEXPresetKind, input)
			if err != nil {
				b.sendMessage(session.ChatID, err.Error())
				return nil
			}

			session.Draft.TargetAddress = targetAddress
			session.Draft.MethodSignature = dexTxPresetMarker(session.DEXPresetKind)
			session.Draft.MethodABI = ""
			session.Draft.MethodParams = nil
			clearStateMethodCallContext(session.Draft)
			session.Draft.QueryPlan = ""
			session.Draft.ReturnType = ""
			if strings.TrimSpace(session.Draft.Name) == "" {
				session.Draft.Name = dexPresetDefaultName(session.DEXPresetKind, targetAddress, nil)
			}
			successMessage := dexPresetSuccessMessage(session.DEXPresetKind)
			session.DEXPresetKind = ""
			session.Step = stepTxDirection
			b.sendTxDirectionPrompt(session.ChatID, successMessage+txDirectionPrompt())
			return nil
		}

		targetAddress, queryPlan, returnType, err := buildRatePreset(session.PresetKind, session.Draft.ChainID, input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}

		session.Draft.TargetAddress = targetAddress
		session.Draft.QueryPlan = queryPlan
		session.Draft.ReturnType = returnType
		session.Draft.MethodABI = ""
		session.Draft.MethodParams = nil
		clearStateMethodCallContext(session.Draft)
		if strings.TrimSpace(session.Draft.Name) == "" {
			session.Draft.Name = ratePresetDefaultName(session.PresetKind, targetAddress)
		}
		successMessage := ratePresetSuccessMessage(session.PresetKind)
		session.PresetKind = ""
		if session.Mode == wizardModeEdit && session.EditField == editFieldPresetArg {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendConditionPrompt(session.ChatID, successMessage+b.buildConditionPrompt(session.Draft), session.Draft)
		return nil

	case stepStateQueryPlan:
		queryPlan, err := normalizeQueryPlan(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		session.Draft.QueryPlan = queryPlan
		session.Draft.MethodSignature = ""
		session.Draft.MethodABI = ""
		session.Draft.MethodParams = nil
		clearStateMethodCallContext(session.Draft)
		session.Step = stepStateReturnType
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "请输入最终结果的返回值类型，例如 uint256、string、bool、address。写方法如无返回值，请填 bool，用于监控模拟执行是否成功。")
		}
		return nil

	case stepStateParams:
		params, err := parseJSONArray(input)
		if err != nil {
			b.sendMessage(session.ChatID, fmt.Sprintf("参数格式不正确：%v", err))
			return nil
		}
		session.Draft.MethodParams = params
		if session.Mode == wizardModeEdit && session.EditField == editFieldMethodParams {
			return b.finishWizard(session)
		}
		if session.Mode == wizardModeEdit {
			session.Step = stepStateReturnType
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		} else {
			session.Step = stepStateMethodFrom
			b.sendMessage(session.ChatID, "可选：请输入 eth_call 使用的 from 地址；不指定请回复 skip。某些写方法依赖 msg.sender。")
		}
		return nil

	case stepStateMethodFrom:
		methodFrom, err := normalizeOptionalMethodFrom(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		session.Draft.MethodFrom = methodFrom
		if session.Mode == wizardModeEdit && session.EditField == editFieldMethodFrom {
			return b.finishWizard(session)
		}
		session.Step = stepStateMethodValue
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editMethodValuePrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "可选：请输入 eth_call 使用的 msg.value（Wei）；不指定请回复 skip。")
		}
		return nil

	case stepStateMethodValue:
		methodValue, err := normalizeOptionalMethodValue(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		session.Draft.MethodValue = methodValue
		if session.Mode == wizardModeEdit && session.EditField == editFieldMethodValue {
			return b.finishWizard(session)
		}
		session.Step = stepStateReturnType
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "请输入返回值类型，例如 uint256、string、bool、address。写方法如无返回值，请填 bool，用于监控模拟执行是否成功。")
		}
		return nil

	case stepStateReturnType:
		returnType := strings.TrimSpace(input)
		if returnType == "" {
			b.sendMessage(session.ChatID, "返回值类型不能为空。")
			return nil
		}
		session.Draft.ReturnType = returnType
		b.autoCompleteStateMethodABI(session.Draft)
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendConditionPrompt(session.ChatID, b.buildConditionPrompt(session.Draft), session.Draft)
		return nil

	case stepBalanceToken:
		if isNativeBalance(input) {
			session.Draft.TokenAddress = ""
		} else {
			tokenAddress := utils.NormalizeAddress(input)
			if tokenAddress == "" {
				b.sendBalanceTokenPrompt(session.ChatID, "代币合约地址格式不正确，请重新输入；如果要监控原生币余额，可点击“原生币”按钮或回复 native。")
				return nil
			}
			session.Draft.TokenAddress = tokenAddress
		}
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendConditionPrompt(session.ChatID, b.buildConditionPrompt(session.Draft), session.Draft)
		return nil

	case stepEventSignature:
		eventSignature, err := normalizeEventSignature(input)
		if err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		session.Draft.EventSignature = eventSignature
		session.Step = stepEventTopics
		b.sendMessage(session.ChatID, "如需 topic 过滤，请输入 JSON 数组；跳过请回复 []。示例：[\"0x000...\"]")
		return nil

	case stepEventTopics:
		topics, err := parseStringArray(input)
		if err != nil {
			b.sendMessage(session.ChatID, fmt.Sprintf("topic 格式不正确：%v", err))
			return nil
		}
		session.Draft.EventTopics = topics
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepInterval
		b.sendMessage(session.ChatID, "请输入检查间隔（秒），最小 30。")
		return nil

	case stepTxDirection:
		direction, ok := parseTxDirection(input)
		if !ok {
			b.sendTxDirectionPrompt(session.ChatID, txDirectionPrompt())
			return nil
		}
		session.Draft.TxDirection = direction
		if session.Mode == wizardModeEdit && session.EditField == editFieldTxDirection {
			return b.finishWizard(session)
		}
		session.Step = stepTxMinValue
		b.sendMessage(session.ChatID, "请输入最小交易金额（Wei），不限制请回复 0。")
		return nil

	case stepTxMinValue:
		minValue, err := parsePositiveInteger(input)
		if err != nil {
			b.sendMessage(session.ChatID, "最小金额必须是非负整数。")
			return nil
		}
		session.Draft.MinValue = minValue
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepInterval
		b.sendMessage(session.ChatID, "请输入检查间隔（秒），最小 30。")
		return nil

	case stepCondition:
		condition, ok := parseCondition(input)
		if !ok {
			prompt := b.buildConditionPrompt(session.Draft)
			if session.Mode == wizardModeEdit {
				prompt = editConditionPrompt(prompt, session.Draft)
			}
			b.sendConditionPrompt(session.ChatID, prompt, session.Draft)
			return nil
		}
		session.Draft.ThresholdCondition = string(condition)
		clearConditionTargets(session.Draft)
		if !conditionNeedsValue(condition) {
			if session.Mode == wizardModeEdit {
				return b.finishWizard(session)
			}
			session.Step = stepInterval
			b.sendMessage(session.ChatID, "请输入检查间隔（秒），最小 30。")
			return nil
		}
		session.Step = stepThreshold
		prompt := thresholdPrompt(session.Draft, condition)
		if session.Mode == wizardModeEdit {
			prompt = editThresholdPrompt(session.Draft, condition)
		}
		b.sendMessage(session.ChatID, prompt)
		return nil

	case stepThreshold:
		if err := applyThresholdInput(session.Draft, input); err != nil {
			b.sendMessage(session.ChatID, err.Error())
			return nil
		}
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepInterval
		b.sendMessage(session.ChatID, "请输入检查间隔（秒），最小 30。")
		return nil

	case stepInterval:
		interval, err := strconv.Atoi(strings.TrimSpace(input))
		if err != nil || interval < 30 {
			b.sendMessage(session.ChatID, "检查间隔必须是大于等于 30 的整数。")
			return nil
		}
		session.Draft.CheckInterval = interval
		return b.finishWizard(session)
	}

	return nil
}

func (b *Bot) finishWizard(session *monitorWizardSession) error {
	chain, ok := b.findChainByID(session.Draft.ChainID)
	if !ok {
		return fmt.Errorf("所选链不存在或不可用")
	}

	config := session.Draft
	if strings.TrimSpace(config.Name) == "" {
		config.Name = defaultMonitorName(config, chain)
	}

	if config.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(config.QueryPlan) == "" {
		if err := b.ensureStateMethodABI(config); err != nil {
			return err
		}
	}

	if session.Mode == wizardModeEdit {
		if err := b.updateEditedMonitor(config, session.Original); err != nil {
			return err
		}
		b.clearSession(session.TelegramID)
		b.sendMessageWithInlineKeyboard(session.ChatID, formatEditSummary(config, chain), monitorDetailKeyboard(config))
		return nil
	}

	if err := b.storage.CreateMonitorConfig(config); err != nil {
		return fmt.Errorf("保存监控失败: %w", err)
	}

	if b.monitorMgr != nil {
		if err := b.monitorMgr.AddMonitor(config); err != nil {
			_ = b.storage.DeleteMonitorConfig(config.ID)
			return fmt.Errorf("启动监控失败: %w", err)
		}
	}

	b.clearSession(session.TelegramID)
	b.sendMessageWithInlineKeyboard(session.ChatID, formatCreationSummary(config, chain), monitorDetailKeyboard(config))
	return nil
}

func (b *Bot) autoCompleteStateMethodABI(config *models.MonitorConfig) {
	if config == nil || config.MonitorType != string(models.MonitorTypeState) || strings.TrimSpace(config.QueryPlan) != "" {
		return
	}
	if strings.TrimSpace(config.TargetAddress) == "" || strings.TrimSpace(config.MethodSignature) == "" || strings.TrimSpace(config.ReturnType) == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	methodABI, returnType, autoCompleted, err := contract.BuildMethodABIWithAutoComplete(
		ctx,
		config.ChainID,
		config.TargetAddress,
		config.MethodSignature,
		config.ReturnType,
	)
	if err != nil {
		b.log.Warn("Failed to prepare state method ABI",
			zap.Error(err),
			zap.Int64("chain_id", config.ChainID),
			zap.String("target", config.TargetAddress),
			zap.String("method_signature", config.MethodSignature),
		)
		return
	}

	config.MethodABI = methodABI
	if strings.TrimSpace(returnType) != "" {
		config.ReturnType = returnType
	}
	b.applyStateMethodReturnTypeDefaults(config)
	if autoCompleted {
		b.log.Info("Auto-completed method ABI from Etherscan",
			zap.Int64("chain_id", config.ChainID),
			zap.String("target", config.TargetAddress),
			zap.String("method_signature", config.MethodSignature),
			zap.String("return_type", config.ReturnType),
		)
	}
}

func (b *Bot) ensureStateMethodABI(config *models.MonitorConfig) error {
	if config == nil || config.MonitorType != string(models.MonitorTypeState) || strings.TrimSpace(config.QueryPlan) != "" {
		return nil
	}
	if strings.TrimSpace(config.MethodABI) != "" {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	methodABI, returnType, _, err := contract.BuildMethodABIWithAutoComplete(
		ctx,
		config.ChainID,
		config.TargetAddress,
		config.MethodSignature,
		config.ReturnType,
	)
	if err != nil {
		return fmt.Errorf("生成方法 ABI 失败: %w", err)
	}
	config.MethodABI = methodABI
	if strings.TrimSpace(returnType) != "" {
		config.ReturnType = returnType
	}
	b.applyStateMethodReturnTypeDefaults(config)
	return nil
}

func (b *Bot) applyStateMethodReturnTypeDefaults(config *models.MonitorConfig) {
	if config == nil || strings.TrimSpace(config.MethodABI) == "" || strings.TrimSpace(config.MethodSignature) == "" {
		return
	}

	methodInfo, err := contract.DescribeMethod(config.MethodABI, config.MethodSignature)
	if err != nil {
		return
	}
	if (!methodInfo.ReadOnly || strings.TrimSpace(config.MethodFrom) != "" || strings.TrimSpace(config.MethodValue) != "") && methodInfo.OutputCount == 0 {
		config.ReturnType = "bool"
	}
}

func (b *Bot) formatChainPrompt() string {
	chains, err := b.storage.GetAllActiveChains()
	if err != nil || len(chains) == 0 {
		return "当前没有可用链，请稍后再试。"
	}

	sort.Slice(chains, func(i, j int) bool {
		return chains[i].ChainID < chains[j].ChainID
	})

	var lines []string
	lines = append(lines, "请选择区块链，可点击按钮或回复链名称、符号、chain ID：")
	for _, chain := range chains {
		lines = append(lines, fmt.Sprintf("- %d: %s (%s)", chain.ChainID, chain.Name, chain.Symbol))
	}

	return strings.Join(lines, "\n")
}

func (b *Bot) findChain(input string) (*models.Chain, bool) {
	chains, err := b.storage.GetAllActiveChains()
	if err != nil {
		return nil, false
	}

	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil, false
	}

	for _, chain := range chains {
		if trimmed == strconv.FormatInt(chain.ChainID, 10) ||
			strings.EqualFold(trimmed, chain.Name) ||
			strings.EqualFold(trimmed, chain.Symbol) {
			return chain, true
		}
	}

	return nil, false
}

func (b *Bot) findChainByID(chainID int64) (*models.Chain, bool) {
	chain, err := b.storage.GetChainByChainID(chainID)
	if err != nil || chain == nil || !chain.IsActive {
		return nil, false
	}
	return chain, true
}

func (b *Bot) targetAddressPrompt(monitorType string) string {
	switch monitorType {
	case string(models.MonitorTypeTransaction):
		return "请输入要监控的钱包 / 合约地址；如需 DEX Pool 交易 preset，可直接回复 uniswap_tx（V3） / uniswap_v2_tx / pancake_tx / baseswap_tx / alienbase_tx / aerodrome_tx / velodrome_tx / curve_tx / fluid_tx / balancer_tx。"
	case string(models.MonitorTypeBalance):
		return "请输入要监控的钱包地址。"
	case string(models.MonitorTypeState):
		return "请输入要监控的合约地址；如需利率 preset，可直接回复 morpho（再选 borrow/supply） / morpho_borrow / morpho_supply(morpho_earn) / aave_supply / aave_borrow / euler_supply / euler_borrow / silo_supply / silo_borrow；如需 DEX Pool 价格 preset，可直接回复 uniswap（V3） / uniswap_v4 / uniswap_v2 / pancake / baseswap / alienbase / aerodrome / velodrome / curve / fluid / balancer。"
	default:
		return "请输入要监控的合约地址。"
	}
}

func (b *Bot) eventSignaturePrompt() string {
	signatures := commonabi.CommonEventSignatures()
	keys := make([]string, 0, len(signatures))
	for key := range signatures {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	lines := []string{"请输入事件签名，例如 Transfer(address,address,uint256)。常用事件："}
	for _, key := range keys {
		lines = append(lines, fmt.Sprintf("- %s -> %s", key, signatures[key]))
	}
	return strings.Join(lines, "\n")
}

func parseMonitorType(input string) (models.MonitorType, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "状态", "state":
		return models.MonitorTypeState, true
	case "余额", "balance":
		return models.MonitorTypeBalance, true
	case "事件", "event":
		return models.MonitorTypeEvent, true
	case "交易", "transaction", "tx":
		return models.MonitorTypeTransaction, true
	default:
		return "", false
	}
}

func normalizeMethodSignature(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", fmt.Errorf("方法签名不能为空")
	}

	normalizedNoArg := map[string]string{
		"totalsupply": "totalSupply()",
		"name":        "name()",
		"symbol":      "symbol()",
		"decimals":    "decimals()",
		"owner":       "owner()",
		"paused":      "paused()",
	}
	if !strings.Contains(trimmed, "(") {
		if signature, ok := normalizedNoArg[strings.ToLower(trimmed)]; ok {
			return signature, nil
		}
		return "", fmt.Errorf("请输入完整方法签名，例如 totalSupply() 或 balanceOf(address)")
	}

	if _, err := contract.BuildReadOnlyMethodABI(trimmed, "string"); err != nil {
		return "", fmt.Errorf("方法签名格式不正确，请检查后重试")
	}

	return trimmed, nil
}

func morphoModePrompt() string {
	return "请选择 Morpho 利率类型，可点击按钮或输入 borrow / supply（或 earn）。"
}

func morphoMarketIDPrompt(kind ratePresetKind) string {
	switch kind {
	case ratePresetMorphoSupply:
		return "请输入 Morpho marketId（bytes32，0x 开头 64 位十六进制），用于生成 Morpho 存款 / Earn APY 预设。\n示例：0xc54d..."
	default:
		return "请输入 Morpho marketId（bytes32，0x 开头 64 位十六进制），用于生成 Morpho 借款 APY 预设。\n示例：0xc54d..."
	}
}

func normalizeQueryPlan(input string) (string, error) {
	plan, err := contract.ParseQueryPlan(strings.TrimSpace(input))
	if err != nil {
		return "", fmt.Errorf("query_plan 格式不正确: %w", err)
	}

	data, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("query_plan 序列化失败: %w", err)
	}

	return string(data), nil
}

func advancedQueryPlanPrompt() string {
	return `请输入高级 query_plan JSON。

支持多步只读查询、tuple 引用、动态 contract_address，以及 kind=calc 计算步骤。
引用格式：{"$ref":"step_name"} 或 {"$ref":"step_name.field"}
当前内置 calc op：euler_borrow_apy、euler_supply_apy、morpho_rate_to_apy、morpho_supply_apy。

Morpho 利率示例：
{
  "steps": [
    {
      "name": "market_params",
      "method_signature": "idToMarketParams(bytes32)",
      "method_abi": "[{\"name\":\"idToMarketParams\",\"type\":\"function\",\"stateMutability\":\"view\",\"inputs\":[{\"name\":\"id\",\"type\":\"bytes32\"}],\"outputs\":[{\"name\":\"marketParams\",\"type\":\"tuple\",\"components\":[{\"name\":\"loanToken\",\"type\":\"address\"},{\"name\":\"collateralToken\",\"type\":\"address\"},{\"name\":\"oracle\",\"type\":\"address\"},{\"name\":\"irm\",\"type\":\"address\"},{\"name\":\"lltv\",\"type\":\"uint256\"}]}]}]",
      "params": ["0xYOUR_MARKET_ID_BYTES32"]
    },
    {
      "name": "market",
      "method_signature": "market(bytes32)",
      "method_abi": "[{\"name\":\"market\",\"type\":\"function\",\"stateMutability\":\"view\",\"inputs\":[{\"name\":\"id\",\"type\":\"bytes32\"}],\"outputs\":[{\"name\":\"market\",\"type\":\"tuple\",\"components\":[{\"name\":\"totalSupplyAssets\",\"type\":\"uint128\"},{\"name\":\"totalSupplyShares\",\"type\":\"uint128\"},{\"name\":\"totalBorrowAssets\",\"type\":\"uint128\"},{\"name\":\"totalBorrowShares\",\"type\":\"uint128\"},{\"name\":\"lastUpdate\",\"type\":\"uint128\"},{\"name\":\"fee\",\"type\":\"uint128\"}]}]}]",
      "params": ["0xYOUR_MARKET_ID_BYTES32"]
    },
    {
      "name": "borrow_rate",
      "contract_address": {"$ref": "market_params.irm"},
      "method_signature": "borrowRateView((address,address,address,address,uint256),(uint128,uint128,uint128,uint128,uint128,uint128))",
      "method_abi": "[{\"name\":\"borrowRateView\",\"type\":\"function\",\"stateMutability\":\"view\",\"inputs\":[{\"name\":\"marketParams\",\"type\":\"tuple\",\"components\":[{\"name\":\"loanToken\",\"type\":\"address\"},{\"name\":\"collateralToken\",\"type\":\"address\"},{\"name\":\"oracle\",\"type\":\"address\"},{\"name\":\"irm\",\"type\":\"address\"},{\"name\":\"lltv\",\"type\":\"uint256\"}]},{\"name\":\"market\",\"type\":\"tuple\",\"components\":[{\"name\":\"totalSupplyAssets\",\"type\":\"uint128\"},{\"name\":\"totalSupplyShares\",\"type\":\"uint128\"},{\"name\":\"totalBorrowAssets\",\"type\":\"uint128\"},{\"name\":\"totalBorrowShares\",\"type\":\"uint128\"},{\"name\":\"lastUpdate\",\"type\":\"uint128\"},{\"name\":\"fee\",\"type\":\"uint128\"}]}],\"outputs\":[{\"name\":\"rate\",\"type\":\"uint256\"}]}]",
      "params": [
        {"$ref": "market_params"},
        {"$ref": "market"}
      ]
    }
  ]
}`
}

func isAdvancedQuery(input string) bool {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "advanced", "adv", "高级":
		return true
	default:
		return false
	}
}

func normalizeEventSignature(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", fmt.Errorf("事件签名不能为空")
	}

	for name, signature := range commonabi.CommonEventSignatures() {
		if strings.EqualFold(trimmed, name) || strings.EqualFold(trimmed, signature) {
			return signature, nil
		}
	}

	if !strings.Contains(trimmed, "(") || !strings.Contains(trimmed, ")") {
		return "", fmt.Errorf("请输入完整事件签名，例如 Transfer(address,address,uint256)")
	}

	return trimmed, nil
}

func parseJSONArray(input string) ([]interface{}, error) {
	if isSkip(input) {
		return []interface{}{}, nil
	}

	decoder := json.NewDecoder(strings.NewReader(input))
	decoder.UseNumber()

	var values []interface{}
	if err := decoder.Decode(&values); err != nil {
		return nil, err
	}

	if values == nil {
		return []interface{}{}, nil
	}

	return values, nil
}

func parseStringArray(input string) ([]string, error) {
	if isSkip(input) {
		return []string{}, nil
	}

	var values []string
	if err := json.Unmarshal([]byte(input), &values); err != nil {
		return nil, err
	}
	if values == nil {
		return []string{}, nil
	}

	return values, nil
}

func parseTxDirection(input string) (models.TxDirection, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "in", "receive", "incoming", "接收", "转入":
		return models.TxDirectionIn, true
	case "out", "send", "outgoing", "发送", "转出":
		return models.TxDirectionOut, true
	case "both", "all", "双向":
		return models.TxDirectionBoth, true
	default:
		return "", false
	}
}

func parseCondition(input string) (models.ThresholdCondition, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "above", "高于", "大于":
		return models.ThresholdAbove, true
	case "below", "低于", "小于":
		return models.ThresholdBelow, true
	case "change", "变化", "变动":
		return models.ThresholdChange, true
	case "equals", "equal", "等于":
		return models.ThresholdEquals, true
	case "not_equals", "not-equals", "!=", "不等于", "变化即告警":
		return models.ThresholdNotEquals, true
	case "contains", "包含":
		return models.ThresholdContains, true
	default:
		return "", false
	}
}

func conditionPrompt(returnType string) string {
	conditions := supportedConditions(returnType)
	return fmt.Sprintf("请选择监控条件，可点击按钮或手动输入：%s", strings.Join(conditions, " / "))
}

func (b *Bot) buildConditionPrompt(config *models.MonitorConfig) string {
	base := conditionPrompt(conditionReturnType(config))
	if b.monitorMgr == nil {
		return base
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	currentValue, err := b.monitorMgr.PreviewCurrentValue(ctx, config)
	if err != nil {
		b.log.Warn("Failed to preview current value for condition prompt",
			zap.Error(err),
			zap.String("monitor_type", config.MonitorType),
			zap.Int64("chain_id", config.ChainID),
			zap.String("target", config.TargetAddress),
		)
		return base + "\n当前值参考暂时获取失败，可直接继续设置条件。"
	}

	return fmt.Sprintf("当前值参考：%s\n%s", currentValue, base)
}

func supportedConditions(returnType string) []string {
	if isNumericType(returnType) {
		return []string{"above", "below", "change", "equals", "not_equals"}
	}

	switch strings.ToLower(strings.TrimSpace(returnType)) {
	case "bool", "address":
		return []string{"equals", "not_equals"}
	default:
		return []string{"equals", "not_equals", "contains"}
	}
}

func conditionReturnType(config *models.MonitorConfig) string {
	if config.MonitorType == string(models.MonitorTypeBalance) {
		return "uint256"
	}
	return config.ReturnType
}

func conditionNeedsValue(condition models.ThresholdCondition) bool {
	return condition != models.ThresholdNotEquals
}

func thresholdPrompt(config *models.MonitorConfig, condition models.ThresholdCondition) string {
	if config.MonitorType == string(models.MonitorTypeTransaction) {
		return "请输入比较值。"
	}

	returnType := conditionReturnType(config)
	if isNumericType(returnType) {
		return "请输入阈值（整数，通常使用链上原始单位）。"
	}
	if strings.EqualFold(returnType, "bool") {
		return "请输入期望值：true 或 false。"
	}
	if strings.EqualFold(returnType, "address") {
		return "请输入期望地址。"
	}
	if condition == models.ThresholdContains {
		return "请输入要匹配的子串。"
	}
	return "请输入期望值。"
}

func applyThresholdInput(config *models.MonitorConfig, input string) error {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return fmt.Errorf("比较值不能为空")
	}

	returnType := conditionReturnType(config)
	condition := models.ThresholdCondition(config.ThresholdCondition)

	if isNumericType(returnType) {
		value, err := parsePositiveInteger(trimmed)
		if err != nil {
			return fmt.Errorf("请输入合法的整数阈值")
		}
		if config.MonitorType == string(models.MonitorTypeState) && condition == models.ThresholdEquals {
			config.ExpectedValue = value
		} else {
			config.BalanceThreshold = value
		}
		return nil
	}

	switch strings.ToLower(returnType) {
	case "bool":
		lower := strings.ToLower(trimmed)
		if lower != "true" && lower != "false" {
			return fmt.Errorf("bool 类型只接受 true 或 false")
		}
		config.ExpectedValue = lower
		return nil
	case "address":
		address := utils.NormalizeAddress(trimmed)
		if address == "" {
			return fmt.Errorf("请输入合法地址")
		}
		config.ExpectedValue = address
		return nil
	default:
		config.ExpectedValue = trimmed
		return nil
	}
}

func parsePositiveInteger(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", fmt.Errorf("empty integer")
	}
	for _, r := range trimmed {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("invalid integer")
		}
	}
	return trimmed, nil
}

func normalizeOptionalMethodFrom(input string) (string, error) {
	if isSkip(input) {
		return "", nil
	}
	address := utils.NormalizeAddress(input)
	if address == "" {
		return "", fmt.Errorf("地址格式不正确，请输入有效的 EVM 地址或回复 skip")
	}
	return address, nil
}

func normalizeOptionalMethodValue(input string) (string, error) {
	if isSkip(input) {
		return "", nil
	}
	value, err := parsePositiveInteger(input)
	if err != nil {
		return "", fmt.Errorf("请输入合法的整数 Wei 金额或回复 skip")
	}
	return value, nil
}

func isNumericType(returnType string) bool {
	returnType = strings.ToLower(strings.TrimSpace(returnType))
	return strings.HasPrefix(returnType, "uint") || strings.HasPrefix(returnType, "int")
}

func isNativeBalance(input string) bool {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "native", "原生", "原生币", "coin":
		return true
	default:
		return false
	}
}

func isSkip(input string) bool {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "", "skip", "[]", "none", "无", "跳过":
		return true
	default:
		return false
	}
}

func clearStateMethodCallContext(config *models.MonitorConfig) {
	if config == nil {
		return
	}
	config.MethodFrom = ""
	config.MethodValue = ""
}

func defaultMonitorName(config *models.MonitorConfig, chain *models.Chain) string {
	shortTarget := utils.ShortenAddress(config.TargetAddress)
	prefix := chain.Name

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if strings.TrimSpace(config.QueryPlan) != "" {
			if label := config.QueryPlanSummaryLabel(); label != "advanced multi-call" {
				return fmt.Sprintf("%s %s %s", prefix, label, shortTarget)
			}
			return fmt.Sprintf("%s 高级查询 %s", prefix, shortTarget)
		}
		return fmt.Sprintf("%s %s %s", prefix, config.MethodSignature, shortTarget)
	case string(models.MonitorTypeBalance):
		return fmt.Sprintf("%s 余额监控 %s", prefix, shortTarget)
	case string(models.MonitorTypeEvent):
		return fmt.Sprintf("%s %s %s", prefix, config.EventSignature, shortTarget)
	case string(models.MonitorTypeTransaction):
		return fmt.Sprintf("%s 交易监控 %s", prefix, shortTarget)
	default:
		return fmt.Sprintf("%s 监控 %s", prefix, shortTarget)
	}
}

func parseEditField(input string, config *models.MonitorConfig) (monitorEditField, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "name", "名称":
		return editFieldName, true
	case "chain", "链", "chain_id", "链id", "链id修改":
		return editFieldChain, true
	case "address", "target", "target_address", "地址", "目标地址":
		return editFieldTargetAddress, true
	case "preset", "preset_arg", "preset参数", "预设", "预设参数", "marketid", "market_id":
		return editFieldPresetArg, supportsPresetArgEditing(config)
	case "condition", "条件":
		return editFieldCondition, supportsConditionEditing(config)
	case "threshold", "阈值", "比较值":
		return editFieldThreshold, supportsConditionEditing(config)
	case "interval", "间隔", "检查间隔":
		return editFieldInterval, true
	case "method", "方法", "方法签名":
		return editFieldMethod, config.MonitorType == string(models.MonitorTypeState)
	case "params", "参数", "method_params", "方法参数":
		return editFieldMethodParams, supportsMethodParamsEditing(config)
	case "from", "method_from", "调用地址", "from地址", "模拟地址":
		return editFieldMethodFrom, supportsMethodCallContextEditing(config)
	case "value", "method_value", "调用金额", "msg.value", "模拟金额":
		return editFieldMethodValue, supportsMethodCallContextEditing(config)
	case "return", "return_type", "返回", "返回类型":
		return editFieldReturnType, config.MonitorType == string(models.MonitorTypeState)
	case "query_plan", "query plan", "查询方案", "高级查询":
		return editFieldQueryPlan, config.MonitorType == string(models.MonitorTypeState)
	case "asset", "token", "资产", "代币", "balance_token":
		return editFieldBalanceToken, config.MonitorType == string(models.MonitorTypeBalance)
	case "event", "事件", "事件签名", "event_signature":
		return editFieldEventSignature, config.MonitorType == string(models.MonitorTypeEvent)
	case "topic", "topics", "event_topics", "事件topics", "过滤器":
		return editFieldEventTopics, config.MonitorType == string(models.MonitorTypeEvent)
	case "direction", "tx_direction", "方向":
		return editFieldTxDirection, config.MonitorType == string(models.MonitorTypeTransaction)
	case "min_value", "tx_min_value", "最小金额", "金额":
		return editFieldTxMinValue, config.MonitorType == string(models.MonitorTypeTransaction)
	default:
		return "", false
	}
}

func isStatePresetConfig(config *models.MonitorConfig) bool {
	if _, ok := detectRatePresetKind(config); ok {
		return true
	}
	_, ok := detectDEXPresetKind(config)
	return ok
}

func supportsPresetArgEditing(config *models.MonitorConfig) bool {
	return config != nil && config.MonitorType == string(models.MonitorTypeState) && isStatePresetConfig(config)
}

func supportsConditionEditing(config *models.MonitorConfig) bool {
	return config.MonitorType == string(models.MonitorTypeState) || config.MonitorType == string(models.MonitorTypeBalance)
}

func supportsMethodParamsEditing(config *models.MonitorConfig) bool {
	return config.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(config.QueryPlan) == "" && strings.TrimSpace(config.MethodSignature) != "" && !isStatePresetConfig(config)
}

func supportsMethodCallContextEditing(config *models.MonitorConfig) bool {
	return config.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(config.QueryPlan) == "" && strings.TrimSpace(config.MethodSignature) != "" && !isStatePresetConfig(config)
}

func editFieldPrompt(config *models.MonitorConfig) string {
	labels := editableFieldLabels(config)
	lines := []string{
		fmt.Sprintf("✏️ 开始编辑监控 #%d", config.ID),
		"",
		fmt.Sprintf("名称: %s", config.Name),
		fmt.Sprintf("当前链 ID: %d", config.ChainID),
	}
	if !isStatePresetConfig(config) || config.MonitorType != string(models.MonitorTypeState) {
		lines = append(lines, fmt.Sprintf("目标: %s", config.TargetAddress))
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if presetKind, ok := detectRatePresetKind(config); ok {
			if presetArg, ok := extractRatePresetArg(config); ok {
				lines = append(lines, fmt.Sprintf("当前%s: %s", ratePresetParameterLabel(presetKind), presetArg))
			}
		} else if presetKind, ok := detectDEXPresetKind(config); ok {
			if presetArg, ok := extractDEXPresetArg(config); ok {
				lines = append(lines, fmt.Sprintf("当前%s: %s", dexPresetParameterLabel(presetKind), presetArg))
			}
		}
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("当前查询方案: %s", config.QueryPlanSummaryLabel()))
		} else {
			lines = append(lines,
				fmt.Sprintf("当前方法: %s", zeroIfEmpty(config.MethodSignature)),
				fmt.Sprintf("当前参数: %s", currentMethodParamsSummary(config)),
				fmt.Sprintf("当前调用地址: %s", currentMethodFromSummary(config)),
				fmt.Sprintf("当前调用金额: %s", currentMethodValueSummary(config)),
			)
		}
		lines = append(lines, fmt.Sprintf("当前返回类型: %s", zeroIfEmpty(config.ReturnType)))
	case string(models.MonitorTypeBalance):
		lines = append(lines, fmt.Sprintf("当前资产: %s", currentBalanceAssetSummary(config)))
	case string(models.MonitorTypeEvent):
		lines = append(lines,
			fmt.Sprintf("当前事件: %s", zeroIfEmpty(config.EventSignature)),
			fmt.Sprintf("当前 topics: %s", currentEventTopicsSummary(config)),
		)
	case string(models.MonitorTypeTransaction):
		lines = append(lines,
			fmt.Sprintf("当前方向: %s", zeroIfEmpty(string(config.TxDirection))),
			fmt.Sprintf("当前最小金额: %s Wei", zeroIfEmpty(config.MinValue)),
		)
	}

	if supportsConditionEditing(config) {
		lines = append(lines,
			fmt.Sprintf("当前条件: %s", currentConditionSummary(config)),
			fmt.Sprintf("当前阈值: %s", currentThresholdSummary(config)),
		)
	}

	lines = append(lines, fmt.Sprintf("当前间隔: %d 秒", config.CheckInterval), "", "可编辑项：")
	for _, label := range labels {
		lines = append(lines, "- "+label)
	}
	lines = append(lines,
		"",
		fmt.Sprintf("直接点击下面按钮或回复项目名称即可，例如：%s", strings.Join(labels, " / ")),
		"可随时点击“取消”按钮结束当前操作。",
	)

	return strings.Join(lines, "\n")
}

func editableFieldLabels(config *models.MonitorConfig) []string {
	options := editableFieldOptions(config)
	labels := make([]string, 0, len(options))
	for _, option := range options {
		labels = append(labels, option.Label)
	}
	return labels
}

func editableFieldOptions(config *models.MonitorConfig) []editFieldOption {
	options := []editFieldOption{
		{Field: editFieldName, Label: editFieldDisplayLabel(editFieldName)},
		{Field: editFieldChain, Label: editFieldDisplayLabel(editFieldChain)},
	}
	if !isStatePresetConfig(config) || config.MonitorType != string(models.MonitorTypeState) {
		options = append(options, editFieldOption{Field: editFieldTargetAddress, Label: editFieldDisplayLabel(editFieldTargetAddress)})
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if isStatePresetConfig(config) {
			options = append(options, editFieldOption{Field: editFieldPresetArg, Label: editFieldDisplayLabel(editFieldPresetArg)})
		}
		options = append(options,
			editFieldOption{Field: editFieldMethod, Label: editFieldDisplayLabel(editFieldMethod)},
			editFieldOption{Field: editFieldReturnType, Label: editFieldDisplayLabel(editFieldReturnType)},
			editFieldOption{Field: editFieldQueryPlan, Label: editFieldDisplayLabel(editFieldQueryPlan)},
		)
		if supportsMethodCallContextEditing(config) {
			options = append(options,
				editFieldOption{Field: editFieldMethodFrom, Label: editFieldDisplayLabel(editFieldMethodFrom)},
				editFieldOption{Field: editFieldMethodValue, Label: editFieldDisplayLabel(editFieldMethodValue)},
			)
		}
		if supportsMethodParamsEditing(config) || strings.TrimSpace(config.QueryPlan) == "" {
			options = append(options, editFieldOption{Field: editFieldMethodParams, Label: editFieldDisplayLabel(editFieldMethodParams)})
		}
		options = append(options,
			editFieldOption{Field: editFieldCondition, Label: editFieldDisplayLabel(editFieldCondition)},
			editFieldOption{Field: editFieldThreshold, Label: editFieldDisplayLabel(editFieldThreshold)},
		)
	case string(models.MonitorTypeBalance):
		options = append(options,
			editFieldOption{Field: editFieldBalanceToken, Label: editFieldDisplayLabel(editFieldBalanceToken)},
			editFieldOption{Field: editFieldCondition, Label: editFieldDisplayLabel(editFieldCondition)},
			editFieldOption{Field: editFieldThreshold, Label: editFieldDisplayLabel(editFieldThreshold)},
		)
	case string(models.MonitorTypeEvent):
		options = append(options,
			editFieldOption{Field: editFieldEventSignature, Label: editFieldDisplayLabel(editFieldEventSignature)},
			editFieldOption{Field: editFieldEventTopics, Label: editFieldDisplayLabel(editFieldEventTopics)},
		)
	case string(models.MonitorTypeTransaction):
		options = append(options,
			editFieldOption{Field: editFieldTxDirection, Label: editFieldDisplayLabel(editFieldTxDirection)},
			editFieldOption{Field: editFieldTxMinValue, Label: editFieldDisplayLabel(editFieldTxMinValue)},
		)
	}

	options = append(options, editFieldOption{Field: editFieldInterval, Label: editFieldDisplayLabel(editFieldInterval)})
	return options
}

func editFieldDisplayLabel(field monitorEditField) string {
	switch field {
	case editFieldName:
		return "名称"
	case editFieldChain:
		return "链"
	case editFieldTargetAddress:
		return "目标地址"
	case editFieldPresetArg:
		return "预设参数"
	case editFieldCondition:
		return "条件"
	case editFieldThreshold:
		return "阈值"
	case editFieldInterval:
		return "间隔"
	case editFieldMethod:
		return "方法"
	case editFieldMethodParams:
		return "参数"
	case editFieldMethodFrom:
		return "调用地址"
	case editFieldMethodValue:
		return "调用金额"
	case editFieldReturnType:
		return "返回类型"
	case editFieldQueryPlan:
		return "查询方案"
	case editFieldBalanceToken:
		return "资产"
	case editFieldEventSignature:
		return "事件"
	case editFieldEventTopics:
		return "topics"
	case editFieldTxDirection:
		return "方向"
	case editFieldTxMinValue:
		return "最小金额"
	default:
		return string(field)
	}
}

func editTargetAddressPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前目标地址：%s\n%s", config.TargetAddress, targetAddressEditPrompt(config))
}

func (b *Bot) editChainPrompt(currentChainID int64) string {
	current := fmt.Sprintf("%d", currentChainID)
	if chain, ok := b.findChainByID(currentChainID); ok {
		current = fmt.Sprintf("%s (%d)", chain.Name, chain.ChainID)
	}
	return fmt.Sprintf("当前链: %s\n%s", current, b.formatChainPrompt())
}

func editStatePresetArgPrompt(config *models.MonitorConfig) string {
	if kind, ok := detectRatePresetKind(config); ok {
		current := "未识别"
		if presetArg, ok := extractRatePresetArg(config); ok {
			current = presetArg
		}
		return fmt.Sprintf("当前%s: %s\n%s", ratePresetParameterLabel(kind), current, ratePresetPrompt(kind))
	}
	if kind, ok := detectDEXPresetKind(config); ok {
		current := "未识别"
		if presetArg, ok := extractDEXPresetArg(config); ok {
			current = presetArg
		}
		return fmt.Sprintf("当前%s: %s\n%s", dexPresetParameterLabel(kind), current, dexPresetPrompt(kind))
	}
	return "当前监控不是可识别的 preset。"
}

func targetAddressEditPrompt(config *models.MonitorConfig) string {
	switch config.MonitorType {
	case string(models.MonitorTypeTransaction):
		return "请输入新的钱包 / 合约地址。"
	case string(models.MonitorTypeBalance):
		return "请输入新的钱包地址。"
	case string(models.MonitorTypeState):
		return "请输入新的合约地址。"
	default:
		return "请输入新的合约地址。"
	}
}

func editConditionPrompt(base string, config *models.MonitorConfig) string {
	return fmt.Sprintf("当前条件: %s\n%s", currentConditionSummary(config), base)
}

func editThresholdPrompt(config *models.MonitorConfig, condition models.ThresholdCondition) string {
	return fmt.Sprintf("当前条件: %s\n当前阈值: %s\n%s", currentConditionSummary(config), currentThresholdSummary(config), thresholdPrompt(config, condition))
}

func editMethodPrompt(config *models.MonitorConfig) string {
	current := zeroIfEmpty(config.MethodSignature)
	if strings.TrimSpace(config.QueryPlan) != "" {
		current = "当前为 query_plan 监控，输入普通方法后会切换为单方法查询"
	}
	return fmt.Sprintf("当前方法: %s\n请输入新的方法签名，例如 totalSupply()、balanceOf(address)、owner()。\n如需切换为高级多步查询，请回复 advanced。", current)
}

func editMethodParamsPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前参数: %s\n请输入新的方法参数 JSON 数组；无参数请回复 []。示例：[42] 或 [\"0xabc...\"]", currentMethodParamsSummary(config))
}

func editMethodFromPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前调用地址: %s\n请输入 eth_call 使用的 from 地址；不指定请回复 skip。", currentMethodFromSummary(config))
}

func editMethodValuePrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前调用金额: %s\n请输入 eth_call 使用的 msg.value（Wei）；不指定请回复 skip。", currentMethodValueSummary(config))
}

func editReturnTypePrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前返回类型: %s\n请输入新的返回值类型，例如 uint256、string、bool、address。写方法如无返回值，请填 bool，用于监控模拟执行是否成功。", zeroIfEmpty(config.ReturnType))
}

func editQueryPlanPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前查询方案: %s\n%s", currentQueryPlanSummary(config), advancedQueryPlanPrompt())
}

func editBalanceTokenPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前资产: %s\n请输入新的代币合约地址；如果要监控原生币余额，可点击“原生币”按钮或回复 native。", currentBalanceAssetSummary(config))
}

func editEventSignaturePrompt(config *models.MonitorConfig, base string) string {
	return fmt.Sprintf("当前事件: %s\n%s", zeroIfEmpty(config.EventSignature), base)
}

func editEventTopicsPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前 topics: %s\n如需 topic 过滤，请输入 JSON 数组；跳过请回复 []。示例：[\"0x000...\"]", currentEventTopicsSummary(config))
}

func editTxDirectionPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前方向: %s\n%s", zeroIfEmpty(string(config.TxDirection)), txDirectionPrompt())
}

func txDirectionPrompt() string {
	return "请选择交易方向，可点击按钮或输入：in / out / both。"
}

func morphoModeLabel(kind ratePresetKind) string {
	switch kind {
	case ratePresetMorphoSupply:
		return "Supply / Earn"
	default:
		return "Borrow"
	}
}

func conditionButtonLabel(condition models.ThresholdCondition) string {
	switch condition {
	case models.ThresholdAbove:
		return "高于"
	case models.ThresholdBelow:
		return "低于"
	case models.ThresholdChange:
		return "变化"
	case models.ThresholdEquals:
		return "等于"
	case models.ThresholdNotEquals:
		return "不等于"
	case models.ThresholdContains:
		return "包含"
	default:
		return string(condition)
	}
}

func txDirectionButtonLabel(direction models.TxDirection) string {
	switch direction {
	case models.TxDirectionIn:
		return "转入"
	case models.TxDirectionOut:
		return "转出"
	case models.TxDirectionBoth:
		return "双向"
	default:
		return string(direction)
	}
}

func editTxMinValuePrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前最小金额: %s Wei\n请输入新的最小交易金额（Wei），不限制请回复 0。", zeroIfEmpty(config.MinValue))
}

func currentMethodParamsSummary(config *models.MonitorConfig) string {
	if len(config.MethodParams) == 0 {
		return "[]"
	}
	data, err := json.Marshal(config.MethodParams)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func currentMethodFromSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.MethodFrom) == "" {
		return "未设置"
	}
	return config.MethodFrom
}

func currentMethodValueSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.MethodValue) == "" {
		return "未设置"
	}
	return config.MethodValue + " Wei"
}

func currentQueryPlanSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.QueryPlan) == "" {
		return "未设置"
	}
	label := config.QueryPlanSummaryLabel()
	if label == "advanced multi-call" {
		return "advanced multi-call"
	}
	return label
}

func currentBalanceAssetSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.TokenAddress) == "" {
		return "原生币"
	}
	return config.TokenAddress
}

func currentEventTopicsSummary(config *models.MonitorConfig) string {
	if len(config.EventTopics) == 0 {
		return "[]"
	}
	data, err := json.Marshal(config.EventTopics)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func currentConditionSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.ThresholdCondition) == "" {
		return "未设置"
	}
	return monitorConditionSummary(config)
}

func currentThresholdSummary(config *models.MonitorConfig) string {
	if strings.TrimSpace(config.ThresholdCondition) == "" {
		return "未设置"
	}
	if config.ThresholdCondition == string(models.ThresholdNotEquals) {
		return "无需阈值"
	}
	if value := conditionTargetValue(config); strings.TrimSpace(value) != "" {
		return value
	}
	return "未设置"
}

func clearConditionTargets(config *models.MonitorConfig) {
	config.BalanceThreshold = ""
	config.ExpectedValue = ""
}

func conditionTargetValue(config *models.MonitorConfig) string {
	condition := strings.TrimSpace(config.ThresholdCondition)
	if condition == "" {
		return ""
	}
	if condition == string(models.ThresholdNotEquals) {
		return ""
	}
	if condition == string(models.ThresholdContains) {
		return config.ExpectedValue
	}
	if condition == string(models.ThresholdEquals) {
		if isNumericType(conditionReturnType(config)) && config.MonitorType != string(models.MonitorTypeState) {
			return config.BalanceThreshold
		}
		if isNumericType(conditionReturnType(config)) && config.MonitorType == string(models.MonitorTypeState) {
			return config.ExpectedValue
		}
		return config.ExpectedValue
	}
	return config.BalanceThreshold
}

func cloneMonitorConfig(src *models.MonitorConfig) *models.MonitorConfig {
	if src == nil {
		return nil
	}
	clone := *src
	if src.EventTopics != nil {
		clone.EventTopics = append([]string(nil), src.EventTopics...)
	}
	if src.MethodParams != nil {
		clone.MethodParams = append([]interface{}(nil), src.MethodParams...)
	}
	if src.LastQueryAt != nil {
		timestamp := *src.LastQueryAt
		clone.LastQueryAt = &timestamp
	}
	return &clone
}

func (b *Bot) updateEditedMonitor(config *models.MonitorConfig, original *models.MonitorConfig) error {
	previous := cloneMonitorConfig(original)
	if previous == nil {
		return fmt.Errorf("原始监控配置不存在")
	}

	hadRuntime := false
	if b.monitorMgr != nil {
		if _, exists := b.monitorMgr.GetMonitor(config.ID); exists {
			hadRuntime = true
			if err := b.monitorMgr.RemoveMonitor(config.ID); err != nil {
				return fmt.Errorf("停止旧监控失败: %w", err)
			}
		}
	}

	if err := b.storage.UpdateMonitorConfig(config); err != nil {
		if hadRuntime && previous.IsActive && b.monitorMgr != nil {
			_ = b.monitorMgr.AddMonitor(cloneMonitorConfig(previous))
		}
		return fmt.Errorf("更新监控失败: %w", err)
	}

	if config.IsActive && b.monitorMgr != nil {
		if err := b.monitorMgr.AddMonitor(config); err != nil {
			_ = b.storage.UpdateMonitorConfig(previous)
			if hadRuntime && previous.IsActive {
				_ = b.monitorMgr.AddMonitor(cloneMonitorConfig(previous))
			}
			return fmt.Errorf("重载监控失败: %w", err)
		}
	}

	return nil
}

func formatEditSummary(config *models.MonitorConfig, chain *models.Chain) string {
	lines := []string{
		"✅ 监控更新成功",
		"",
		fmt.Sprintf("ID: %d", config.ID),
		fmt.Sprintf("名称: %s", config.Name),
		fmt.Sprintf("类型: %s", monitorTypeLabel(config.MonitorType)),
		fmt.Sprintf("链: %s (%d)", chain.Name, chain.ChainID),
		fmt.Sprintf("目标: %s", config.TargetAddress),
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("查询方案: %s", queryPlanSummaryLabel(config)))
		} else {
			lines = append(lines, fmt.Sprintf("方法: %s", config.MethodSignature))
			if strings.TrimSpace(config.MethodFrom) != "" {
				lines = append(lines, fmt.Sprintf("调用地址: %s", config.MethodFrom))
			}
			if strings.TrimSpace(config.MethodValue) != "" {
				lines = append(lines, fmt.Sprintf("调用金额: %s Wei", config.MethodValue))
			}
		}
		lines = append(lines, fmt.Sprintf("返回类型: %s", config.ReturnType))
	case string(models.MonitorTypeBalance):
		if config.TokenAddress == "" {
			lines = append(lines, "资产: 原生币")
		} else {
			lines = append(lines, fmt.Sprintf("代币: %s", config.TokenAddress))
		}
	case string(models.MonitorTypeEvent):
		lines = append(lines, fmt.Sprintf("事件: %s", config.EventSignature))
		if len(config.EventTopics) > 0 {
			lines = append(lines, fmt.Sprintf("topics: %s", currentEventTopicsSummary(config)))
		}
	case string(models.MonitorTypeTransaction):
		lines = append(lines,
			fmt.Sprintf("方向: %s", config.TxDirection),
			fmt.Sprintf("最小金额: %s Wei", zeroIfEmpty(config.MinValue)),
		)
	}

	if config.ThresholdCondition != "" {
		lines = append(lines, fmt.Sprintf("条件: %s", monitorConditionSummary(config)))
	}
	lines = append(lines, fmt.Sprintf("检查间隔: %d 秒", config.CheckInterval))

	return strings.Join(lines, "\n")
}

func formatCreationSummary(config *models.MonitorConfig, chain *models.Chain) string {
	lines := []string{
		"✅ 监控创建成功",
		"",
		fmt.Sprintf("ID: %d", config.ID),
		fmt.Sprintf("名称: %s", config.Name),
		fmt.Sprintf("类型: %s", monitorTypeLabel(config.MonitorType)),
		fmt.Sprintf("链: %s (%d)", chain.Name, chain.ChainID),
		fmt.Sprintf("目标: %s", config.TargetAddress),
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("查询方案: %s", queryPlanSummaryLabel(config)))
		} else {
			lines = append(lines, fmt.Sprintf("方法: %s", config.MethodSignature))
			if strings.TrimSpace(config.MethodFrom) != "" {
				lines = append(lines, fmt.Sprintf("调用地址: %s", config.MethodFrom))
			}
			if strings.TrimSpace(config.MethodValue) != "" {
				lines = append(lines, fmt.Sprintf("调用金额: %s Wei", config.MethodValue))
			}
		}
		lines = append(lines, fmt.Sprintf("返回类型: %s", config.ReturnType))
	case string(models.MonitorTypeBalance):
		if config.TokenAddress == "" {
			lines = append(lines, fmt.Sprintf("资产: %s", chain.Symbol))
		} else {
			lines = append(lines, fmt.Sprintf("代币: %s", config.TokenAddress))
		}
	case string(models.MonitorTypeEvent):
		lines = append(lines, fmt.Sprintf("事件: %s", config.EventSignature))
	case string(models.MonitorTypeTransaction):
		lines = append(lines, fmt.Sprintf("方向: %s", config.TxDirection))
	}

	if config.ThresholdCondition != "" {
		lines = append(lines, fmt.Sprintf("条件: %s", monitorConditionSummary(config)))
	}
	if config.MonitorType == string(models.MonitorTypeTransaction) {
		lines = append(lines, fmt.Sprintf("最小金额: %s Wei", zeroIfEmpty(config.MinValue)))
	}
	lines = append(lines, fmt.Sprintf("检查间隔: %d 秒", config.CheckInterval))

	return strings.Join(lines, "\n")
}

func queryPlanSummaryLabel(config *models.MonitorConfig) string {
	return config.QueryPlanSummaryLabel()
}

func monitorTypeLabel(monitorType string) string {
	switch monitorType {
	case string(models.MonitorTypeState):
		return "状态"
	case string(models.MonitorTypeBalance):
		return "余额"
	case string(models.MonitorTypeEvent):
		return "事件"
	case string(models.MonitorTypeTransaction):
		return "交易"
	default:
		return monitorType
	}
}

func monitorConditionSummary(config *models.MonitorConfig) string {
	switch config.ThresholdCondition {
	case string(models.ThresholdNotEquals):
		return "not_equals"
	case string(models.ThresholdEquals), string(models.ThresholdContains):
		value := conditionTargetValue(config)
		if strings.TrimSpace(value) == "" {
			return config.ThresholdCondition
		}
		return fmt.Sprintf("%s %s", config.ThresholdCondition, value)
	default:
		if config.BalanceThreshold == "" {
			return config.ThresholdCondition
		}
		return fmt.Sprintf("%s %s", config.ThresholdCondition, config.BalanceThreshold)
	}
}

func zeroIfEmpty(value string) string {
	if strings.TrimSpace(value) == "" {
		return "0"
	}
	return value
}
