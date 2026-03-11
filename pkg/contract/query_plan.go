package contract

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/ethclient"
)

type QueryPlan struct {
	Steps     []QueryPlanStep `json:"steps"`
	ResultRef string          `json:"result_ref,omitempty"`
}

type QueryPlanStep struct {
	Kind            string        `json:"kind,omitempty"`
	Name            string        `json:"name"`
	ContractAddress interface{}   `json:"contract_address,omitempty"`
	MethodSignature string        `json:"method_signature,omitempty"`
	MethodABI       string        `json:"method_abi,omitempty"`
	Params          []interface{} `json:"params,omitempty"`
	ExpectRevert    bool          `json:"expect_revert,omitempty"`
	ExpectedError   string        `json:"expected_error,omitempty"`
	Op              string        `json:"op,omitempty"`
	Args            []interface{} `json:"args,omitempty"`
}

var (
	eulerScale                  = mustBigInt("1000000000000000000000000000")
	eulerConfigScale            = mustBigInt("10000")
	eulerSecondsPerYear  uint64 = 31556952
	morphoWAD                   = mustBigInt("1000000000000000000")
	morphoSecondsPerYear uint64 = 31536000
	sqrtPriceX96Q192            = new(big.Int).Lsh(big.NewInt(1), 192)
)

func ParseQueryPlan(raw string) (*QueryPlan, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()

	var plan QueryPlan
	if err := decoder.Decode(&plan); err != nil {
		return nil, fmt.Errorf("decode query plan: %w", err)
	}
	if len(plan.Steps) == 0 {
		return nil, fmt.Errorf("query plan must contain at least one step")
	}

	seen := make(map[string]struct{}, len(plan.Steps))
	for index := range plan.Steps {
		step := &plan.Steps[index]
		step.Kind = strings.ToLower(strings.TrimSpace(step.Kind))
		if step.Kind == "" {
			step.Kind = "call"
		}
		if strings.TrimSpace(step.Name) == "" {
			step.Name = fmt.Sprintf("step%d", index+1)
		}
		if _, exists := seen[step.Name]; exists {
			return nil, fmt.Errorf("duplicate step name: %s", step.Name)
		}
		seen[step.Name] = struct{}{}

		switch step.Kind {
		case "call":
			if strings.TrimSpace(step.MethodSignature) == "" {
				return nil, fmt.Errorf("step %s missing method_signature", step.Name)
			}
			if strings.TrimSpace(step.MethodABI) == "" {
				return nil, fmt.Errorf("step %s missing method_abi", step.Name)
			}
		case "calc":
			step.Op = strings.ToLower(strings.TrimSpace(step.Op))
			if step.Op == "" {
				return nil, fmt.Errorf("step %s missing op", step.Name)
			}
		default:
			return nil, fmt.Errorf("step %s has unsupported kind: %s", step.Name, step.Kind)
		}
	}

	return &plan, nil
}

func ExecuteQueryPlan(ctx context.Context, client *ethclient.Client, defaultContractAddress string, raw string) (*CallResult, error) {
	plan, err := ParseQueryPlan(raw)
	if err != nil {
		return nil, err
	}

	values := make(map[string]interface{}, len(plan.Steps))
	results := make(map[string]*CallResult, len(plan.Steps))

	for _, step := range plan.Steps {
		switch step.Kind {
		case "call":
			resolvedAddress, err := resolveStepContractAddress(step.ContractAddress, defaultContractAddress, values)
			if err != nil {
				return nil, fmt.Errorf("step %s contract address: %w", step.Name, err)
			}

			resolvedParams, err := resolvePlanValue(step.Params, values)
			if err != nil {
				return nil, fmt.Errorf("step %s params: %w", step.Name, err)
			}

			params, ok := resolvedParams.([]interface{})
			if resolvedParams == nil {
				params = []interface{}{}
				ok = true
			}
			if !ok {
				return nil, fmt.Errorf("step %s params must resolve to array", step.Name)
			}

			result, err := CallReadOnlyMethod(ctx, client, &MethodCall{
				ContractAddress: resolvedAddress,
				MethodSignature: step.MethodSignature,
				MethodABI:       step.MethodABI,
				Params:          params,
				ExpectRevert:    step.ExpectRevert,
				ExpectedError:   step.ExpectedError,
			})
			if err != nil {
				return nil, fmt.Errorf("step %s call failed: %w", step.Name, err)
			}

			values[step.Name] = result.NormalizedValue
			results[step.Name] = result
		case "calc":
			value, err := executeCalcStep(step, values)
			if err != nil {
				return nil, fmt.Errorf("step %s calc failed: %w", step.Name, err)
			}
			values[step.Name] = value
			results[step.Name] = callResultFromValue(value)
		default:
			return nil, fmt.Errorf("step %s has unsupported kind: %s", step.Name, step.Kind)
		}
	}

	finalStep := plan.Steps[len(plan.Steps)-1].Name
	if strings.TrimSpace(plan.ResultRef) == "" || strings.TrimSpace(plan.ResultRef) == finalStep {
		return results[finalStep], nil
	}

	finalValue, err := resolveReference(plan.ResultRef, values)
	if err != nil {
		return nil, fmt.Errorf("resolve result_ref: %w", err)
	}

	return callResultFromValue(finalValue), nil
}

func executeCalcStep(step QueryPlanStep, values map[string]interface{}) (interface{}, error) {
	resolvedArgs, err := resolvePlanValue(step.Args, values)
	if err != nil {
		return nil, err
	}

	args, ok := resolvedArgs.([]interface{})
	if resolvedArgs == nil {
		args = []interface{}{}
		ok = true
	}
	if !ok {
		return nil, fmt.Errorf("calc args must resolve to array")
	}

	switch step.Op {
	case "euler_borrow_apy":
		if len(args) != 1 {
			return nil, fmt.Errorf("euler_borrow_apy expects 1 arg")
		}
		return calculateEulerBorrowAPY(args[0])
	case "euler_supply_apy":
		if len(args) != 4 {
			return nil, fmt.Errorf("euler_supply_apy expects 4 args")
		}
		return calculateEulerSupplyAPY(args[0], args[1], args[2], args[3])
	case "morpho_rate_to_apy":
		if len(args) != 1 {
			return nil, fmt.Errorf("morpho_rate_to_apy expects 1 arg")
		}
		return calculateMorphoRateToAPY(args[0])
	case "morpho_supply_apy":
		if len(args) != 4 {
			return nil, fmt.Errorf("morpho_supply_apy expects 4 args")
		}
		return calculateMorphoSupplyAPY(args[0], args[1], args[2], args[3])
	case "sqrt_price_x96_to_price":
		if len(args) != 3 {
			return nil, fmt.Errorf("sqrt_price_x96_to_price expects 3 args")
		}
		return calculateSqrtPriceX96ToPrice(args[0], args[1], args[2])
	case "reserve_ratio_to_price":
		if len(args) != 4 {
			return nil, fmt.Errorf("reserve_ratio_to_price expects 4 args")
		}
		return calculateReserveRatioToPrice(args[0], args[1], args[2], args[3])
	case "uniswap_v4_slot0_to_price":
		if len(args) != 3 {
			return nil, fmt.Errorf("uniswap_v4_slot0_to_price expects 3 args")
		}
		return calculateUniswapV4Slot0ToPrice(args[0], args[1], args[2])
	default:
		return nil, fmt.Errorf("unsupported calc op: %s", step.Op)
	}
}

func calculateEulerBorrowAPY(borrowSPYRaw interface{}) (string, error) {
	borrowSPY, err := parseBigInt(borrowSPYRaw)
	if err != nil {
		return "", fmt.Errorf("parse borrowSPY: %w", err)
	}

	base := new(big.Int).Add(new(big.Int).Set(borrowSPY), eulerScale)
	apy := fixedPointPow(base, eulerSecondsPerYear, eulerScale)
	apy.Sub(apy, eulerScale)
	if apy.Sign() < 0 {
		apy.SetInt64(0)
	}

	return apy.String(), nil
}

func calculateEulerSupplyAPY(borrowAPYRaw, cashRaw, borrowsRaw, interestFeeRaw interface{}) (string, error) {
	borrowAPY, err := parseBigInt(borrowAPYRaw)
	if err != nil {
		return "", fmt.Errorf("parse borrowAPY: %w", err)
	}
	cash, err := parseBigInt(cashRaw)
	if err != nil {
		return "", fmt.Errorf("parse cash: %w", err)
	}
	borrows, err := parseBigInt(borrowsRaw)
	if err != nil {
		return "", fmt.Errorf("parse borrows: %w", err)
	}
	interestFee, err := parseBigInt(interestFeeRaw)
	if err != nil {
		return "", fmt.Errorf("parse interestFee: %w", err)
	}

	totalAssets := new(big.Int).Add(new(big.Int).Set(cash), borrows)
	if totalAssets.Sign() == 0 {
		return "0", nil
	}

	feeShare := new(big.Int).Sub(new(big.Int).Set(eulerConfigScale), interestFee)
	if feeShare.Sign() < 0 {
		return "", fmt.Errorf("interestFee exceeds config scale")
	}

	result := new(big.Int).Mul(new(big.Int).Set(borrowAPY), borrows)
	result.Mul(result, feeShare)
	result.Div(result, totalAssets)
	result.Div(result, eulerConfigScale)

	return result.String(), nil
}

func calculateMorphoRateToAPY(rateRaw interface{}) (string, error) {
	rate, err := parseBigInt(rateRaw)
	if err != nil {
		return "", fmt.Errorf("parse rate: %w", err)
	}

	return morphoTaylorCompounded(rate, morphoSecondsPerYear).String(), nil
}

func calculateMorphoSupplyAPY(borrowRateRaw, totalBorrowAssetsRaw, totalSupplyAssetsRaw, feeRaw interface{}) (string, error) {
	borrowRate, err := parseBigInt(borrowRateRaw)
	if err != nil {
		return "", fmt.Errorf("parse borrowRate: %w", err)
	}
	totalBorrowAssets, err := parseBigInt(totalBorrowAssetsRaw)
	if err != nil {
		return "", fmt.Errorf("parse totalBorrowAssets: %w", err)
	}
	totalSupplyAssets, err := parseBigInt(totalSupplyAssetsRaw)
	if err != nil {
		return "", fmt.Errorf("parse totalSupplyAssets: %w", err)
	}
	fee, err := parseBigInt(feeRaw)
	if err != nil {
		return "", fmt.Errorf("parse fee: %w", err)
	}
	if totalSupplyAssets.Sign() == 0 {
		return "0", nil
	}
	if fee.Cmp(morphoWAD) > 0 {
		return "", fmt.Errorf("fee exceeds WAD")
	}

	utilization := morphoWMulOrDiv(totalBorrowAssets, morphoWAD, totalSupplyAssets, false)
	supplyRate := morphoWMulOrDiv(borrowRate, utilization, morphoWAD, false)
	feeShare := new(big.Int).Sub(new(big.Int).Set(morphoWAD), fee)
	supplyRate = morphoWMulOrDiv(supplyRate, feeShare, morphoWAD, true)

	return morphoTaylorCompounded(supplyRate, morphoSecondsPerYear).String(), nil
}

func calculateSqrtPriceX96ToPrice(sqrtPriceX96Raw, token0DecimalsRaw, token1DecimalsRaw interface{}) (string, error) {
	sqrtPriceX96, err := parseBigInt(sqrtPriceX96Raw)
	if err != nil {
		return "", fmt.Errorf("parse sqrtPriceX96: %w", err)
	}
	token0Decimals, err := parseBigInt(token0DecimalsRaw)
	if err != nil {
		return "", fmt.Errorf("parse token0 decimals: %w", err)
	}
	token1Decimals, err := parseBigInt(token1DecimalsRaw)
	if err != nil {
		return "", fmt.Errorf("parse token1 decimals: %w", err)
	}
	if !token0Decimals.IsInt64() || !token1Decimals.IsInt64() || token0Decimals.Sign() < 0 || token1Decimals.Sign() < 0 {
		return "", fmt.Errorf("token decimals must be non-negative integers")
	}
	if sqrtPriceX96.Sign() == 0 {
		return "0", nil
	}

	numerator := new(big.Int).Mul(new(big.Int).Set(sqrtPriceX96), sqrtPriceX96)
	numerator.Mul(numerator, new(big.Int).Set(morphoWAD))

	denominator := new(big.Int).Set(sqrtPriceX96Q192)
	decimalDelta := token0Decimals.Int64() - token1Decimals.Int64()
	switch {
	case decimalDelta > 0:
		numerator.Mul(numerator, tenPow(decimalDelta))
	case decimalDelta < 0:
		denominator.Mul(denominator, tenPow(-decimalDelta))
	}

	return numerator.Div(numerator, denominator).String(), nil
}

func calculateReserveRatioToPrice(reserve0Raw, reserve1Raw, token0DecimalsRaw, token1DecimalsRaw interface{}) (string, error) {
	reserve0, err := parseBigInt(reserve0Raw)
	if err != nil {
		return "", fmt.Errorf("parse reserve0: %w", err)
	}
	reserve1, err := parseBigInt(reserve1Raw)
	if err != nil {
		return "", fmt.Errorf("parse reserve1: %w", err)
	}
	token0Decimals, err := parseBigInt(token0DecimalsRaw)
	if err != nil {
		return "", fmt.Errorf("parse token0 decimals: %w", err)
	}
	token1Decimals, err := parseBigInt(token1DecimalsRaw)
	if err != nil {
		return "", fmt.Errorf("parse token1 decimals: %w", err)
	}
	if !token0Decimals.IsInt64() || !token1Decimals.IsInt64() || token0Decimals.Sign() < 0 || token1Decimals.Sign() < 0 {
		return "", fmt.Errorf("token decimals must be non-negative integers")
	}
	if reserve0.Sign() == 0 {
		return "0", nil
	}

	numerator := new(big.Int).Mul(new(big.Int).Set(reserve1), new(big.Int).Set(morphoWAD))
	denominator := new(big.Int).Set(reserve0)

	decimalDelta := token0Decimals.Int64() - token1Decimals.Int64()
	switch {
	case decimalDelta > 0:
		numerator.Mul(numerator, tenPow(decimalDelta))
	case decimalDelta < 0:
		denominator.Mul(denominator, tenPow(-decimalDelta))
	}

	return numerator.Div(numerator, denominator).String(), nil
}

func calculateUniswapV4Slot0ToPrice(slot0Raw, token0DecimalsRaw, token1DecimalsRaw interface{}) (string, error) {
	slot0Hex, ok := slot0Raw.(string)
	if !ok {
		return "", fmt.Errorf("slot0 must be bytes32 hex string")
	}
	sqrtPriceX96, err := extractUniswapV4SqrtPriceX96(slot0Hex)
	if err != nil {
		return "", err
	}
	return calculateSqrtPriceX96ToPrice(sqrtPriceX96, token0DecimalsRaw, token1DecimalsRaw)
}

func extractUniswapV4SqrtPriceX96(slot0Hex string) (*big.Int, error) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(slot0Hex), "0x")
	decoded, err := hex.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("decode slot0 bytes32: %w", err)
	}
	if len(decoded) != 32 {
		return nil, fmt.Errorf("slot0 must be 32 bytes, got %d", len(decoded))
	}

	// Uniswap V4 packs sqrtPriceX96 into the low 160 bits of slot0.
	return new(big.Int).SetBytes(decoded[12:]), nil
}

func morphoTaylorCompounded(rate *big.Int, elapsed uint64) *big.Int {
	firstTerm := new(big.Int).Mul(new(big.Int).Set(rate), new(big.Int).SetUint64(elapsed))
	secondTerm := mulDivDown(firstTerm, firstTerm, new(big.Int).Mul(big.NewInt(2), morphoWAD))
	thirdTerm := mulDivDown(secondTerm, firstTerm, new(big.Int).Mul(big.NewInt(3), morphoWAD))

	result := new(big.Int).Add(firstTerm, secondTerm)
	result.Add(result, thirdTerm)
	if result.Sign() < 0 {
		return big.NewInt(0)
	}
	return result
}

func morphoWMulOrDiv(left, right, divisor *big.Int, roundUp bool) *big.Int {
	if roundUp {
		return mulDivUp(left, right, divisor)
	}
	return mulDivDown(left, right, divisor)
}

func mulDivDown(left, right, divisor *big.Int) *big.Int {
	result := new(big.Int).Mul(left, right)
	result.Div(result, divisor)
	return result
}

func mulDivUp(left, right, divisor *big.Int) *big.Int {
	result := new(big.Int).Mul(left, right)
	if divisor.Sign() == 0 {
		return result
	}
	adjustment := new(big.Int).Sub(new(big.Int).Set(divisor), big.NewInt(1))
	result.Add(result, adjustment)
	result.Div(result, divisor)
	return result
}

func fixedPointPow(base *big.Int, exponent uint64, scalar *big.Int) *big.Int {
	if exponent == 0 {
		return new(big.Int).Set(scalar)
	}

	half := new(big.Int).Div(new(big.Int).Set(scalar), big.NewInt(2))
	x := new(big.Int).Set(base)
	var z *big.Int
	if exponent%2 == 0 {
		z = new(big.Int).Set(scalar)
	} else {
		z = new(big.Int).Set(base)
	}

	for exponent /= 2; exponent > 0; exponent /= 2 {
		x = roundedMulDiv(x, x, scalar, half)
		if exponent%2 != 0 {
			z = roundedMulDiv(z, x, scalar, half)
		}
	}

	return z
}

func roundedMulDiv(left, right, divisor, half *big.Int) *big.Int {
	result := new(big.Int).Mul(left, right)
	result.Add(result, half)
	result.Div(result, divisor)
	return result
}

func tenPow(exponent int64) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(exponent), nil)
}

func callResultFromValue(value interface{}) *CallResult {
	return &CallResult{
		DecodedValue:    value,
		NormalizedValue: value,
		StringValue:     formatResolvedValue(value),
	}
}

func resolveStepContractAddress(raw interface{}, defaultAddress string, values map[string]interface{}) (string, error) {
	if raw == nil {
		return defaultAddress, nil
	}

	resolved, err := resolvePlanValue(raw, values)
	if err != nil {
		return "", err
	}

	address, ok := resolved.(string)
	if !ok || strings.TrimSpace(address) == "" {
		return "", fmt.Errorf("resolved contract address must be string")
	}

	return address, nil
}

func resolvePlanValue(raw interface{}, values map[string]interface{}) (interface{}, error) {
	switch typed := raw.(type) {
	case nil:
		return nil, nil
	case []interface{}:
		resolved := make([]interface{}, len(typed))
		for index, item := range typed {
			value, err := resolvePlanValue(item, values)
			if err != nil {
				return nil, err
			}
			resolved[index] = value
		}
		return resolved, nil
	case map[string]interface{}:
		if len(typed) == 1 {
			if ref, ok := typed["$ref"]; ok {
				refString, ok := ref.(string)
				if !ok {
					return nil, fmt.Errorf("$ref must be string")
				}
				return resolveReference(refString, values)
			}
		}
		resolved := make(map[string]interface{}, len(typed))
		for key, item := range typed {
			value, err := resolvePlanValue(item, values)
			if err != nil {
				return nil, err
			}
			resolved[key] = value
		}
		return resolved, nil
	default:
		return raw, nil
	}
}

func resolveReference(ref string, values map[string]interface{}) (interface{}, error) {
	parts := strings.Split(ref, ".")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return nil, fmt.Errorf("invalid ref: %s", ref)
	}

	current, ok := values[parts[0]]
	if !ok {
		return nil, fmt.Errorf("unknown ref root: %s", parts[0])
	}

	for _, part := range parts[1:] {
		next, err := walkResolvedValue(current, part)
		if err != nil {
			return nil, err
		}
		current = next
	}

	return current, nil
}

func walkResolvedValue(current interface{}, part string) (interface{}, error) {
	switch typed := current.(type) {
	case map[string]interface{}:
		value, ok := typed[part]
		if !ok {
			return nil, fmt.Errorf("field %s not found", part)
		}
		return value, nil
	case []interface{}:
		return nil, fmt.Errorf("array access is not supported in ref path: %s", part)
	default:
		return nil, fmt.Errorf("cannot access %s on %T", part, current)
	}
}

func formatResolvedValue(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprintf("%v", typed)
		}
		return string(data)
	}
}

func mustBigInt(raw string) *big.Int {
	value := new(big.Int)
	if _, ok := value.SetString(raw, 10); !ok {
		panic("invalid big int constant: " + raw)
	}
	return value
}
