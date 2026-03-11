package contract

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

const aavePoolAddressesProviderABI = `[{"name":"getPoolDataProvider","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"address"}]}]`

const aaveReserveDataABI = `[{"name":"getReserveData","type":"function","stateMutability":"view","inputs":[{"name":"asset","type":"address"}],"outputs":[{"name":"unbacked","type":"uint256"},{"name":"accruedToTreasuryScaled","type":"uint256"},{"name":"totalAToken","type":"uint256"},{"name":"totalStableDebt","type":"uint256"},{"name":"totalVariableDebt","type":"uint256"},{"name":"liquidityRate","type":"uint256"},{"name":"variableBorrowRate","type":"uint256"},{"name":"stableBorrowRate","type":"uint256"},{"name":"averageStableBorrowRate","type":"uint256"},{"name":"liquidityIndex","type":"uint256"},{"name":"variableBorrowIndex","type":"uint256"},{"name":"lastUpdateTimestamp","type":"uint40"}]}]`

const eulerInterestRateABI = `[{"name":"interestRate","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"interestRate","type":"uint256"}]}]`
const eulerCashABI = `[{"name":"cash","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"cash","type":"uint256"}]}]`
const eulerTotalBorrowsABI = `[{"name":"totalBorrows","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"totalBorrows","type":"uint256"}]}]`
const eulerInterestFeeABI = `[{"name":"interestFee","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"interestFee","type":"uint16"}]}]`

const siloBorrowAPRABI = `[{"name":"getBorrowAPR","type":"function","stateMutability":"view","inputs":[{"name":"_silo","type":"address"}],"outputs":[{"name":"borrowAPR","type":"uint256"}]}]`
const siloDepositAPRABI = `[{"name":"getDepositAPR","type":"function","stateMutability":"view","inputs":[{"name":"_silo","type":"address"}],"outputs":[{"name":"depositAPR","type":"uint256"}]}]`

var aavePoolAddressesProviders = map[int64]string{
	1:      "0x2f39d218133AFaB8F2B819B1066c7E434Ad94E9e",
	10:     "0xa97684ead0e402dC232d5A977953DF7ECBaB3CDb",
	56:     "0xff75B6da14FfbbfD355Daf7a2731456b3562Ba6D",
	137:    "0xa97684ead0e402dC232d5A977953DF7ECBaB3CDb",
	146:    "0x5C2e738F6E27bCE0F7558051Bf90605dD6176900",
	324:    "0x2A3948BB219D6B2Fa83D64100006391a96bE6cb7",
	8453:   "0xe20fCBdBfFC4Dd138cE8b2E6FBb6CB49777ad64D",
	9745:   "0x061D8e131F26512348ee5FA42e2DF1bA9d6505E9",
	42161:  "0xa97684ead0e402dC232d5A977953DF7ECBaB3CDb",
	43114:  "0xa97684ead0e402dC232d5A977953DF7ECBaB3CDb",
	59144:  "0x89502c3731F69DDC95B65753708A07F8Cd0373F4",
	534352: "0x69850D0B276776781C063771b161bd8894BCdD04",
}

var siloLensAddresses = map[int64]string{
	1:     "0xB477131cf512fE4D2F46888B7A352763a168a30C",
	10:    "0x315a8319e94eFF8aa5FB11923c32E73Fca00E479",
	56:    "0xc65De3e462968b1B94a69Ee4745D2e426B430354",
	146:   "0xeA5359C6AbA077Bcd19AB5F7CcB8245AAc45687B",
	8453:  "0x9048717CDc049f03155DFbc111814ccaac2A9Afb",
	42161: "0xBDD37B244E5e02FdE2e3F0510AB0bF3Fd621d089",
	43114: "0xCa22FB764b77661d8D2c3b969E7Aef856795C51C",
}

func BuildAaveDepositRateQueryPlan(chainID int64, asset string) (string, error) {
	return buildAaveRateQueryPlan(chainID, asset, "reserve_data.liquidityRate")
}

func BuildAaveBorrowRateQueryPlan(chainID int64, asset string) (string, error) {
	return buildAaveRateQueryPlan(chainID, asset, "reserve_data.variableBorrowRate")
}

func BuildEulerBorrowRateQueryPlan(vault string) (string, error) {
	if _, err := normalizePresetAddress(vault, "vault"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "interest_rate",
				MethodSignature: "interestRate()",
				MethodABI:       eulerInterestRateABI,
			},
			{
				Kind: "calc",
				Name: "borrow_apy",
				Op:   "euler_borrow_apy",
				Args: []interface{}{map[string]interface{}{"$ref": "interest_rate"}},
			},
		},
		ResultRef: "borrow_apy",
	}

	return marshalQueryPlan(plan, "Euler borrow")
}

func BuildEulerDepositRateQueryPlan(vault string) (string, error) {
	if _, err := normalizePresetAddress(vault, "vault"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "interest_rate",
				MethodSignature: "interestRate()",
				MethodABI:       eulerInterestRateABI,
			},
			{
				Kind: "calc",
				Name: "borrow_apy",
				Op:   "euler_borrow_apy",
				Args: []interface{}{map[string]interface{}{"$ref": "interest_rate"}},
			},
			{
				Name:            "cash",
				MethodSignature: "cash()",
				MethodABI:       eulerCashABI,
			},
			{
				Name:            "total_borrows",
				MethodSignature: "totalBorrows()",
				MethodABI:       eulerTotalBorrowsABI,
			},
			{
				Name:            "interest_fee",
				MethodSignature: "interestFee()",
				MethodABI:       eulerInterestFeeABI,
			},
			{
				Kind: "calc",
				Name: "supply_apy",
				Op:   "euler_supply_apy",
				Args: []interface{}{
					map[string]interface{}{"$ref": "borrow_apy"},
					map[string]interface{}{"$ref": "cash"},
					map[string]interface{}{"$ref": "total_borrows"},
					map[string]interface{}{"$ref": "interest_fee"},
				},
			},
		},
		ResultRef: "supply_apy",
	}

	return marshalQueryPlan(plan, "Euler deposit")
}

func BuildSiloDepositRateQueryPlan(chainID int64, silo string) (string, error) {
	return buildSiloRateQueryPlan(chainID, silo, "deposit")
}

func BuildSiloBorrowRateQueryPlan(chainID int64, silo string) (string, error) {
	return buildSiloRateQueryPlan(chainID, silo, "borrow")
}

func buildAaveRateQueryPlan(chainID int64, asset string, resultRef string) (string, error) {
	provider, ok := aavePoolAddressesProviders[chainID]
	if !ok {
		return "", fmt.Errorf("当前链暂不支持 AAVE 利率预设")
	}

	asset, err := normalizePresetAddress(asset, "asset")
	if err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "pool_data_provider",
				ContractAddress: provider,
				MethodSignature: "getPoolDataProvider()",
				MethodABI:       aavePoolAddressesProviderABI,
			},
			{
				Name:            "reserve_data",
				ContractAddress: map[string]interface{}{"$ref": "pool_data_provider"},
				MethodSignature: "getReserveData(address)",
				MethodABI:       aaveReserveDataABI,
				Params:          []interface{}{asset},
			},
		},
		ResultRef: resultRef,
	}

	return marshalQueryPlan(plan, "AAVE rate")
}

func buildSiloRateQueryPlan(chainID int64, silo string, mode string) (string, error) {
	lens, ok := siloLensAddresses[chainID]
	if !ok {
		return "", fmt.Errorf("当前链暂不支持 Silo 利率预设")
	}

	silo, err := normalizePresetAddress(silo, "silo")
	if err != nil {
		return "", err
	}

	step := QueryPlanStep{
		Name:            mode + "_apr",
		ContractAddress: lens,
		Params:          []interface{}{silo},
	}
	if mode == "deposit" {
		step.MethodSignature = "getDepositAPR(address)"
		step.MethodABI = siloDepositAPRABI
	} else {
		step.MethodSignature = "getBorrowAPR(address)"
		step.MethodABI = siloBorrowAPRABI
	}

	plan := QueryPlan{Steps: []QueryPlanStep{step}}
	return marshalQueryPlan(plan, "Silo "+mode)
}

func marshalQueryPlan(plan QueryPlan, label string) (string, error) {
	data, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("marshal %s query plan: %w", label, err)
	}
	return string(data), nil
}

func normalizePresetAddress(raw string, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !common.IsHexAddress(trimmed) {
		return "", fmt.Errorf("%s 地址格式不正确，请输入有效的 EVM 地址", field)
	}
	return common.HexToAddress(trimmed).Hex(), nil
}
