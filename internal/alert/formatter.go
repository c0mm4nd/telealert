package alert

import (
	"fmt"
	"strings"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/pkg/utils"
)

// FormatAlert formats an alert message for Telegram
func FormatAlert(alert *models.Alert, config *models.MonitorConfig, chain *models.Chain) string {
	var msg strings.Builder

	// Header with emoji
	emoji := getEmojiForAlertType(alert.AlertType)
	msg.WriteString(fmt.Sprintf("%s %s\n\n", emoji, alert.Title))

	// Monitor info
	msg.WriteString(fmt.Sprintf("监控名称: %s\n", config.Name))
	msg.WriteString(fmt.Sprintf("链: %s\n", chain.Name))

	// Type-specific formatting
	switch alert.AlertType {
	case "event":
		msg.WriteString(formatEventAlert(alert, config, chain))
	case "balance", "state":
		msg.WriteString(formatStateAlert(alert, config, chain))
	case "transaction":
		msg.WriteString(formatTransactionAlert(alert, config, chain))
	}

	// Block and time info
	if alert.BlockNumber > 0 {
		msg.WriteString(fmt.Sprintf("\n区块: #%d\n", alert.BlockNumber))
	}
	if alert.TransactionHash != "" {
		shortHash := utils.ShortenAddress(alert.TransactionHash)
		msg.WriteString(fmt.Sprintf("交易: %s\n", shortHash))
	}
	msg.WriteString(fmt.Sprintf("时间: %s\n", alert.CreatedAt.UTC().Format("2006-01-02 15:04:05 UTC")))

	// Explorer link
	if chain.ExplorerURL != "" {
		if alert.TransactionHash != "" {
			msg.WriteString(fmt.Sprintf("\n🔗 浏览器: %s/tx/%s\n", chain.ExplorerURL, alert.TransactionHash))
		} else {
			msg.WriteString(fmt.Sprintf("\n🔗 浏览器: %s/address/%s\n", chain.ExplorerURL, config.TargetAddress))
		}
	}

	return msg.String()
}

// formatEventAlert formats an event alert
func formatEventAlert(alert *models.Alert, config *models.MonitorConfig, chain *models.Chain) string {
	var msg strings.Builder

	shortAddr := utils.ShortenAddress(config.TargetAddress)
	msg.WriteString(fmt.Sprintf("合约: %s\n", shortAddr))
	msg.WriteString(fmt.Sprintf("事件: %s\n", config.EventSignature))

	if alert.EventData != "" {
		msg.WriteString(fmt.Sprintf("\n事件数据:\n%s\n", alert.EventData))
	}

	return msg.String()
}

// formatStateAlert formats a state/balance alert
func formatStateAlert(alert *models.Alert, config *models.MonitorConfig, chain *models.Chain) string {
	var msg strings.Builder

	shortAddr := utils.ShortenAddress(config.TargetAddress)
	if alert.AlertType == "balance" {
		msg.WriteString(fmt.Sprintf("地址: %s\n", shortAddr))
		if config.TokenAddress != "" {
			msg.WriteString(fmt.Sprintf("代币: %s\n", utils.ShortenAddress(config.TokenAddress)))
		} else {
			msg.WriteString(fmt.Sprintf("资产: %s\n", chain.Symbol))
		}
	} else {
		msg.WriteString(fmt.Sprintf("合约: %s\n", shortAddr))
	}

	// Show method info for state monitoring
	if config.QueryPlan != "" {
		msg.WriteString(fmt.Sprintf("查询方案: %s\n", config.QueryPlanSummaryLabel()))
		if config.ReturnType != "" {
			msg.WriteString(fmt.Sprintf("返回类型: %s\n", config.ReturnType))
		}
	} else if config.MethodSignature != "" {
		msg.WriteString(fmt.Sprintf("方法: %s\n", config.MethodSignature))
		if config.MethodFrom != "" {
			msg.WriteString(fmt.Sprintf("调用地址: %s\n", utils.ShortenAddress(config.MethodFrom)))
		}
		if config.MethodValue != "" {
			msg.WriteString(fmt.Sprintf("调用金额: %s Wei\n", config.MethodValue))
		}
		if config.ReturnType != "" {
			msg.WriteString(fmt.Sprintf("返回类型: %s\n", config.ReturnType))
		}
	}

	// Show detailed message
	msg.WriteString(fmt.Sprintf("\n%s\n", alert.Message))

	return msg.String()
}

// formatTransactionAlert formats a transaction alert
func formatTransactionAlert(alert *models.Alert, config *models.MonitorConfig, chain *models.Chain) string {
	var msg strings.Builder

	msg.WriteString(fmt.Sprintf("地址: %s\n", utils.ShortenAddress(config.TargetAddress)))
	msg.WriteString(fmt.Sprintf("方向: %s\n", getDirectionText(string(config.TxDirection))))

	msg.WriteString(fmt.Sprintf("\n%s\n", alert.Message))

	return msg.String()
}

// getEmojiForAlertType returns an emoji for the alert type
func getEmojiForAlertType(alertType string) string {
	switch alertType {
	case "event":
		return "📊"
	case "balance":
		return "💰"
	case "state":
		return "📈"
	case "transaction":
		return "💸"
	default:
		return "🔔"
	}
}

// getDirectionText returns human-readable transaction direction
func getDirectionText(direction string) string {
	switch direction {
	case "in":
		return "接收"
	case "out":
		return "发送"
	case "both":
		return "双向"
	default:
		return direction
	}
}

// FormatStateChange formats a state change message
func FormatStateChange(oldValue, newValue string, returnType string) string {
	var msg strings.Builder

	msg.WriteString("变化:\n")
	msg.WriteString(fmt.Sprintf("  之前: %s\n", formatValue(oldValue, returnType)))
	msg.WriteString(fmt.Sprintf("  现在: %s\n", formatValue(newValue, returnType)))

	// Calculate change for numeric values
	if strings.HasPrefix(returnType, "uint") || strings.HasPrefix(returnType, "int") {
		// Try to calculate percentage change
		// This is simplified - full implementation would use big.Int
		msg.WriteString(fmt.Sprintf("  变化: %s\n", "计算中..."))
	}

	return msg.String()
}

// formatValue formats a value based on its type
func formatValue(value string, returnType string) string {
	if value == "" {
		return "未知"
	}

	// Add formatting based on type
	switch {
	case strings.HasPrefix(returnType, "uint") || strings.HasPrefix(returnType, "int"):
		// Add commas for readability
		return utils.AddCommas(value)
	case returnType == "address":
		return utils.ShortenAddress(value)
	case returnType == "bool":
		if value == "true" {
			return "是"
		}
		return "否"
	default:
		// Truncate long strings
		if len(value) > 100 {
			return value[:100] + "..."
		}
		return value
	}
}
