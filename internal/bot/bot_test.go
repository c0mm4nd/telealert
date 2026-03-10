package bot

import (
	"strings"
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/monitor"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/internal/testutil"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"go.uber.org/zap"
)

func TestBasicCommandsAndMonitorList(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	base := testutil.LoadChain(t, 8453)
	testutil.SeedChain(t, db, eth)
	testutil.SeedChain(t, db, base)
	user := testutil.SeedUser(t, db, 10001)

	chainMgr := testutil.NewRealChainManager(t, eth)
	monitorMgr := monitor.NewManager(db, chainMgr, alert.NewQueue(128), zap.NewNop())
	bot := &Bot{
		storage:    db,
		monitorMgr: monitorMgr,
		log:        zap.NewNop(),
		sessions:   make(map[int64]*monitorWizardSession),
	}

	t.Run("help", func(t *testing.T) {
		message := bot.handleHelp()
		for _, want := range []string{"/mymonitors", "/newmonitor", "/cancel", "状态 / 余额 / 事件 / 交易", "morpho（再选 borrow/supply）", "morpho_supply(morpho_earn)"} {
			if !strings.Contains(message, want) {
				t.Fatalf("help output missing %q: %s", want, message)
			}
		}
	})

	t.Run("chains", func(t *testing.T) {
		message := bot.handleChains()
		for _, want := range []string{"Ethereum", "Base", "8453"} {
			if !strings.Contains(message, want) {
				t.Fatalf("chains output missing %q: %s", want, message)
			}
		}
	})

	t.Run("condition prompt shows current value", func(t *testing.T) {
		plan, err := contract.BuildAaveDepositRateQueryPlan(eth.ChainID, "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48")
		if err != nil {
			t.Fatalf("build aave preset plan: %v", err)
		}
		message := bot.buildConditionPrompt(&models.MonitorConfig{
			ChainID:         eth.ChainID,
			MonitorType:     string(models.MonitorTypeState),
			TargetAddress:   "0x2f39d218133AFaB8F2B819B1066c7E434Ad94E9e",
			MethodSignature: "AAVE deposit APR",
			QueryPlan:       plan,
			ReturnType:      "uint256",
		})
		for _, want := range []string{"当前值参考：", "请输入监控条件：above / below / change / equals / not_equals"} {
			if !strings.Contains(message, want) {
				t.Fatalf("condition prompt missing %q: %s", want, message)
			}
		}
	})

	aaveDepositPlan, err := contract.BuildAaveDepositRateQueryPlan(eth.ChainID, "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48")
	if err != nil {
		t.Fatalf("build aave deposit plan: %v", err)
	}

	presetLastQueryAt := time.Now().Add(-5 * time.Minute).UTC().Truncate(time.Second)
	basicLastQueryAt := time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)

	presetConfig := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            eth.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "AAVE USDC 存款利率",
		TargetAddress:      "0x2f39d218133AFaB8F2B819B1066c7E434Ad94E9e",
		MethodSignature:    "AAVE deposit APR",
		QueryPlan:          aaveDepositPlan,
		ReturnType:         "uint256",
		LastValue:          "123",
		QueryCount:         7,
		LastQueryAt:        &presetLastQueryAt,
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateMonitorConfig(t, db, presetConfig)

	basicConfig := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            eth.ChainID,
		MonitorType:        string(models.MonitorTypeBalance),
		Name:               "Vitalik 余额",
		TargetAddress:      "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
		LastBalance:        "456",
		QueryCount:         3,
		LastQueryAt:        &basicLastQueryAt,
		LastError:          "rpc timeout example",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateMonitorConfig(t, db, basicConfig)

	if err := db.CreateAlert(&models.Alert{
		MonitorConfigID: presetConfig.ID,
		AlertType:       "state",
		Title:           "test alert",
		Message:         "test alert body",
		BlockNumber:     1,
	}); err != nil {
		t.Fatalf("create alert: %v", err)
	}

	t.Run("stats", func(t *testing.T) {
		message := bot.handleStats()
		for _, want := range []string{"用户数: 1", "配置监控数: 2", "累计告警数: 1", "支持链数: 2"} {
			if !strings.Contains(message, want) {
				t.Fatalf("stats output missing %q: %s", want, message)
			}
		}
	})

	t.Run("mymonitors", func(t *testing.T) {
		message := bot.handleMyMonitors(user)
		for _, want := range []string{"AAVE 存款利率预设", "Vitalik 余额", "Ethereum", "当前值:", "上次查询:", "上次触发:", "上次触发: 从未", "已查询: 7 次", "已触发: 1 次", "已查询: 3 次", "已触发: 0 次", "最近错误: 无", "最近错误: rpc timeout example"} {
			if !strings.Contains(message, want) {
				t.Fatalf("my monitors output missing %q: %s", want, message)
			}
		}
	})
}

func mustCreateMonitorConfig(t *testing.T, db *storage.DB, config *models.MonitorConfig) {
	t.Helper()
	if err := db.CreateMonitorConfig(config); err != nil {
		t.Fatalf("create monitor config: %v", err)
	}
}
