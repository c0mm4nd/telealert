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
	dexPresetUniswapPrice   dexPresetKind = "uniswap_price"
	dexPresetUniswapV4Price dexPresetKind = "uniswap_v4_price"
	dexPresetUniswapV2Price dexPresetKind = "uniswap_v2_price"
	dexPresetPancakePrice   dexPresetKind = "pancake_price"
	dexPresetBaseSwapPrice  dexPresetKind = "baseswap_price"
	dexPresetAlienBasePrice dexPresetKind = "alienbase_price"
	dexPresetAerodromePrice dexPresetKind = "aerodrome_price"
	dexPresetVelodromePrice dexPresetKind = "velodrome_price"
	dexPresetCurvePrice     dexPresetKind = "curve_price"
	dexPresetFluidPrice     dexPresetKind = "fluid_price"
	dexPresetBalancerPrice  dexPresetKind = "balancer_price"

	dexPresetUniswapTx   dexPresetKind = "uniswap_tx"
	dexPresetUniswapV2Tx dexPresetKind = "uniswap_v2_tx"
	dexPresetPancakeTx   dexPresetKind = "pancake_tx"
	dexPresetBaseSwapTx  dexPresetKind = "baseswap_tx"
	dexPresetAlienBaseTx dexPresetKind = "alienbase_tx"
	dexPresetAerodromeTx dexPresetKind = "aerodrome_tx"
	dexPresetVelodromeTx dexPresetKind = "velodrome_tx"
	dexPresetCurveTx     dexPresetKind = "curve_tx"
	dexPresetFluidTx     dexPresetKind = "fluid_tx"
	dexPresetBalancerTx  dexPresetKind = "balancer_tx"
)

const (
	dexPresetMetadataPresetArgKey = "preset_arg"
	dexPresetMetadataPoolIDKey    = "pool_id"
	dexTxPresetMarkerPrefix       = "dex_tx:"
)

func parseDEXPresetKind(monitorType string, input string) (dexPresetKind, bool) {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")

	switch monitorType {
	case string(models.MonitorTypeState):
		switch normalized {
		case "uniswap", "uni", "uniswap_v3", "uni_v3", "uniswap_price", "uniswap_pool", "uniswap_pool_price", "uniswap_v3_price", "uniswap_v3_pool", "uniswap_v3_pool_price", "uniswap价格", "uniswap_价格":
			return dexPresetUniswapPrice, true
		case "uniswap_v4", "uni_v4", "uniswapv4", "uniswap_v4_price", "uniswap_v4_pool", "uniswap_v4_pool_price", "uniswap_v4价格", "uniswap_v4_价格":
			return dexPresetUniswapV4Price, true
		case "uniswap_v2", "uni_v2", "uniswapv2", "univ2", "uniswap_v2_price", "uniswap_v2_pair", "uniswap_v2_pair_price", "uniswap_v2价格", "uniswap_v2_价格":
			return dexPresetUniswapV2Price, true
		case "pancake", "pcs", "pancake_price", "pancake_pool", "pancake_pool_price", "pancake价格", "pancake_价格":
			return dexPresetPancakePrice, true
		case "baseswap", "base_swap", "baseswap_price", "baseswap_pool", "baseswap_pool_price", "baseswap价格", "baseswap_价格":
			return dexPresetBaseSwapPrice, true
		case "alienbase", "alien_base", "alienbase_price", "alienbase_pool", "alienbase_pool_price", "alienbase价格", "alienbase_价格":
			return dexPresetAlienBasePrice, true
		case "aerodrome", "aero", "aerodrome_price", "aerodrome_pool", "aerodrome_pool_price", "aerodrome价格", "aerodrome_价格":
			return dexPresetAerodromePrice, true
		case "velodrome", "velo", "velodrome_price", "velodrome_pool", "velodrome_pool_price", "velodrome价格", "velodrome_价格":
			return dexPresetVelodromePrice, true
		case "curve", "curve_price", "curve_pool", "curve_pool_price", "curve价格", "curve_价格":
			return dexPresetCurvePrice, true
		case "fluid", "fluid_price", "fluid_pool", "fluid_pool_price", "fluid价格", "fluid_价格":
			return dexPresetFluidPrice, true
		case "balancer", "balancer_price", "balancer_pool", "balancer_pool_price", "balancer价格", "balancer_价格":
			return dexPresetBalancerPrice, true
		}
	case string(models.MonitorTypeTransaction):
		switch normalized {
		case "uniswap_tx", "uniswap_v3_tx", "uniswap_trade", "uniswap_swap", "uni_tx", "uni_v3_tx", "uniswap交易", "uniswap_交易":
			return dexPresetUniswapTx, true
		case "uniswap_v2_tx", "uni_v2_tx", "uniswapv2_tx", "uniswap_v2_trade", "uniswap_v2_swap", "uniswap_v2交易", "uniswap_v2_交易":
			return dexPresetUniswapV2Tx, true
		case "pancake_tx", "pancake_trade", "pancake_swap", "pcs_tx", "pancake交易", "pancake_交易":
			return dexPresetPancakeTx, true
		case "baseswap_tx", "base_swap_tx", "baseswap_trade", "baseswap_swap", "baseswap交易", "baseswap_交易":
			return dexPresetBaseSwapTx, true
		case "alienbase_tx", "alien_base_tx", "alienbase_trade", "alienbase_swap", "alienbase交易", "alienbase_交易":
			return dexPresetAlienBaseTx, true
		case "aerodrome_tx", "aero_tx", "aerodrome_trade", "aerodrome_swap", "aerodrome交易", "aerodrome_交易":
			return dexPresetAerodromeTx, true
		case "velodrome_tx", "velo_tx", "velodrome_trade", "velodrome_swap", "velodrome交易", "velodrome_交易":
			return dexPresetVelodromeTx, true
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
	case dexPresetMethodSignature(dexPresetUniswapV4Price):
		return dexPresetUniswapV4Price, true
	case dexPresetMethodSignature(dexPresetUniswapV2Price):
		return dexPresetUniswapV2Price, true
	case dexPresetMethodSignature(dexPresetPancakePrice):
		return dexPresetPancakePrice, true
	case dexPresetMethodSignature(dexPresetBaseSwapPrice):
		return dexPresetBaseSwapPrice, true
	case dexPresetMethodSignature(dexPresetAlienBasePrice):
		return dexPresetAlienBasePrice, true
	case dexPresetMethodSignature(dexPresetAerodromePrice):
		return dexPresetAerodromePrice, true
	case dexPresetMethodSignature(dexPresetVelodromePrice):
		return dexPresetVelodromePrice, true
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
	case dexPresetUniswapPrice, dexPresetUniswapV4Price, dexPresetUniswapV2Price, dexPresetPancakePrice, dexPresetBaseSwapPrice, dexPresetAlienBasePrice, dexPresetAerodromePrice, dexPresetVelodromePrice, dexPresetCurvePrice, dexPresetFluidPrice, dexPresetBalancerPrice:
		return true
	default:
		return false
	}
}

func isDEXTxPresetKind(kind dexPresetKind) bool {
	switch kind {
	case dexPresetUniswapTx, dexPresetUniswapV2Tx, dexPresetPancakeTx, dexPresetBaseSwapTx, dexPresetAlienBaseTx, dexPresetAerodromeTx, dexPresetVelodromeTx, dexPresetCurveTx, dexPresetFluidTx, dexPresetBalancerTx:
		return true
	default:
		return false
	}
}

func dexPresetMethodSignature(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapPrice:
		return "Uniswap pool price"
	case dexPresetUniswapV4Price:
		return "Uniswap V4 pool price"
	case dexPresetUniswapV2Price:
		return "Uniswap V2 pair price"
	case dexPresetPancakePrice:
		return "Pancake pool price"
	case dexPresetBaseSwapPrice:
		return "BaseSwap pool price"
	case dexPresetAlienBasePrice:
		return "Alien Base pool price"
	case dexPresetAerodromePrice:
		return "Aerodrome pool price"
	case dexPresetVelodromePrice:
		return "Velodrome pool price"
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
		return "Uniswap V3 Pool 价格"
	case dexPresetUniswapV4Price:
		return "Uniswap V4 Pool 价格"
	case dexPresetUniswapV2Price:
		return "Uniswap V2 Pair 价格"
	case dexPresetPancakePrice:
		return "Pancake Pool 价格"
	case dexPresetBaseSwapPrice:
		return "BaseSwap Pool 价格"
	case dexPresetAlienBasePrice:
		return "AlienBase Pool 价格"
	case dexPresetAerodromePrice:
		return "Aerodrome Pool 价格"
	case dexPresetVelodromePrice:
		return "Velodrome Pool 价格"
	case dexPresetCurvePrice:
		return "Curve Pool 价格"
	case dexPresetFluidPrice:
		return "Fluid Pool 价格"
	case dexPresetBalancerPrice:
		return "Balancer Pool 价格"
	case dexPresetUniswapTx:
		return "Uniswap V3 Pool 交易"
	case dexPresetUniswapV2Tx:
		return "Uniswap V2 Pair 交易"
	case dexPresetPancakeTx:
		return "Pancake Pool 交易"
	case dexPresetBaseSwapTx:
		return "BaseSwap Pool 交易"
	case dexPresetAlienBaseTx:
		return "AlienBase Pool 交易"
	case dexPresetAerodromeTx:
		return "Aerodrome Pool 交易"
	case dexPresetVelodromeTx:
		return "Velodrome Pool 交易"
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
	case dexPresetUniswapV4Price:
		return "请输入 Uniswap V4 Pool Key：currency0,currency1,fee,tickSpacing,hooks。\nhooks 可省略，默认使用 0x0000000000000000000000000000000000000000；currency 会自动按地址排序。"
	case dexPresetUniswapV2Price:
		return "请输入 Uniswap V2 Pair 地址（需支持 getReserves()）。"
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

func dexPresetParameterLabel(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapV4Price:
		return "Pool Key"
	default:
		return "Pool 地址"
	}
}

func dexPresetDefaultName(kind dexPresetKind, target string, methodParams []interface{}) string {
	return fmt.Sprintf("%s %s", dexPresetLabel(kind), utils.ShortenAddress(dexPresetDisplayTarget(kind, target, methodParams)))
}

func dexPresetSuccessMessage(kind dexPresetKind) string {
	switch kind {
	case dexPresetUniswapPrice, dexPresetPancakePrice, dexPresetBaseSwapPrice, dexPresetAlienBasePrice, dexPresetAerodromePrice, dexPresetVelodromePrice:
		return "已生成 DEX Pool 价格查询方案。\n返回值类型固定为 uint256（token1 / token0，1e18）。\n"
	case dexPresetUniswapV4Price:
		return "已生成 Uniswap V4 Pool 价格查询方案。\n返回值类型固定为 uint256（token1 / token0，1e18）。\n"
	case dexPresetUniswapV2Price:
		return "已生成 Uniswap V2 Pair 价格查询方案。\n返回值类型固定为 uint256（reserve1 / reserve0，1e18）。\n"
	case dexPresetCurvePrice:
		return "已生成 Curve Pool 价格查询方案。\n返回值类型固定为 uint256（virtual price，1e18）。\n"
	case dexPresetFluidPrice:
		return "已生成 Fluid Pool 价格查询方案。\n返回值类型固定为 uint256（lastStoredPrice，1e27）。\n"
	case dexPresetBalancerPrice:
		return "已生成 Balancer Pool 价格查询方案。\n返回值类型固定为 uint256（rate，1e18）。\n"
	case dexPresetUniswapTx, dexPresetUniswapV2Tx, dexPresetPancakeTx, dexPresetBaseSwapTx, dexPresetAlienBaseTx, dexPresetAerodromeTx, dexPresetVelodromeTx, dexPresetCurveTx, dexPresetFluidTx, dexPresetBalancerTx:
		return fmt.Sprintf("已将监控目标设置为 %s。\n将按 DEX 交易日志监控，并在告警中附带最新池价（如可解析）。\n", dexPresetLabel(kind))
	default:
		return "已生成 DEX Pool 查询方案。\n"
	}
}

func buildDEXStatePreset(kind dexPresetKind, chainID int64, input string) (string, string, string, []interface{}, string, error) {
	if kind == dexPresetUniswapV4Price {
		poolManager, queryPlan, canonicalInput, poolID, err := contract.BuildUniswapV4PoolPriceQueryPlanForChain(chainID, input)
		if err != nil {
			return "", "", "", nil, "", err
		}
		return poolManager, queryPlan, "uint256", buildDEXPresetMetadata(canonicalInput, poolID), poolID, nil
	}

	address := utils.NormalizeAddress(input)
	if address == "" {
		return "", "", "", nil, "", fmt.Errorf("地址格式不正确，请输入有效的 EVM 地址")
	}

	var (
		queryPlan string
		err       error
	)
	switch kind {
	case dexPresetUniswapPrice:
		queryPlan, err = contract.BuildUniswapPoolPriceQueryPlan(address)
	case dexPresetUniswapV4Price:
		return "", "", "", nil, "", fmt.Errorf("Uniswap V4 价格预设需要 Pool Key，请使用 chain-aware builder")
	case dexPresetUniswapV2Price:
		queryPlan, err = contract.BuildUniswapV2PairPriceQueryPlan(address)
	case dexPresetPancakePrice:
		queryPlan, err = contract.BuildPancakePoolPriceQueryPlan(address)
	case dexPresetBaseSwapPrice:
		queryPlan, err = contract.BuildBaseSwapPoolPriceQueryPlan(address)
	case dexPresetAlienBasePrice:
		queryPlan, err = contract.BuildAlienBasePoolPriceQueryPlan(address)
	case dexPresetAerodromePrice:
		queryPlan, err = contract.BuildAerodromePoolPriceQueryPlan(address)
	case dexPresetVelodromePrice:
		queryPlan, err = contract.BuildVelodromePoolPriceQueryPlan(address)
	case dexPresetCurvePrice:
		queryPlan, err = contract.BuildCurvePoolPriceQueryPlan(address)
	case dexPresetFluidPrice:
		queryPlan, err = contract.BuildFluidPoolPriceQueryPlan(address)
	case dexPresetBalancerPrice:
		queryPlan, err = contract.BuildBalancerPoolPriceQueryPlan(address)
	default:
		return "", "", "", nil, "", fmt.Errorf("未知 DEX 价格预设")
	}
	return address, queryPlan, "uint256", nil, address, err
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

func dexTxPresetMarker(kind dexPresetKind) string {
	if !isDEXTxPresetKind(kind) {
		return ""
	}
	return dexTxPresetMarkerPrefix + string(kind)
}

func extractDEXPresetArg(config *models.MonitorConfig) (string, bool) {
	kind, ok := detectDEXPresetKind(config)
	if !ok || !isDEXPricePresetKind(kind) {
		return "", false
	}
	if kind == dexPresetUniswapV4Price {
		return dexPresetMetadataString(config.MethodParams, dexPresetMetadataPresetArgKey)
	}
	if strings.TrimSpace(config.TargetAddress) == "" {
		return "", false
	}
	return config.TargetAddress, true
}

func rebuildDEXPresetConfig(config *models.MonitorConfig, kind dexPresetKind, input string) error {
	targetAddress, queryPlan, returnType, methodParams, _, err := buildDEXStatePreset(kind, config.ChainID, input)
	if err != nil {
		return err
	}

	config.TargetAddress = targetAddress
	config.MethodSignature = dexPresetMethodSignature(kind)
	config.MethodABI = ""
	config.MethodParams = methodParams
	config.MethodFrom = ""
	config.MethodValue = ""
	config.QueryPlan = queryPlan
	config.ReturnType = returnType
	return nil
}

func dexPresetDisplayTarget(kind dexPresetKind, target string, methodParams []interface{}) string {
	if kind == dexPresetUniswapV4Price {
		if poolID, ok := dexPresetMetadataString(methodParams, dexPresetMetadataPoolIDKey); ok {
			return poolID
		}
	}
	return target
}

func buildDEXPresetMetadata(presetArg string, poolID string) []interface{} {
	metadata := make(map[string]interface{}, 2)
	if strings.TrimSpace(presetArg) != "" {
		metadata[dexPresetMetadataPresetArgKey] = presetArg
	}
	if strings.TrimSpace(poolID) != "" {
		metadata[dexPresetMetadataPoolIDKey] = poolID
	}
	if len(metadata) == 0 {
		return nil
	}
	return []interface{}{metadata}
}

func dexPresetMetadataString(methodParams []interface{}, key string) (string, bool) {
	if len(methodParams) != 1 {
		return "", false
	}
	metadata, ok := methodParams[0].(map[string]interface{})
	if !ok {
		return "", false
	}
	value, ok := metadata[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}
