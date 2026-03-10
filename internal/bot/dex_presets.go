package bot

import (
	"fmt"
	"strings"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/c0mm4nd/telealert/pkg/utils"
)

type dexPresetKind string

const (
	dexPresetUniswapPrice  dexPresetKind = "uniswap_price"
	dexPresetPancakePrice  dexPresetKind = "pancake_price"
	dexPresetCurvePrice    dexPresetKind = "curve_price"
	dexPresetFluidPrice    dexPresetKind = "fluid_price"
	dexPresetBalancerPrice dexPresetKind = "balancer_price"

	dexPresetUniswapTx  dexPresetKind = "uniswap_tx"
	dexPresetPancakeTx  dexPresetKind = "pancake_tx"
	dexPresetCurveTx    dexPresetKind = "curve_tx"
	dexPresetFluidTx    dexPresetKind = "fluid_tx"
	dexPresetBalancerTx dexPresetKind = "balancer_tx"
)

func parseDEXPresetKind(monitorType string, input string) (dexPresetKind, bool) {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")

	switch monitorType {
	case string(models.MonitorTypeState):
		switch normalized {
		case "uniswap", "uni", "uniswap_price", "uniswap_pool", "uniswap_pool_price", "uniswap价格", "uniswap_价格":
			return dexPresetUniswapPrice, true
		case "pancake", "pcs", "pancake_price", "pancake_pool", "pancake_pool_price", "pancake价格", "pancake_价格":
			return dexPresetPancakePrice, true
		case "curve", "curve_price", "curve_pool", "curve_pool_price", "curve价格", "curve_价格":
			return dexPresetCurvePrice, true
		case "fluid", "fluid_price", "fluid_pool", "fluid_pool_price", "fluid价格", "fluid_价格":
			return dexPresetFluidPrice, true
		case "balancer", "balancer_price", "balancer_pool", "balancer_pool_price", "balancer价格", "balancer_价格":
			return dexPresetBalancerPrice, true
		}
	case string(models.MonitorTypeTransaction):
		switch normalized {
		case "uniswap_tx", "uniswap_trade", "uniswap_swap", "uni_tx", "uniswap交易", "uniswap_交易":
			return dexPresetUniswapTx, true
		case "pancake_tx", "pancake_trade", "pancake_swap", "pcs_tx", "pancake交易", "pancake_交易":
			return dexPresetPancakeTx, true
		case "curve_tx", "curve_trade", "curve_swap", "curve交易", "curve_交易":
			return dexPresetCurveTx, true
		case "fluid_tx", "fluid_trade", "fluid_swap", "fluid交易", "fluid_交易":
			return dexPresetFluidTx, true
		case "balancer_tx", "balancer_trade", "balancer_swap", "balancer交易", "balancer_交易":
			return dexPresetBalancerTx, true
		}
	}

	return "", false
}

func detectDEXPresetKind(config *models.MonitorConfig) (dexPresetKind, bool) {
	if config == nil || strings.TrimSpace(config.QueryPlan) == "" {
		return "", false
	}

	switch strings.TrimSpace(config.MethodSignature) {
	case dexPresetMethodSignature(dexPresetUniswapPrice):
		return dexPresetUniswapPrice, true
	case dexPresetMethodSignature(dexPresetPancakePrice):
		return dexPresetPancakePrice, true
	case dexPresetMethodSignature(dexPresetCurvePrice):
		return dexPresetCurvePrice, true
	case dexPresetMethodSignature(dexPresetFluidPrice):
		return dexPresetFluidPrice, true
	case dexPresetMethodSignature(dexPresetBalancerPrice):
		return dexPresetBalancerPrice, true
	default:
		return "", false
	}
}

func isDEXPricePresetKind(kind dexPresetKind) bool {
	switch kind {
	case dexPresetUniswapPrice, dexPresetPancakePrice, dexPresetCurvePrice, dexPresetFluidPrice, dexPresetBalancerPrice:
		return true
	default:
		return false
	}
}

func isDEXTxPresetKind(kind dexPresetKind) bool {
	switch kind {
	case dexPresetUniswapTx, dexPresetPancakeTx, dexPresetCurveTx, dexPresetFluidTx, dexPresetBalancerTx:
		return true
	default:
		return false
	}
}

func dexPresetMethodSignature(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapPrice:
		return "Uniswap pool price"
	case dexPresetPancakePrice:
		return "Pancake pool price"
	case dexPresetCurvePrice:
		return "Curve pool price"
	case dexPresetFluidPrice:
		return "Fluid pool price"
	case dexPresetBalancerPrice:
		return "Balancer pool price"
	default:
		return ""
	}
}

func dexPresetLabel(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapPrice:
		return "Uniswap Pool 价格"
	case dexPresetPancakePrice:
		return "Pancake Pool 价格"
	case dexPresetCurvePrice:
		return "Curve Pool 价格"
	case dexPresetFluidPrice:
		return "Fluid Pool 价格"
	case dexPresetBalancerPrice:
		return "Balancer Pool 价格"
	case dexPresetUniswapTx:
		return "Uniswap Pool 交易"
	case dexPresetPancakeTx:
		return "Pancake Pool 交易"
	case dexPresetCurveTx:
		return "Curve Pool 交易"
	case dexPresetFluidTx:
		return "Fluid Pool 交易"
	case dexPresetBalancerTx:
		return "Balancer Pool 交易"
	default:
		return "DEX Pool 预设"
	}
}

func dexPresetPrompt(kind dexPresetKind) string {
	switch kind {
	case dexPresetCurvePrice:
		return "请输入 Curve Pool 地址（需支持 get_virtual_price()）。"
	case dexPresetBalancerPrice:
		return "请输入 Balancer Pool 地址（需支持 getRate()）。"
	case dexPresetFluidPrice:
		return "请输入 Fluid Pool 地址（将读取 getPricesAndExchangePrices 的 lastStoredPrice）。"
	default:
		return "请输入 DEX Pool 地址。"
	}
}

func dexPresetParameterLabel(dexPresetKind) string {
	return "Pool 地址"
}

func dexPresetDefaultName(kind dexPresetKind, target string) string {
	return fmt.Sprintf("%s %s", dexPresetLabel(kind), utils.ShortenAddress(target))
}

func dexPresetSuccessMessage(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapPrice, dexPresetPancakePrice:
		return "已生成 DEX Pool 价格查询方案。\n返回值类型固定为 uint256（token1 / token0，1e18）。\n"
	case dexPresetCurvePrice:
		return "已生成 Curve Pool 价格查询方案。\n返回值类型固定为 uint256（virtual price，1e18）。\n"
	case dexPresetFluidPrice:
		return "已生成 Fluid Pool 价格查询方案。\n返回值类型固定为 uint256（lastStoredPrice，1e27）。\n"
	case dexPresetBalancerPrice:
		return "已生成 Balancer Pool 价格查询方案。\n返回值类型固定为 uint256（rate，1e18）。\n"
	case dexPresetUniswapTx, dexPresetPancakeTx, dexPresetCurveTx, dexPresetFluidTx, dexPresetBalancerTx:
		return fmt.Sprintf("已将监控目标设置为 %s。\n", dexPresetLabel(kind))
	default:
		return "已生成 DEX Pool 查询方案。\n"
	}
}

func buildDEXStatePreset(kind dexPresetKind, input string) (string, string, string, error) {
	address := utils.NormalizeAddress(input)
	if address == "" {
		return "", "", "", fmt.Errorf("地址格式不正确，请输入有效的 EVM 地址")
	}

	var (
		queryPlan string
		err       error
	)
	switch kind {
	case dexPresetUniswapPrice:
		queryPlan, err = contract.BuildUniswapPoolPriceQueryPlan(address)
	case dexPresetPancakePrice:
		queryPlan, err = contract.BuildPancakePoolPriceQueryPlan(address)
	case dexPresetCurvePrice:
		queryPlan, err = contract.BuildCurvePoolPriceQueryPlan(address)
	case dexPresetFluidPrice:
		queryPlan, err = contract.BuildFluidPoolPriceQueryPlan(address)
	case dexPresetBalancerPrice:
		queryPlan, err = contract.BuildBalancerPoolPriceQueryPlan(address)
	default:
		return "", "", "", fmt.Errorf("未知 DEX 价格预设")
	}
	return address, queryPlan, "uint256", err
}

func buildDEXTxPreset(kind dexPresetKind, input string) (string, error) {
	if !isDEXTxPresetKind(kind) {
		return "", fmt.Errorf("未知 DEX 交易预设")
	}
	address := utils.NormalizeAddress(input)
	if address == "" {
		return "", fmt.Errorf("地址格式不正确，请输入有效的 EVM 地址")
	}
	return address, nil
}

func extractDEXPresetArg(config *models.MonitorConfig) (string, bool) {
	kind, ok := detectDEXPresetKind(config)
	if !ok || !isDEXPricePresetKind(kind) {
		return "", false
	}
	if strings.TrimSpace(config.TargetAddress) == "" {
		return "", false
	}
	return config.TargetAddress, true
}

func rebuildDEXPresetConfig(config *models.MonitorConfig, kind dexPresetKind, input string) error {
	targetAddress, queryPlan, returnType, err := buildDEXStatePreset(kind, input)
	if err != nil {
		return err
	}

	config.TargetAddress = targetAddress
	config.MethodSignature = dexPresetMethodSignature(kind)
	config.MethodABI = ""
	config.MethodParams = nil
	config.MethodFrom = ""
	config.MethodValue = ""
	config.QueryPlan = queryPlan
	config.ReturnType = returnType
	return nil
}
