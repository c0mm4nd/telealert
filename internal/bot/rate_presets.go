package bot

import (
	"fmt"
	"strings"

	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/c0mm4nd/telealert/pkg/utils"
)

type ratePresetKind string

const (
	ratePresetMorpho       ratePresetKind = "morpho"
	ratePresetMorphoBorrow ratePresetKind = "morpho_borrow"
	ratePresetMorphoSupply ratePresetKind = "morpho_supply"
	ratePresetAaveDeposit  ratePresetKind = "aave_deposit"
	ratePresetAaveBorrow   ratePresetKind = "aave_borrow"
	ratePresetEulerDeposit ratePresetKind = "euler_deposit"
	ratePresetEulerBorrow  ratePresetKind = "euler_borrow"
	ratePresetSiloDeposit  ratePresetKind = "silo_deposit"
	ratePresetSiloBorrow   ratePresetKind = "silo_borrow"
)

func parseRatePresetKind(input string) (ratePresetKind, bool) {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")

	switch normalized {
	case "morpho", "morpho_rate", "morpho-rate", "morpho利率", "morpho_利率", "morpho_apy":
		return ratePresetMorpho, true
	case "morpho_borrow", "morpho借款", "morpho_借款", "morpho_borrow_apy":
		return ratePresetMorphoBorrow, true
	case "morpho_supply", "morpho_deposit", "morpho_earn", "morpho存款", "morpho_存款", "morpho_supply_apy", "morpho_earn_apy":
		return ratePresetMorphoSupply, true
	case "aave_supply", "aave_deposit", "aave_supply_rate", "aave存款", "aave_存款", "aave_supply_apr":
		return ratePresetAaveDeposit, true
	case "aave_borrow", "aave_borrow_rate", "aave借款", "aave_借款", "aave_borrow_apr":
		return ratePresetAaveBorrow, true
	case "euler_supply", "euler_deposit", "euler_supply_rate", "euler存款", "euler_存款", "euler_supply_apy":
		return ratePresetEulerDeposit, true
	case "euler_borrow", "euler_borrow_rate", "euler借款", "euler_借款", "euler_borrow_apy":
		return ratePresetEulerBorrow, true
	case "silo_supply", "silo_deposit", "silo_supply_rate", "silo存款", "silo_存款", "silo_supply_apr":
		return ratePresetSiloDeposit, true
	case "silo_borrow", "silo_borrow_rate", "silo借款", "silo_借款", "silo_borrow_apr":
		return ratePresetSiloBorrow, true
	default:
		return "", false
	}
}

func isMorphoPresetKind(kind ratePresetKind) bool {
	return kind == ratePresetMorpho || kind == ratePresetMorphoBorrow || kind == ratePresetMorphoSupply
}

func ratePresetMethodSignature(kind ratePresetKind) string {
	switch kind {
	case ratePresetMorpho:
		return ""
	case ratePresetMorphoBorrow:
		return "Morpho borrow APY"
	case ratePresetMorphoSupply:
		return "Morpho supply APY"
	case ratePresetAaveDeposit:
		return "AAVE deposit APR"
	case ratePresetAaveBorrow:
		return "AAVE borrow APR"
	case ratePresetEulerDeposit:
		return "Euler deposit APY"
	case ratePresetEulerBorrow:
		return "Euler borrow APY"
	case ratePresetSiloDeposit:
		return "Silo deposit APR"
	case ratePresetSiloBorrow:
		return "Silo borrow APR"
	default:
		return ""
	}
}

func ratePresetPrompt(kind ratePresetKind) string {
	switch kind {
	case ratePresetMorphoBorrow, ratePresetMorphoSupply:
		return "请输入 Morpho marketId（bytes32，0x 开头 64 位十六进制）。"
	case ratePresetAaveDeposit, ratePresetAaveBorrow:
		return "请输入 AAVE 资产地址（underlying asset address）。"
	case ratePresetEulerDeposit, ratePresetEulerBorrow:
		return "请输入 Euler Vault 地址。"
	case ratePresetSiloDeposit, ratePresetSiloBorrow:
		return "请输入 Silo 市场地址。"
	default:
		return "请输入预设所需地址。"
	}
}

func ratePresetDefaultName(kind ratePresetKind, target string) string {
	label := ratePresetMethodSignature(kind)
	if label == "" {
		label = "利率预设"
	}
	return fmt.Sprintf("%s %s", label, utils.ShortenAddress(target))
}

func ratePresetSuccessMessage(kind ratePresetKind) string {
	switch kind {
	case ratePresetMorpho:
		return ""
	case ratePresetMorphoBorrow:
		return "已生成 Morpho 借款 APY 查询方案。\n返回值类型固定为 uint256（WAD，1e18）。\n"
	case ratePresetMorphoSupply:
		return "已生成 Morpho 存款 / Earn APY 查询方案。\n返回值类型固定为 uint256（WAD，1e18）。\n"
	case ratePresetAaveDeposit:
		return "已生成 AAVE 存款利率查询方案。\n返回值类型固定为 uint256（ray，1e27）。\n"
	case ratePresetAaveBorrow:
		return "已生成 AAVE 借款利率查询方案。\n返回值类型固定为 uint256（ray，1e27）。\n"
	case ratePresetEulerDeposit:
		return "已生成 Euler 存款利率查询方案。\n返回值类型固定为 uint256（APY，1e27）。\n"
	case ratePresetEulerBorrow:
		return "已生成 Euler 借款利率查询方案。\n返回值类型固定为 uint256（APY，1e27）。\n"
	case ratePresetSiloDeposit:
		return "已生成 Silo 存款利率查询方案。\n返回值类型固定为 uint256（APR，1e18）。\n"
	case ratePresetSiloBorrow:
		return "已生成 Silo 借款利率查询方案。\n返回值类型固定为 uint256（APR，1e18）。\n"
	default:
		return "已生成利率查询方案。\n返回值类型固定为 uint256。\n"
	}
}

func buildRatePreset(kind ratePresetKind, chainID int64, input string) (string, string, string, error) {
	address := utils.NormalizeAddress(input)
	if address == "" {
		return "", "", "", fmt.Errorf("地址格式不正确，请输入有效的 EVM 地址")
	}

	switch kind {
	case ratePresetAaveDeposit:
		queryPlan, err := contract.BuildAaveDepositRateQueryPlan(chainID, address)
		return address, queryPlan, "uint256", err
	case ratePresetAaveBorrow:
		queryPlan, err := contract.BuildAaveBorrowRateQueryPlan(chainID, address)
		return address, queryPlan, "uint256", err
	case ratePresetEulerDeposit:
		queryPlan, err := contract.BuildEulerDepositRateQueryPlan(address)
		return address, queryPlan, "uint256", err
	case ratePresetEulerBorrow:
		queryPlan, err := contract.BuildEulerBorrowRateQueryPlan(address)
		return address, queryPlan, "uint256", err
	case ratePresetSiloDeposit:
		queryPlan, err := contract.BuildSiloDepositRateQueryPlan(chainID, address)
		return address, queryPlan, "uint256", err
	case ratePresetSiloBorrow:
		queryPlan, err := contract.BuildSiloBorrowRateQueryPlan(chainID, address)
		return address, queryPlan, "uint256", err
	case ratePresetMorphoBorrow, ratePresetMorphoSupply:
		return "", "", "", fmt.Errorf("Morpho 预设需要 marketId，请走 Morpho 专用输入流程")
	default:
		return "", "", "", fmt.Errorf("未知利率预设")
	}
}

func parseMorphoPresetMode(input string) (ratePresetKind, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "borrow", "借款", "b":
		return ratePresetMorphoBorrow, true
	case "supply", "earn", "deposit", "存款", "收益", "e", "s":
		return ratePresetMorphoSupply, true
	default:
		return "", false
	}
}
