package monitor

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
)

const (
	dexTxPresetMarkerPrefix          = "dex_tx:"
	balancerPoolMetadataABI          = `[{"name":"getVault","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"address"}]},{"name":"getPoolId","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"bytes32"}]}]`
	curveTokenExchangeSignature      = "TokenExchange(address,int128,uint256,int128,uint256)"
	curveTokenExchangeUnderSignature = "TokenExchangeUnderlying(address,int128,uint256,int128,uint256)"
	curveNGExchangeSignature         = "TokenExchange(address,uint256,uint256,uint256,uint256)"
	curveNGExchangeUnderSignature    = "TokenExchangeUnderlying(address,uint256,uint256,uint256,uint256)"
)

var (
	dexV2SwapTopic      = crypto.Keccak256Hash([]byte("Swap(address,uint256,uint256,uint256,uint256,address)"))
	dexV3SwapTopic      = crypto.Keccak256Hash([]byte("Swap(address,address,int256,int256,uint160,uint128,int24)"))
	dexCurveTradeTopics = []common.Hash{
		crypto.Keccak256Hash([]byte(curveTokenExchangeSignature)),
		crypto.Keccak256Hash([]byte(curveTokenExchangeUnderSignature)),
		crypto.Keccak256Hash([]byte(curveNGExchangeSignature)),
		crypto.Keccak256Hash([]byte(curveNGExchangeUnderSignature)),
	}
	dexBalancerSwapTopic = crypto.Keccak256Hash([]byte("Swap(bytes32,address,address,uint256,uint256)"))
)

type dexTradeRef struct {
	BlockNumber int64
	TxHash      string
}

func detectDEXTxPresetKind(config *models.MonitorConfig) (string, bool) {
	if config == nil || config.MonitorType != string(models.MonitorTypeTransaction) {
		return "", false
	}

	marker := strings.TrimSpace(config.MethodSignature)
	if strings.HasPrefix(marker, dexTxPresetMarkerPrefix) {
		kind := strings.TrimPrefix(marker, dexTxPresetMarkerPrefix)
		switch kind {
		case "uniswap_tx", "uniswap_v2_tx", "pancake_tx", "baseswap_tx", "alienbase_tx", "aerodrome_tx", "velodrome_tx", "curve_tx", "fluid_tx", "balancer_tx":
			return kind, true
		default:
			return "", false
		}
	}

	switch {
	case strings.Contains(config.Name, "Uniswap V3 Pool 交易"):
		return "uniswap_tx", true
	case strings.Contains(config.Name, "Uniswap V2 Pair 交易"):
		return "uniswap_v2_tx", true
	case strings.Contains(config.Name, "Pancake Pool 交易"):
		return "pancake_tx", true
	case strings.Contains(config.Name, "BaseSwap Pool 交易"):
		return "baseswap_tx", true
	case strings.Contains(config.Name, "AlienBase Pool 交易"):
		return "alienbase_tx", true
	case strings.Contains(config.Name, "Aerodrome Pool 交易"):
		return "aerodrome_tx", true
	case strings.Contains(config.Name, "Velodrome Pool 交易"):
		return "velodrome_tx", true
	case strings.Contains(config.Name, "Curve Pool 交易"):
		return "curve_tx", true
	case strings.Contains(config.Name, "Fluid Pool 交易"):
		return "fluid_tx", true
	case strings.Contains(config.Name, "Balancer Pool 交易"):
		return "balancer_tx", true
	default:
		return "", false
	}
}

func (m *TransactionMonitor) checkDEXTrades(ctx context.Context, kind string, fromBlock, toBlock int64) error {
	trades, err := m.loadDEXTradeRefs(ctx, kind, fromBlock, toBlock)
	if err != nil {
		return err
	}
	if len(trades) == 0 {
		return nil
	}

	priceValue, err := m.loadDEXPoolPrice(ctx, kind)
	if err != nil {
		m.log.Warn("Failed to load DEX pool price for transaction alert",
			zap.String("kind", kind),
			zap.String("target", m.config.TargetAddress),
			zap.Error(err),
		)
		priceValue = ""
	}
	if strings.TrimSpace(priceValue) != "" {
		m.config.LastValue = priceValue
	}

	for _, trade := range trades {
		lines := []string{"检测到 DEX 池交易"}
		if strings.TrimSpace(priceValue) != "" {
			lines = append(lines, fmt.Sprintf("最新池价: %s", priceValue))
		}

		queued := m.alertQueue.Push(&models.Alert{
			MonitorConfigID: m.config.ID,
			UserID:          m.config.UserID,
			AlertType:       "transaction",
			Title:           fmt.Sprintf("检测到交易 - %s", m.config.Name),
			Message:         strings.Join(lines, "\n"),
			BlockNumber:     trade.BlockNumber,
			TransactionHash: trade.TxHash,
		})
		if !queued {
			m.log.Warn("Alert queue full", zap.Int64("config_id", m.config.ID))
		}
	}

	return nil
}

func (m *TransactionMonitor) loadDEXTradeRefs(ctx context.Context, kind string, fromBlock, toBlock int64) ([]dexTradeRef, error) {
	switch kind {
	case "balancer_tx":
		return m.loadBalancerTradeRefs(ctx, fromBlock, toBlock)
	case "curve_tx":
		return m.loadTradeRefsByAddressAndTopics(ctx, m.config.TargetAddress, dexCurveTradeTopics, fromBlock, toBlock)
	case "fluid_tx":
		return m.loadTradeRefsByAddressAndTopics(ctx, m.config.TargetAddress, nil, fromBlock, toBlock)
	case "uniswap_v2_tx":
		return m.loadTradeRefsByAddressAndTopics(ctx, m.config.TargetAddress, []common.Hash{dexV2SwapTopic}, fromBlock, toBlock)
	default:
		return m.loadTradeRefsByAddressAndTopics(ctx, m.config.TargetAddress, []common.Hash{dexV3SwapTopic}, fromBlock, toBlock)
	}
}

func (m *TransactionMonitor) loadTradeRefsByAddressAndTopics(ctx context.Context, address string, topics []common.Hash, fromBlock, toBlock int64) ([]dexTradeRef, error) {
	query := ethereum.FilterQuery{
		FromBlock: big.NewInt(fromBlock),
		ToBlock:   big.NewInt(toBlock),
		Addresses: []common.Address{common.HexToAddress(address)},
	}
	if len(topics) > 0 {
		query.Topics = [][]common.Hash{topics}
	}

	logs, err := m.client.FilterLogs(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("filter dex trade logs: %w", err)
	}
	return uniqueDEXTradeRefs(logs), nil
}

func (m *TransactionMonitor) loadBalancerTradeRefs(ctx context.Context, fromBlock, toBlock int64) ([]dexTradeRef, error) {
	vaultAddress, poolID, err := m.loadBalancerPoolMetadata(ctx)
	if err != nil {
		return nil, err
	}

	logs, err := m.client.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: big.NewInt(fromBlock),
		ToBlock:   big.NewInt(toBlock),
		Addresses: []common.Address{common.HexToAddress(vaultAddress)},
		Topics: [][]common.Hash{
			{dexBalancerSwapTopic},
			{common.HexToHash(poolID)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("filter balancer swap logs: %w", err)
	}
	return uniqueDEXTradeRefs(logs), nil
}

func (m *TransactionMonitor) loadBalancerPoolMetadata(ctx context.Context) (string, string, error) {
	vaultResult, err := contract.CallReadOnlyMethod(ctx, m.client.Client(), &contract.MethodCall{
		ContractAddress: m.config.TargetAddress,
		MethodSignature: "getVault()",
		MethodABI:       balancerPoolMetadataABI,
	})
	if err != nil {
		return "", "", fmt.Errorf("load balancer vault: %w", err)
	}
	vaultAddress, ok := vaultResult.NormalizedValue.(string)
	if !ok || strings.TrimSpace(vaultAddress) == "" {
		return "", "", fmt.Errorf("unexpected balancer vault result: %T", vaultResult.NormalizedValue)
	}

	poolIDResult, err := contract.CallReadOnlyMethod(ctx, m.client.Client(), &contract.MethodCall{
		ContractAddress: m.config.TargetAddress,
		MethodSignature: "getPoolId()",
		MethodABI:       balancerPoolMetadataABI,
	})
	if err != nil {
		return "", "", fmt.Errorf("load balancer pool id: %w", err)
	}
	poolID, ok := poolIDResult.NormalizedValue.(string)
	if !ok || strings.TrimSpace(poolID) == "" {
		return "", "", fmt.Errorf("unexpected balancer pool id result: %T", poolIDResult.NormalizedValue)
	}

	return vaultAddress, poolID, nil
}

func (m *TransactionMonitor) loadDEXPoolPrice(ctx context.Context, kind string) (string, error) {
	var (
		queryPlan string
		err       error
	)

	switch kind {
	case "uniswap_tx":
		queryPlan, err = contract.BuildUniswapPoolPriceQueryPlan(m.config.TargetAddress)
	case "uniswap_v2_tx":
		queryPlan, err = contract.BuildUniswapV2PairPriceQueryPlan(m.config.TargetAddress)
	case "pancake_tx":
		queryPlan, err = contract.BuildPancakePoolPriceQueryPlan(m.config.TargetAddress)
	case "baseswap_tx":
		queryPlan, err = contract.BuildBaseSwapPoolPriceQueryPlan(m.config.TargetAddress)
	case "alienbase_tx":
		queryPlan, err = contract.BuildAlienBasePoolPriceQueryPlan(m.config.TargetAddress)
	case "aerodrome_tx":
		queryPlan, err = contract.BuildAerodromePoolPriceQueryPlan(m.config.TargetAddress)
	case "velodrome_tx":
		queryPlan, err = contract.BuildVelodromePoolPriceQueryPlan(m.config.TargetAddress)
	case "curve_tx":
		queryPlan, err = contract.BuildCurvePoolPriceQueryPlan(m.config.TargetAddress)
	case "fluid_tx":
		queryPlan, err = contract.BuildFluidPoolPriceQueryPlan(m.config.TargetAddress)
	case "balancer_tx":
		queryPlan, err = contract.BuildBalancerPoolPriceQueryPlan(m.config.TargetAddress)
	default:
		return "", fmt.Errorf("unsupported dex tx preset kind: %s", kind)
	}
	if err != nil {
		return "", err
	}

	result, err := contract.ExecuteQueryPlan(ctx, m.client.Client(), m.config.TargetAddress, queryPlan)
	if err != nil {
		return "", fmt.Errorf("execute dex pool price query plan: %w", err)
	}
	return result.StringValue, nil
}

func uniqueDEXTradeRefs(logs []types.Log) []dexTradeRef {
	refs := make([]dexTradeRef, 0, len(logs))
	seen := make(map[string]struct{}, len(logs))
	for _, currentLog := range logs {
		txHash := currentLog.TxHash.Hex()
		if txHash == "" {
			continue
		}
		if _, ok := seen[txHash]; ok {
			continue
		}
		seen[txHash] = struct{}{}
		refs = append(refs, dexTradeRef{
			BlockNumber: int64(currentLog.BlockNumber),
			TxHash:      txHash,
		})
	}
	return refs
}
