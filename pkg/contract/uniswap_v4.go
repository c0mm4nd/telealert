package contract

import (
	"bytes"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

const uniswapV4ExtsloadABI = `[{"name":"extsload","type":"function","stateMutability":"view","inputs":[{"name":"slot","type":"bytes32"}],"outputs":[{"name":"value","type":"bytes32"}]}]`

var uniswapV4PoolManagers = map[int64]string{
	1:     "0x000000000004444c5dc75cB358380D2e3dE08A90",
	10:    "0x9a13F98Cb987694C9F086b1F5eB990EeA8264Ec3",
	56:    "0x28e2Ea090877bF75740558f6BFB36A5ffeE9e9dF",
	130:   "0x1f98400000000000000000000000000000000004",
	137:   "0x67366782805870060151383F4BbFF9daB53e5cD6",
	8453:  "0x498581fF718922c3f8e6A244956aF099B2652b2b",
	81457: "0x1631559198A9E474033433B2958DAbc135Ab6446",
	42161: "0x360E68faCcca8cA495c1B759Fd9EEe466db9FB32",
	43114: "0x06380C0e0912312B5150364B9DC4542BA0DbBc85",
}

var uniswapV4ZeroAddress = common.Address{}.Hex()

type UniswapV4PoolKey struct {
	Currency0   string
	Currency1   string
	Fee         uint32
	TickSpacing int32
	Hooks       string
}

func UniswapV4PoolManager(chainID int64) (string, bool) {
	address, ok := uniswapV4PoolManagers[chainID]
	return address, ok
}

func ParseUniswapV4PoolKey(input string) (*UniswapV4PoolKey, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(input), "，", ",")
	parts := strings.Split(normalized, ",")
	if len(parts) == 4 {
		parts = append(parts, uniswapV4ZeroAddress)
	}
	if len(parts) != 5 {
		return nil, fmt.Errorf("请输入 currency0,currency1,fee,tickSpacing,hooks；hooks 可省略为 0x0000000000000000000000000000000000000000")
	}

	currency0, err := normalizePresetAddress(parts[0], "currency0")
	if err != nil {
		return nil, err
	}
	currency1, err := normalizePresetAddress(parts[1], "currency1")
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(currency0, currency1) {
		return nil, fmt.Errorf("currency0 和 currency1 不能相同")
	}
	if strings.EqualFold(currency0, uniswapV4ZeroAddress) || strings.EqualFold(currency1, uniswapV4ZeroAddress) {
		return nil, fmt.Errorf("当前暂不支持原生币 V4 Pool，请输入 ERC-20 地址")
	}

	fee, err := strconv.ParseUint(strings.TrimSpace(parts[2]), 0, 24)
	if err != nil {
		return nil, fmt.Errorf("fee 格式不正确，请输入 uint24")
	}

	tickSpacing, err := strconv.ParseInt(strings.TrimSpace(parts[3]), 0, 32)
	if err != nil {
		return nil, fmt.Errorf("tickSpacing 格式不正确，请输入 int24")
	}
	if tickSpacing < -(1<<23) || tickSpacing > (1<<23)-1 {
		return nil, fmt.Errorf("tickSpacing 超出 int24 范围")
	}

	hooks, err := normalizePresetAddress(parts[4], "hooks")
	if err != nil {
		return nil, err
	}

	if bytes.Compare(common.HexToAddress(currency0).Bytes(), common.HexToAddress(currency1).Bytes()) > 0 {
		currency0, currency1 = currency1, currency0
	}

	return &UniswapV4PoolKey{
		Currency0:   currency0,
		Currency1:   currency1,
		Fee:         uint32(fee),
		TickSpacing: int32(tickSpacing),
		Hooks:       hooks,
	}, nil
}

func (k *UniswapV4PoolKey) CanonicalString() string {
	if k == nil {
		return ""
	}
	return fmt.Sprintf("%s,%s,%d,%d,%s", k.Currency0, k.Currency1, k.Fee, k.TickSpacing, k.Hooks)
}

func (k *UniswapV4PoolKey) PoolID() (string, error) {
	if k == nil {
		return "", fmt.Errorf("pool key is nil")
	}

	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return "", fmt.Errorf("build address ABI type: %w", err)
	}
	uint24Type, err := abi.NewType("uint24", "", nil)
	if err != nil {
		return "", fmt.Errorf("build uint24 ABI type: %w", err)
	}
	int24Type, err := abi.NewType("int24", "", nil)
	if err != nil {
		return "", fmt.Errorf("build int24 ABI type: %w", err)
	}

	args := abi.Arguments{
		{Type: addressType},
		{Type: addressType},
		{Type: uint24Type},
		{Type: int24Type},
		{Type: addressType},
	}

	encoded, err := args.Pack(
		common.HexToAddress(k.Currency0),
		common.HexToAddress(k.Currency1),
		new(big.Int).SetUint64(uint64(k.Fee)),
		big.NewInt(int64(k.TickSpacing)),
		common.HexToAddress(k.Hooks),
	)
	if err != nil {
		return "", fmt.Errorf("encode pool key: %w", err)
	}

	return crypto.Keccak256Hash(encoded).Hex(), nil
}

func BuildUniswapV4PoolPriceQueryPlan(poolManager string, poolID string, currency0 string, currency1 string) (string, error) {
	poolManager, err := normalizePresetAddress(poolManager, "pool manager")
	if err != nil {
		return "", err
	}
	poolID, err = normalizeUniswapV4PoolID(poolID)
	if err != nil {
		return "", err
	}
	currency0, err = normalizePresetAddress(currency0, "currency0")
	if err != nil {
		return "", err
	}
	currency1, err = normalizePresetAddress(currency1, "currency1")
	if err != nil {
		return "", err
	}
	if strings.EqualFold(currency0, uniswapV4ZeroAddress) || strings.EqualFold(currency1, uniswapV4ZeroAddress) {
		return "", fmt.Errorf("当前暂不支持原生币 V4 Pool，请输入 ERC-20 地址")
	}

	stateSlot, err := uniswapV4PoolStateSlot(poolID)
	if err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "slot0_raw",
				MethodSignature: "extsload(bytes32)",
				MethodABI:       uniswapV4ExtsloadABI,
				Params:          []interface{}{stateSlot},
			},
			{
				Name:            "token0_decimals",
				ContractAddress: currency0,
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Name:            "token1_decimals",
				ContractAddress: currency1,
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Kind: "calc",
				Name: "price",
				Op:   "uniswap_v4_slot0_to_price",
				Args: []interface{}{
					map[string]interface{}{"$ref": "slot0_raw"},
					map[string]interface{}{"$ref": "token0_decimals"},
					map[string]interface{}{"$ref": "token1_decimals"},
				},
			},
		},
		ResultRef: "price",
	}

	return marshalQueryPlan(plan, "Uniswap V4 pool")
}

func BuildUniswapV4PoolPriceQueryPlanForChain(chainID int64, input string) (string, string, string, string, error) {
	poolManager, ok := UniswapV4PoolManager(chainID)
	if !ok {
		return "", "", "", "", fmt.Errorf("当前链暂不支持 Uniswap V4 预设")
	}

	key, err := ParseUniswapV4PoolKey(input)
	if err != nil {
		return "", "", "", "", err
	}

	poolID, err := key.PoolID()
	if err != nil {
		return "", "", "", "", err
	}

	queryPlan, err := BuildUniswapV4PoolPriceQueryPlan(poolManager, poolID, key.Currency0, key.Currency1)
	if err != nil {
		return "", "", "", "", err
	}

	return poolManager, queryPlan, key.CanonicalString(), poolID, nil
}

func normalizeUniswapV4PoolID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	decoded, err := hexutil.Decode(trimmed)
	if err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("poolId 格式不正确，请输入有效的 bytes32")
	}
	return common.BytesToHash(decoded).Hex(), nil
}

func uniswapV4PoolStateSlot(poolID string) (string, error) {
	poolHash := common.HexToHash(poolID)
	slotHash := common.BigToHash(big.NewInt(6))
	return crypto.Keccak256Hash(poolHash.Bytes(), slotHash.Bytes()).Hex(), nil
}
