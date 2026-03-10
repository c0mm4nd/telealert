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
	editFieldReturnType     monitorEditField = "return_type"
	editFieldQueryPlan      monitorEditField = "query_plan"
	editFieldBalanceToken   monitorEditField = "balance_token"
	editFieldEventSignature monitorEditField = "event_signature"
	editFieldEventTopics    monitorEditField = "event_topics"
	editFieldTxDirection    monitorEditField = "tx_direction"
	editFieldTxMinValue     monitorEditField = "tx_min_value"
)

type monitorWizardSession struct {
	TelegramID int64
	ChatID     int64
	Mode       monitorWizardMode
	Step       monitorWizardStep
	PresetKind ratePresetKind
	EditField  monitorEditField
	Draft      *models.MonitorConfig
	Original   *models.MonitorConfig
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

	b.sendMessage(chatID, `🛠️ 开始创建监控

请选择监控类型：
- 状态（支持利率 preset）
- 余额
- 事件
- 交易

直接回复类型名称即可。
如果要创建利率 preset，请先回复“状态”，后续在“合约地址”步骤输入 morpho（再选 borrow/supply） / morpho_borrow / morpho_supply(morpho_earn) / aave_supply / aave_borrow / euler_supply / euler_borrow / silo_supply / silo_borrow。
发送 /cancel 可随时取消。`)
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

	b.sendMessage(chatID, editFieldPrompt(draft))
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
		b.sendMessage(message.Chat.ID, "请输入有效内容，或发送 /cancel 取消当前操作。")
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
			b.sendMessage(session.ChatID, "请输入 状态 / 余额 / 事件 / 交易 之一。")
			return nil
		}
		session.Draft.MonitorType = string(monitorType)
		session.Step = stepChain
		b.sendMessage(session.ChatID, b.formatChainPrompt())
		return nil

	case stepChain:
		chain, ok := b.findChain(input)
		if !ok {
			if session.Mode == wizardModeEdit && session.EditField == editFieldChain {
				b.sendMessage(session.ChatID, b.editChainPrompt(session.Draft.ChainID))
			} else {
				b.sendMessage(session.ChatID, "未找到对应链，请回复链名称、符号或 chain ID。")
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
			b.sendMessage(session.ChatID, editFieldPrompt(session.Draft))
			return nil
		}
		session.EditField = field
		switch field {
		case editFieldName:
			session.Step = stepEditName
			b.sendMessage(session.ChatID, fmt.Sprintf("当前名称：%s\n请输入新的监控名称。", zeroIfEmpty(session.Draft.Name)))
		case editFieldChain:
			session.Step = stepChain
			b.sendMessage(session.ChatID, b.editChainPrompt(session.Draft.ChainID))
		case editFieldTargetAddress:
			session.Step = stepTargetAddress
			b.sendMessage(session.ChatID, editTargetAddressPrompt(session.Draft))
		case editFieldPresetArg:
			presetKind, ok := detectRatePresetKind(session.Draft)
			if !ok {
				b.sendMessage(session.ChatID, "当前监控不是可识别的 preset。")
				return nil
			}
			session.PresetKind = presetKind
			session.Step = stepProtocolPresetArg
			if isMorphoPresetKind(presetKind) {
				session.Step = stepMorphoMarketID
			}
			b.sendMessage(session.ChatID, editPresetArgPrompt(session.Draft, presetKind))
		case editFieldCondition:
			session.Step = stepCondition
			b.sendMessage(session.ChatID, editConditionPrompt(b.buildConditionPrompt(session.Draft), session.Draft))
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
		case editFieldReturnType:
			session.Step = stepStateReturnType
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		case editFieldQueryPlan:
			session.Draft.MethodSignature = ""
			session.Draft.MethodABI = ""
			session.Draft.MethodParams = nil
			session.Step = stepStateQueryPlan
			b.sendMessage(session.ChatID, editQueryPlanPrompt(session.Draft))
		case editFieldBalanceToken:
			session.Step = stepBalanceToken
			b.sendMessage(session.ChatID, editBalanceTokenPrompt(session.Draft))
		case editFieldEventSignature:
			session.Step = stepEventSignature
			b.sendMessage(session.ChatID, editEventSignaturePrompt(session.Draft, b.eventSignaturePrompt()))
		case editFieldEventTopics:
			session.Step = stepEventTopics
			b.sendMessage(session.ChatID, editEventTopicsPrompt(session.Draft))
		case editFieldTxDirection:
			session.Step = stepTxDirection
			b.sendMessage(session.ChatID, editTxDirectionPrompt(session.Draft))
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
		if session.Mode != wizardModeEdit && session.Draft.MonitorType == string(models.MonitorTypeState) {
			if presetKind, ok := parseRatePresetKind(input); ok {
				session.PresetKind = presetKind
				session.Draft.MethodSignature = ratePresetMethodSignature(presetKind)
				session.Draft.MethodABI = ""
				session.Draft.MethodParams = nil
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
						b.sendMessage(session.ChatID, morphoModePrompt())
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
			}
			return b.finishWizard(session)
		}

		switch session.Draft.MonitorType {
		case string(models.MonitorTypeState):
			session.Step = stepStateMethod
			b.sendMessage(session.ChatID, "请输入方法签名，例如 totalSupply()、balanceOf(address)、owner()。\n如需高级多步查询，请回复 advanced。")
		case string(models.MonitorTypeBalance):
			session.Step = stepBalanceToken
			b.sendMessage(session.ChatID, "请输入代币合约地址；如果要监控原生币余额，请回复 native。")
		case string(models.MonitorTypeEvent):
			session.Step = stepEventSignature
			b.sendMessage(session.ChatID, b.eventSignaturePrompt())
		case string(models.MonitorTypeTransaction):
			session.Step = stepTxDirection
			b.sendMessage(session.ChatID, "请输入交易方向：in / out / both。")
		}
		return nil

	case stepMorphoMode:
		presetKind, ok := parseMorphoPresetMode(input)
		if !ok {
			b.sendMessage(session.ChatID, "请输入 borrow / supply（或 earn）。")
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
		b.sendMessage(session.ChatID, successMessage+b.buildConditionPrompt(session.Draft))
		return nil

	case stepProtocolPresetArg:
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
		if strings.TrimSpace(session.Draft.Name) == "" {
			session.Draft.Name = ratePresetDefaultName(session.PresetKind, targetAddress)
		}
		successMessage := ratePresetSuccessMessage(session.PresetKind)
		session.PresetKind = ""
		if session.Mode == wizardModeEdit && session.EditField == editFieldPresetArg {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendMessage(session.ChatID, successMessage+b.buildConditionPrompt(session.Draft))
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
		session.Step = stepStateReturnType
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "请输入最终结果的返回值类型，例如 uint256、string、bool、address。")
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
		session.Step = stepStateReturnType
		if session.Mode == wizardModeEdit {
			b.sendMessage(session.ChatID, editReturnTypePrompt(session.Draft))
		} else {
			b.sendMessage(session.ChatID, "请输入返回值类型，例如 uint256、string、bool、address。")
		}
		return nil

	case stepStateReturnType:
		returnType := strings.TrimSpace(input)
		if returnType == "" {
			b.sendMessage(session.ChatID, "返回值类型不能为空。")
			return nil
		}
		session.Draft.ReturnType = returnType
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendMessage(session.ChatID, b.buildConditionPrompt(session.Draft))
		return nil

	case stepBalanceToken:
		if isNativeBalance(input) {
			session.Draft.TokenAddress = ""
		} else {
			tokenAddress := utils.NormalizeAddress(input)
			if tokenAddress == "" {
				b.sendMessage(session.ChatID, "代币合约地址格式不正确，请重新输入。")
				return nil
			}
			session.Draft.TokenAddress = tokenAddress
		}
		if session.Mode == wizardModeEdit {
			return b.finishWizard(session)
		}
		session.Step = stepCondition
		b.sendMessage(session.ChatID, b.buildConditionPrompt(session.Draft))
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
			b.sendMessage(session.ChatID, "请输入 in / out / both。")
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
			b.sendMessage(session.ChatID, prompt)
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
		methodABI, err := contract.BuildReadOnlyMethodABI(config.MethodSignature, config.ReturnType)
		if err != nil {
			return fmt.Errorf("生成方法 ABI 失败: %w", err)
		}
		config.MethodABI = methodABI
	}

	if session.Mode == wizardModeEdit {
		if err := b.updateEditedMonitor(config, session.Original); err != nil {
			return err
		}
		b.clearSession(session.TelegramID)
		b.sendMessage(session.ChatID, formatEditSummary(config, chain))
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
	b.sendMessage(session.ChatID, formatCreationSummary(config, chain))
	return nil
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
	lines = append(lines, "请选择区块链，回复链名称、符号或 chain ID：")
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
	case string(models.MonitorTypeTransaction), string(models.MonitorTypeBalance):
		return "请输入要监控的钱包地址。"
	case string(models.MonitorTypeState):
		return "请输入要监控的合约地址；如需利率 preset，可直接回复 morpho（再选 borrow/supply） / morpho_borrow / morpho_supply(morpho_earn) / aave_supply / aave_borrow / euler_supply / euler_borrow / silo_supply / silo_borrow。"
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
	return "请选择 Morpho 利率类型：borrow / supply（或 earn）。"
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
	return fmt.Sprintf("请输入监控条件：%s", strings.Join(conditions, " / "))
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
		_, ok := detectRatePresetKind(config)
		return editFieldPresetArg, ok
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
	case "return", "return_type", "返回", "返回类型":
		return editFieldReturnType, config.MonitorType == string(models.MonitorTypeState)
	case "query_plan", "query plan", "查询方案", "高级查询":
		return editFieldQueryPlan, config.MonitorType == string(models.MonitorTypeState)
	case "asset", "token", "资产", "代币":
		return editFieldBalanceToken, config.MonitorType == string(models.MonitorTypeBalance)
	case "event", "事件", "事件签名", "event_signature":
		return editFieldEventSignature, config.MonitorType == string(models.MonitorTypeEvent)
	case "topic", "topics", "事件topics", "过滤器":
		return editFieldEventTopics, config.MonitorType == string(models.MonitorTypeEvent)
	case "direction", "方向":
		return editFieldTxDirection, config.MonitorType == string(models.MonitorTypeTransaction)
	case "min_value", "最小金额", "金额":
		return editFieldTxMinValue, config.MonitorType == string(models.MonitorTypeTransaction)
	default:
		return "", false
	}
}

func isRatePresetConfig(config *models.MonitorConfig) bool {
	_, ok := detectRatePresetKind(config)
	return ok
}

func supportsConditionEditing(config *models.MonitorConfig) bool {
	return config.MonitorType == string(models.MonitorTypeState) || config.MonitorType == string(models.MonitorTypeBalance)
}

func supportsMethodParamsEditing(config *models.MonitorConfig) bool {
	return config.MonitorType == string(models.MonitorTypeState) && strings.TrimSpace(config.QueryPlan) == "" && strings.TrimSpace(config.MethodSignature) != "" && !isRatePresetConfig(config)
}

func editFieldPrompt(config *models.MonitorConfig) string {
	labels := editableFieldLabels(config)
	lines := []string{
		fmt.Sprintf("✏️ 开始编辑监控 #%d", config.ID),
		"",
		fmt.Sprintf("名称: %s", config.Name),
		fmt.Sprintf("当前链 ID: %d", config.ChainID),
	}
	if !isRatePresetConfig(config) || config.MonitorType != string(models.MonitorTypeState) {
		lines = append(lines, fmt.Sprintf("目标: %s", config.TargetAddress))
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if presetKind, ok := detectRatePresetKind(config); ok {
			if presetArg, ok := extractRatePresetArg(config); ok {
				lines = append(lines, fmt.Sprintf("当前%s: %s", ratePresetParameterLabel(presetKind), presetArg))
			}
		}
		if strings.TrimSpace(config.QueryPlan) != "" {
			lines = append(lines, fmt.Sprintf("当前查询方案: %s", config.QueryPlanSummaryLabel()))
		} else {
			lines = append(lines,
				fmt.Sprintf("当前方法: %s", zeroIfEmpty(config.MethodSignature)),
				fmt.Sprintf("当前参数: %s", currentMethodParamsSummary(config)),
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
		fmt.Sprintf("直接回复项目名称即可，例如：%s", strings.Join(labels, " / ")),
		"发送 /cancel 可随时取消。",
	)

	return strings.Join(lines, "\n")
}

func editableFieldLabels(config *models.MonitorConfig) []string {
	labels := []string{"名称", "链"}
	if !isRatePresetConfig(config) || config.MonitorType != string(models.MonitorTypeState) {
		labels = append(labels, "目标地址")
	}

	switch config.MonitorType {
	case string(models.MonitorTypeState):
		if isRatePresetConfig(config) {
			labels = append(labels, "预设参数")
		}
		labels = append(labels, "方法", "返回类型", "查询方案")
		if supportsMethodParamsEditing(config) || strings.TrimSpace(config.QueryPlan) == "" {
			labels = append(labels, "参数")
		}
		labels = append(labels, "条件", "阈值")
	case string(models.MonitorTypeBalance):
		labels = append(labels, "资产", "条件", "阈值")
	case string(models.MonitorTypeEvent):
		labels = append(labels, "事件", "topics")
	case string(models.MonitorTypeTransaction):
		labels = append(labels, "方向", "最小金额")
	}

	labels = append(labels, "间隔")
	return labels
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

func editPresetArgPrompt(config *models.MonitorConfig, kind ratePresetKind) string {
	current := "未识别"
	if presetArg, ok := extractRatePresetArg(config); ok {
		current = presetArg
	}
	return fmt.Sprintf("当前%s: %s\n%s", ratePresetParameterLabel(kind), current, ratePresetPrompt(kind))
}

func targetAddressEditPrompt(config *models.MonitorConfig) string {
	switch config.MonitorType {
	case string(models.MonitorTypeTransaction), string(models.MonitorTypeBalance):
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

func editReturnTypePrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前返回类型: %s\n请输入新的返回值类型，例如 uint256、string、bool、address。", zeroIfEmpty(config.ReturnType))
}

func editQueryPlanPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前查询方案: %s\n%s", currentQueryPlanSummary(config), advancedQueryPlanPrompt())
}

func editBalanceTokenPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前资产: %s\n请输入新的代币合约地址；如果要监控原生币余额，请回复 native。", currentBalanceAssetSummary(config))
}

func editEventSignaturePrompt(config *models.MonitorConfig, base string) string {
	return fmt.Sprintf("当前事件: %s\n%s", zeroIfEmpty(config.EventSignature), base)
}

func editEventTopicsPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前 topics: %s\n如需 topic 过滤，请输入 JSON 数组；跳过请回复 []。示例：[\"0x000...\"]", currentEventTopicsSummary(config))
}

func editTxDirectionPrompt(config *models.MonitorConfig) string {
	return fmt.Sprintf("当前方向: %s\n请输入新的交易方向：in / out / both。", zeroIfEmpty(string(config.TxDirection)))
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
	lines = append(lines,
		fmt.Sprintf("检查间隔: %d 秒", config.CheckInterval),
		fmt.Sprintf("详情: /monitor %d", config.ID),
	)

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
