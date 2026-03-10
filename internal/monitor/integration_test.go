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
	vitalikMainnetAddress  = "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045"
	transferEventSignature = "Transfer(address,address,uint256)"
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
