package contract

import (
	"encoding/json"
	"fmt"
	"strings"
)

var morphoCoreAddresses = map[int64]string{
	1:    "0xBBBBBbbBBb9cC5e90e3b3Af64bdAF62C37EEFFCb",
	8453: "0xBBBBBbbBBb9cC5e90e3b3Af64bdAF62C37EEFFCb",
}

const morphoIDToMarketParamsABI = `[{"name":"idToMarketParams","type":"function","stateMutability":"view","inputs":[{"name":"id","type":"bytes32"}],"outputs":[{"name":"marketParams","type":"tuple","components":[{"name":"loanToken","type":"address"},{"name":"collateralToken","type":"address"},{"name":"oracle","type":"address"},{"name":"irm","type":"address"},{"name":"lltv","type":"uint256"}]}]}]`

const morphoMarketABI = `[{"name":"market","type":"function","stateMutability":"view","inputs":[{"name":"id","type":"bytes32"}],"outputs":[{"name":"market","type":"tuple","components":[{"name":"totalSupplyAssets","type":"uint128"},{"name":"totalSupplyShares","type":"uint128"},{"name":"totalBorrowAssets","type":"uint128"},{"name":"totalBorrowShares","type":"uint128"},{"name":"lastUpdate","type":"uint128"},{"name":"fee","type":"uint128"}]}]}]`

const morphoBorrowRateViewABI = `[{"name":"borrowRateView","type":"function","stateMutability":"view","inputs":[{"name":"marketParams","type":"tuple","components":[{"name":"loanToken","type":"address"},{"name":"collateralToken","type":"address"},{"name":"oracle","type":"address"},{"name":"irm","type":"address"},{"name":"lltv","type":"uint256"}]},{"name":"market","type":"tuple","components":[{"name":"totalSupplyAssets","type":"uint128"},{"name":"totalSupplyShares","type":"uint128"},{"name":"totalBorrowAssets","type":"uint128"},{"name":"totalBorrowShares","type":"uint128"},{"name":"lastUpdate","type":"uint128"},{"name":"fee","type":"uint128"}]}],"outputs":[{"name":"rate","type":"uint256"}]}]`

func MorphoCoreAddress(chainID int64) (string, bool) {
	address, ok := morphoCoreAddresses[chainID]
	return address, ok
}

func NormalizeBytes32Hex(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "0x") || len(trimmed) != 66 {
		return "", fmt.Errorf("marketId 必须是 0x 开头的 32 字节十六进制字符串")
	}

	for _, char := range trimmed[2:] {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return "", fmt.Errorf("marketId 包含非法十六进制字符")
		}
	}

	return strings.ToLower(trimmed), nil
}

func BuildMorphoBorrowRateQueryPlan(marketID string) (string, error) {
	normalizedMarketID, err := NormalizeBytes32Hex(marketID)
	if err != nil {
		return "", err
	}

	plan := buildMorphoBaseQueryPlan(normalizedMarketID)
	plan.ResultRef = "borrow_rate"
	data, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("marshal morpho query plan: %w", err)
	}

	return string(data), nil
}

func BuildMorphoBorrowAPYQueryPlan(marketID string) (string, error) {
	normalizedMarketID, err := NormalizeBytes32Hex(marketID)
	if err != nil {
		return "", err
	}

	plan := buildMorphoBaseQueryPlan(normalizedMarketID)
	plan.Steps = append(plan.Steps, QueryPlanStep{
		Kind: "calc",
		Name: "borrow_apy",
		Op:   "morpho_rate_to_apy",
		Args: []interface{}{map[string]interface{}{"$ref": "borrow_rate"}},
	})
	plan.ResultRef = "borrow_apy"
	return marshalQueryPlan(plan, "Morpho borrow APY")
}

func BuildMorphoSupplyAPYQueryPlan(marketID string) (string, error) {
	normalizedMarketID, err := NormalizeBytes32Hex(marketID)
	if err != nil {
		return "", err
	}

	plan := buildMorphoBaseQueryPlan(normalizedMarketID)
	plan.Steps = append(plan.Steps, QueryPlanStep{
		Kind: "calc",
		Name: "supply_apy",
		Op:   "morpho_supply_apy",
		Args: []interface{}{
			map[string]interface{}{"$ref": "borrow_rate"},
			map[string]interface{}{"$ref": "market.totalBorrowAssets"},
			map[string]interface{}{"$ref": "market.totalSupplyAssets"},
			map[string]interface{}{"$ref": "market.fee"},
		},
	})
	plan.ResultRef = "supply_apy"
	return marshalQueryPlan(plan, "Morpho supply APY")
}

func buildMorphoBaseQueryPlan(normalizedMarketID string) QueryPlan {
	return QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "market_params",
				MethodSignature: "idToMarketParams(bytes32)",
				MethodABI:       morphoIDToMarketParamsABI,
				Params:          []interface{}{normalizedMarketID},
			},
			{
				Name:            "market",
				MethodSignature: "market(bytes32)",
				MethodABI:       morphoMarketABI,
				Params:          []interface{}{normalizedMarketID},
			},
			{
				Name:            "borrow_rate",
				ContractAddress: map[string]interface{}{"$ref": "market_params.irm"},
				MethodSignature: "borrowRateView((address,address,address,address,uint256),(uint128,uint128,uint128,uint128,uint128,uint128))",
				MethodABI:       morphoBorrowRateViewABI,
				Params: []interface{}{
					map[string]interface{}{"$ref": "market_params"},
					map[string]interface{}{"$ref": "market"},
				},
			},
		},
	}
}
