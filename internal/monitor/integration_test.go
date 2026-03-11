package monitor

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/internal/testutil"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/ethereum/go-ethereum/core/types"
	"go.uber.org/zap"
)

const (
	ethereumChainID        = int64(1)
	usdcMainnetAddress     = "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	wethMainnetAddress     = "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2"
	vitalikMainnetAddress  = "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045"
	uniswapV3PoolAddress   = "0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640"
	balancerPoolAddress    = "0xa13A9247ea42D743238089903570127DdA72fE44"
	transferEventSignature = "Transfer(address,address,uint256)"
	wethApproveABI         = `[{"name":"approve","type":"function","stateMutability":"nonpayable","inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}]`
	usdcPauseABI           = `[{"name":"pause","type":"function","stateMutability":"nonpayable","inputs":[],"outputs":[]}]`
)

func TestStateMonitorCheck_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)
	methodABI, err := contract.BuildReadOnlyMethodABI("totalSupply()", "uint256")
	if err != nil {
		t.Fatalf("build method abi: %v", err)
	}

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "real state monitor",
		TargetAddress:      usdcMainnetAddress,
		MethodSignature:    "totalSupply()",
		MethodABI:          methodABI,
		ReturnType:         "uint256",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewStateMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := monitor.check(ctx); err != nil {
		t.Fatalf("state monitor check failed: %v", err)
	}
	if config.LastValue == "" {
		t.Fatal("expected state monitor to update last value")
	}
	if config.QueryCount != 1 {
		t.Fatalf("expected state monitor query count 1, got %d", config.QueryCount)
	}
	if queue.Len() == 0 {
		t.Fatal("expected state monitor to enqueue an alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestStateMonitorCheck_SimulatedWriteMethod_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "simulated write monitor",
		TargetAddress:      wethMainnetAddress,
		MethodSignature:    "approve(address,uint256)",
		MethodABI:          wethApproveABI,
		MethodParams:       []interface{}{"0x111111125421ca6dc452d289314280a0f8842a65", "1"},
		MethodFrom:         "0x000000000000000000000000000000000000dEaD",
		MethodValue:        "0",
		ReturnType:         "bool",
		ThresholdCondition: string(models.ThresholdEquals),
		ExpectedValue:      "true",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewStateMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := monitor.check(ctx); err != nil {
		t.Fatalf("simulated write monitor check failed: %v", err)
	}
	if config.LastValue != "true" {
		t.Fatalf("expected simulated write result true, got %s", config.LastValue)
	}
	if queue.Len() == 0 {
		t.Fatal("expected simulated write monitor to enqueue an alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestStateMonitorCheck_SimulatedWriteMethodWithoutOutputs_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "simulated write no outputs monitor",
		TargetAddress:      usdcMainnetAddress,
		MethodSignature:    "pause()",
		MethodABI:          usdcPauseABI,
		MethodFrom:         "0x000000000000000000000000000000000000dEaD",
		MethodValue:        "0",
		ReturnType:         "bool",
		ThresholdCondition: string(models.ThresholdEquals),
		ExpectedValue:      "false",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewStateMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := monitor.check(ctx); err != nil {
		t.Fatalf("simulated write no-output monitor check failed: %v", err)
	}
	if config.LastValue != "false" {
		t.Fatalf("expected simulated write result false, got %s", config.LastValue)
	}
	if queue.Len() == 0 {
		t.Fatal("expected simulated write no-output monitor to enqueue an alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestStateMonitorCheckErrorPersists_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)
	methodABI, err := contract.BuildReadOnlyMethodABI("definitelyMissingMethod()", "uint256")
	if err != nil {
		t.Fatalf("build missing method abi: %v", err)
	}

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "real state monitor error",
		TargetAddress:      usdcMainnetAddress,
		MethodSignature:    "definitelyMissingMethod()",
		MethodABI:          methodABI,
		ReturnType:         "uint256",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewStateMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err = monitor.check(ctx)
	if err == nil {
		t.Fatal("expected state monitor check to fail")
	}
	if queue.Len() != 0 {
		t.Fatalf("expected no alert on failed check, got %d", queue.Len())
	}
	assertRuntimeState(t, db, config, 0, "contract call failed")
}

func TestBalanceMonitorCheck_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeBalance),
		Name:               "real balance monitor",
		TargetAddress:      vitalikMainnetAddress,
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewBalanceMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := monitor.check(ctx); err != nil {
		t.Fatalf("balance monitor check failed: %v", err)
	}
	if config.LastBalance == "" {
		t.Fatal("expected balance monitor to update last balance")
	}
	if config.QueryCount != 1 {
		t.Fatalf("expected balance monitor query count 1, got %d", config.QueryCount)
	}
	if queue.Len() == 0 {
		t.Fatal("expected balance monitor to enqueue an alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestEventMonitorCheck_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	latestBlock, err := client.GetLatestBlockNumber(ctx)
	if err != nil {
		t.Fatalf("get latest block: %v", err)
	}
	if latestBlock < 20 {
		t.Fatalf("unexpected latest block number: %d", latestBlock)
	}

	config := &models.MonitorConfig{
		UserID:           user.ID,
		ChainID:          chainInfo.ChainID,
		MonitorType:      string(models.MonitorTypeEvent),
		Name:             "real event monitor",
		TargetAddress:    usdcMainnetAddress,
		EventSignature:   transferEventSignature,
		CheckInterval:    60,
		LastCheckedBlock: int64(latestBlock - 10),
		IsActive:         true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewEventMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	if err := monitor.check(ctx); err != nil {
		t.Fatalf("event monitor check failed: %v", err)
	}
	if config.LastCheckedBlock == 0 {
		t.Fatal("expected event monitor to update last checked block")
	}
	if config.QueryCount != 1 {
		t.Fatalf("expected event monitor query count 1, got %d", config.QueryCount)
	}
	if queue.Len() == 0 {
		t.Fatal("expected event monitor to enqueue at least one alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestTransactionMonitorCheck_RealRPC(t *testing.T) {
	db, client, chainInfo, queue, user := newMonitorDeps(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	latestBlock, err := client.GetLatestBlockNumber(ctx)
	if err != nil {
		t.Fatalf("get latest block: %v", err)
	}
	if latestBlock < 3 {
		t.Fatalf("unexpected latest block number: %d", latestBlock)
	}

	candidateBlockNumber := latestBlock - 1
	block, err := client.GetBlockByNumber(ctx, big.NewInt(int64(candidateBlockNumber)))
	if err != nil {
		t.Fatalf("get candidate block: %v", err)
	}

	targetAddress := firstIncomingTarget(t, block)
	config := &models.MonitorConfig{
		UserID:           user.ID,
		ChainID:          chainInfo.ChainID,
		MonitorType:      string(models.MonitorTypeTransaction),
		Name:             "real tx monitor",
		TargetAddress:    targetAddress,
		TxDirection:      models.TxDirectionIn,
		MinValue:         "0",
		CheckInterval:    60,
		LastCheckedBlock: int64(candidateBlockNumber - 1),
		IsActive:         true,
	}
	mustCreateConfig(t, db, config)

	monitor := NewTransactionMonitor(config, client, chainInfo, queue, db, zap.NewNop())
	if err := monitor.check(ctx); err != nil {
		t.Fatalf("transaction monitor check failed: %v", err)
	}
	if config.LastCheckedBlock == 0 {
		t.Fatal("expected transaction monitor to update last checked block")
	}
	if config.QueryCount != 1 {
		t.Fatalf("expected transaction monitor query count 1, got %d", config.QueryCount)
	}
	if queue.Len() == 0 {
		t.Fatal("expected transaction monitor to enqueue at least one alert")
	}
	assertRuntimeState(t, db, config, 1, "")
}

func TestTransactionMonitorCheck_DEXTrades_RealRPC(t *testing.T) {
	testCases := []struct {
		name     string
		target   string
		marker   string
		kind     string
		lookback int64
	}{
		{
			name:     "UniswapV3",
			target:   uniswapV3PoolAddress,
			marker:   "dex_tx:uniswap_tx",
			kind:     "uniswap_tx",
			lookback: 200,
		},
		{
			name:     "Balancer",
			target:   balancerPoolAddress,
			marker:   "dex_tx:balancer_tx",
			kind:     "balancer_tx",
			lookback: 5000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, client, chainInfo, queue, user := newMonitorDeps(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			latestBlock, err := client.GetLatestBlockNumber(ctx)
			if err != nil {
				t.Fatalf("get latest block: %v", err)
			}
			if latestBlock < uint64(tc.lookback+2) {
				t.Fatalf("unexpected latest block number: %d", latestBlock)
			}

			config := &models.MonitorConfig{
				UserID:           user.ID,
				ChainID:          chainInfo.ChainID,
				MonitorType:      string(models.MonitorTypeTransaction),
				Name:             "real dex tx monitor",
				TargetAddress:    tc.target,
				MethodSignature:  tc.marker,
				TxDirection:      models.TxDirectionBoth,
				MinValue:         "0",
				CheckInterval:    60,
				LastCheckedBlock: int64(latestBlock - uint64(tc.lookback)),
				IsActive:         true,
			}
			mustCreateConfig(t, db, config)

			monitor := NewTransactionMonitor(config, client, chainInfo, queue, db, zap.NewNop())
			refs, err := monitor.loadDEXTradeRefs(ctx, tc.kind, int64(latestBlock)-tc.lookback, int64(latestBlock))
			if err != nil {
				t.Fatalf("load recent dex trade refs: %v", err)
			}
			if len(refs) == 0 {
				t.Skipf("no recent dex trade refs found for %s in last %d blocks", tc.target, tc.lookback)
			}

			config.LastCheckedBlock = refs[0].BlockNumber - 1
			if err := monitor.check(ctx); err != nil {
				t.Fatalf("dex transaction monitor check failed: %v", err)
			}
			if config.LastCheckedBlock == 0 {
				t.Fatal("expected dex transaction monitor to update last checked block")
			}
			if config.QueryCount != 1 {
				t.Fatalf("expected dex transaction monitor query count 1, got %d", config.QueryCount)
			}
			if config.LastValue == "" {
				t.Fatal("expected dex transaction monitor to cache latest pool price")
			}
			if queue.Len() == 0 {
				t.Fatal("expected dex transaction monitor to enqueue at least one alert")
			}

			alertCtx, alertCancel := context.WithTimeout(context.Background(), time.Second)
			defer alertCancel()
			alertItem, ok := queue.Pop(alertCtx)
			if !ok || alertItem == nil {
				t.Fatal("expected queued dex transaction alert")
			}
			if !strings.Contains(alertItem.Message, "最新池价:") {
				t.Fatalf("expected dex transaction alert to include latest pool price, got %s", alertItem.Message)
			}
			assertRuntimeState(t, db, config, 1, "")
		})
	}
}

func newMonitorDeps(t *testing.T) (*storage.DB, *chain.Client, *models.Chain, *alert.Queue, *models.User) {
	t.Helper()
	db := testutil.NewTestDB(t)
	chainInfo := testutil.LoadChain(t, ethereumChainID)
	testutil.SeedChain(t, db, chainInfo)
	user := testutil.SeedUser(t, db, time.Now().UnixNano())
	chainMgr := testutil.NewRealChainManager(t, chainInfo)
	client, err := chainMgr.GetClient(chainInfo.ChainID)
	if err != nil {
		t.Fatalf("get chain client: %v", err)
	}
	queue := alert.NewQueue(256)
	return db, client, chainInfo, queue, user
}

func mustCreateConfig(t *testing.T, db *storage.DB, config *models.MonitorConfig) {
	t.Helper()
	if err := db.CreateMonitorConfig(config); err != nil {
		t.Fatalf("create monitor config: %v", err)
	}
}

func firstIncomingTarget(t *testing.T, block *types.Block) string {
	t.Helper()
	for _, tx := range block.Transactions() {
		if tx.To() != nil {
			return tx.To().Hex()
		}
	}
	t.Fatalf("no incoming target found in block %d", block.NumberU64())
	return ""
}

func assertRuntimeState(t *testing.T, db *storage.DB, config *models.MonitorConfig, expectedQueryCount int64, expectedErrorSubstring string) {
	t.Helper()

	if config.LastQueryAt == nil || config.LastQueryAt.IsZero() {
		t.Fatal("expected last query time to be recorded in memory")
	}
	if config.QueryCount != expectedQueryCount {
		t.Fatalf("expected in-memory query count %d, got %d", expectedQueryCount, config.QueryCount)
	}
	if expectedErrorSubstring == "" {
		if config.LastError != "" {
			t.Fatalf("expected empty in-memory last error, got %q", config.LastError)
		}
	} else if !strings.Contains(config.LastError, expectedErrorSubstring) {
		t.Fatalf("expected in-memory last error to contain %q, got %q", expectedErrorSubstring, config.LastError)
	}

	persisted, err := db.GetMonitorConfig(config.ID)
	if err != nil {
		t.Fatalf("get persisted monitor config: %v", err)
	}
	if persisted == nil {
		t.Fatalf("persisted monitor config %d not found", config.ID)
	}
	if persisted.QueryCount != expectedQueryCount {
		t.Fatalf("expected persisted query count %d, got %d", expectedQueryCount, persisted.QueryCount)
	}
	if persisted.LastQueryAt == nil || persisted.LastQueryAt.IsZero() {
		t.Fatal("expected persisted last query time to be recorded")
	}
	if expectedErrorSubstring == "" {
		if persisted.LastError != "" {
			t.Fatalf("expected empty persisted last error, got %q", persisted.LastError)
		}
	} else if !strings.Contains(persisted.LastError, expectedErrorSubstring) {
		t.Fatalf("expected persisted last error to contain %q, got %q", expectedErrorSubstring, persisted.LastError)
	}
}
