package bot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/monitor"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/internal/testutil"
	"github.com/c0mm4nd/telealert/pkg/contract"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

func TestBasicCommandsAndMonitorList(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	base := testutil.LoadChain(t, 8453)
	testutil.SeedChain(t, db, eth)
	testutil.SeedChain(t, db, base)
	user := testutil.SeedUser(t, db, 10001)

	chainMgr := testutil.NewRealChainManager(t, eth, base)
	monitorMgr := monitor.NewManager(db, chainMgr, alert.NewQueue(128), zap.NewNop())
	t.Cleanup(monitorMgr.Stop)

	bot := &Bot{
		storage:    db,
		monitorMgr: monitorMgr,
		log:        zap.NewNop(),
		sessions:   make(map[int64]*monitorWizardSession),
	}

	t.Run("help", func(t *testing.T) {
		message := bot.handleHelp()
		for _, want := range []string{"通过下方按钮可以进入", "新建监控", "我的监控", "最近告警", "支持链", "系统统计", "编辑", "暂停 / 恢复", "删除", "状态 / 余额 / 事件 / 交易", "morpho（再选 borrow/supply）", "morpho_supply(morpho_earn)", "uniswap（V3） / uniswap_v4 / uniswap_v2 / pancake / baseswap / alienbase / aerodrome / velodrome / curve / fluid / balancer", "uniswap_tx（V3） / uniswap_v2_tx / pancake_tx / baseswap_tx / alienbase_tx / aerodrome_tx / velodrome_tx / curve_tx / fluid_tx / balancer_tx", "可随时点击“取消”"} {
			if !strings.Contains(message, want) {
				t.Fatalf("help output missing %q: %s", want, message)
			}
		}
		for _, unwanted := range []string{"/mymonitors", "/monitor <id>", "/editmonitor <id>", "/pausemonitor <id>", "/resumemonitor <id>", "/deletemonitor <id>", "/recentalerts [n]", "/newmonitor", "/cancel"} {
			if strings.Contains(message, unwanted) {
				t.Fatalf("help output should not include %q: %s", unwanted, message)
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
		for _, want := range []string{"当前值参考：", "请选择监控条件，可点击按钮或手动输入：above / below / change / equals / not_equals"} {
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
	if err := db.CreateAlert(&models.Alert{
		MonitorConfigID: presetConfig.ID,
		AlertType:       "state",
		Title:           "second alert",
		Message:         "second alert body",
		BlockNumber:     2,
	}); err != nil {
		t.Fatalf("create second alert: %v", err)
	}
	if err := db.CreateAlert(&models.Alert{
		MonitorConfigID: basicConfig.ID,
		AlertType:       "balance",
		Title:           "balance alert",
		Message:         "balance alert body",
		BlockNumber:     3,
	}); err != nil {
		t.Fatalf("create balance alert: %v", err)
	}

	t.Run("stats", func(t *testing.T) {
		message := bot.handleStats()
		for _, want := range []string{"用户数: 1", "配置监控数: 2", "累计告警数: 3", "支持链数: 2"} {
			if !strings.Contains(message, want) {
				t.Fatalf("stats output missing %q: %s", want, message)
			}
		}
	})

	t.Run("recent alerts", func(t *testing.T) {
		message := bot.handleRecentAlerts(user, "")
		for _, want := range []string{"🔔 最近告警（最近 3 条）：", "balance alert", "second alert", "test alert", "监控: Vitalik 余额", "监控: AAVE USDC 存款利率"} {
			if !strings.Contains(message, want) {
				t.Fatalf("recent alerts output missing %q: %s", want, message)
			}
		}
		if strings.Contains(message, "详情: /monitor") {
			t.Fatalf("recent alerts output should not contain slash detail action: %s", message)
		}
	})

	t.Run("recent alerts limit", func(t *testing.T) {
		message := bot.handleRecentAlerts(user, "1")
		if !strings.Contains(message, "🔔 最近告警（最近 1 条）：") {
			t.Fatalf("recent alerts limit heading mismatch: %s", message)
		}
		if !strings.Contains(message, "balance alert") {
			t.Fatalf("recent alerts limit should show newest alert: %s", message)
		}
		if strings.Contains(message, "second alert") {
			t.Fatalf("recent alerts limit should not include older alerts: %s", message)
		}
	})

	t.Run("recent alerts invalid usage", func(t *testing.T) {
		for _, raw := range []string{"abc", "0", "1 2"} {
			message := bot.handleRecentAlerts(user, raw)
			if !strings.Contains(message, "告警条数格式不正确") && !strings.Contains(message, "告警条数必须是正整数") {
				t.Fatalf("unexpected recent alerts usage output for %q: %s", raw, message)
			}
		}
	})

	t.Run("mymonitors", func(t *testing.T) {
		message := bot.handleMyMonitors(user)
		for _, want := range []string{"AAVE 存款利率预设", "Vitalik 余额", "Ethereum", "当前值:", "上次查询:", "上次触发:", "已查询: 7 次", "已触发: 2 次", "已查询: 3 次", "已触发: 1 次", "最近错误: 无", "最近错误: rpc timeout example"} {
			if !strings.Contains(message, want) {
				t.Fatalf("my monitors output missing %q: %s", want, message)
			}
		}
		for _, unwanted := range []string{"详情: /monitor", "编辑: /editmonitor"} {
			if strings.Contains(message, unwanted) {
				t.Fatalf("my monitors output should not contain %q: %s", unwanted, message)
			}
		}
	})

	t.Run("monitor detail", func(t *testing.T) {
		message := bot.handleMonitorDetail(user, fmt.Sprint(presetConfig.ID))
		for _, want := range []string{"🔎 监控详情", fmt.Sprintf("ID: %d", presetConfig.ID), "状态:", "名称: AAVE USDC 存款利率", "查询方案: AAVE 存款利率预设", "当前资产地址:", "当前值:", "可编辑项:", "已触发: 2 次", "最近错误: 无", "最近告警：", "second alert", "test alert"} {
			if !strings.Contains(message, want) {
				t.Fatalf("monitor detail output missing %q: %s", want, message)
			}
		}
		if strings.Contains(message, "操作: /editmonitor") {
			t.Fatalf("monitor detail output should not contain slash operations: %s", message)
		}
	})

	t.Run("monitor detail with error and alerts", func(t *testing.T) {
		message := bot.handleMonitorDetail(user, fmt.Sprint(basicConfig.ID))
		for _, want := range []string{"Vitalik 余额", "最近错误: rpc timeout example", "最近告警：", "balance alert"} {
			if !strings.Contains(message, want) {
				t.Fatalf("monitor detail error output missing %q: %s", want, message)
			}
		}
	})

	t.Run("monitor detail invalid usage", func(t *testing.T) {
		for _, raw := range []string{"", "abc", "-1"} {
			message := bot.handleMonitorDetail(user, raw)
			if !strings.Contains(message, "请选择一个有效监控") && !strings.Contains(message, "监控 ID 必须是正整数") {
				t.Fatalf("unexpected invalid usage output for %q: %s", raw, message)
			}
		}
	})

	lifecycleConfig := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            eth.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "Lifecycle Monitor",
		TargetAddress:      "0x2f39d218133AFaB8F2B819B1066c7E434Ad94E9e",
		MethodSignature:    "AAVE deposit APR",
		QueryPlan:          aaveDepositPlan,
		ReturnType:         "uint256",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateMonitorConfig(t, db, lifecycleConfig)

	rawStateConfig := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            eth.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "USDC Raw State",
		TargetAddress:      "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		MethodSignature:    "totalSupply()",
		ReturnType:         "uint256",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		IsActive:           true,
	}
	mustCreateMonitorConfig(t, db, rawStateConfig)

	eventConfig := &models.MonitorConfig{
		UserID:         user.ID,
		ChainID:        eth.ChainID,
		MonitorType:    string(models.MonitorTypeEvent),
		Name:           "USDC Transfer Event",
		TargetAddress:  "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		EventSignature: "Transfer(address,address,uint256)",
		CheckInterval:  60,
		IsActive:       true,
	}
	mustCreateMonitorConfig(t, db, eventConfig)

	txConfig := &models.MonitorConfig{
		UserID:        user.ID,
		ChainID:       eth.ChainID,
		MonitorType:   string(models.MonitorTypeTransaction),
		Name:          "Vitalik Tx",
		TargetAddress: "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
		TxDirection:   models.TxDirectionBoth,
		MinValue:      "0",
		CheckInterval: 60,
		IsActive:      true,
	}
	mustCreateMonitorConfig(t, db, txConfig)

	t.Run("edit monitor invalid usage", func(t *testing.T) {
		for _, raw := range []string{"", "abc", "-1"} {
			message, started := bot.handleEditMonitor(0, user, raw)
			if started {
				t.Fatalf("expected invalid edit usage to not start session for %q", raw)
			}
			if !strings.Contains(message, "请选择一个有效监控") && !strings.Contains(message, "监控 ID 必须是正整数") {
				t.Fatalf("unexpected edit usage output for %q: %s", raw, message)
			}
		}
	})

	otherUser := testutil.SeedUser(t, db, 20002)

	t.Run("edit monitor unauthorized", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, otherUser, fmt.Sprint(presetConfig.ID))
		if started {
			t.Fatalf("expected unauthorized edit to not start session")
		}
		if !strings.Contains(message, "未找到该监控，或你无权操作。") {
			t.Fatalf("unexpected unauthorized edit output: %s", message)
		}
	})

	t.Run("edit monitor threshold", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(presetConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected edit session to exist")
		}
		if session.Mode != wizardModeEdit || session.Step != stepEditField {
			t.Fatalf("unexpected edit session state: %+v", session)
		}
		if err := bot.advanceWizard(session, "阈值"); err != nil {
			t.Fatalf("select edit threshold field: %v", err)
		}
		if session.Step != stepThreshold {
			t.Fatalf("expected threshold step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "42"); err != nil {
			t.Fatalf("apply edited threshold: %v", err)
		}
		if _, exists := bot.getSession(user.TelegramID); exists {
			t.Fatalf("expected edit session to be cleared after threshold update")
		}
		persisted, err := db.GetMonitorConfig(presetConfig.ID)
		if err != nil {
			t.Fatalf("load edited preset monitor: %v", err)
		}
		if persisted == nil || persisted.BalanceThreshold != "42" {
			t.Fatalf("expected edited threshold to persist, got %#v", persisted)
		}
		if persisted.ThresholdCondition != string(models.ThresholdAbove) {
			t.Fatalf("expected threshold condition to remain unchanged, got %s", persisted.ThresholdCondition)
		}
		if _, exists := monitorMgr.GetMonitor(presetConfig.ID); !exists {
			t.Fatalf("expected edited preset monitor to be loaded in manager")
		}
	})

	t.Run("edit monitor interval", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(presetConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected interval edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected interval edit session to exist")
		}
		if err := bot.advanceWizard(session, "间隔"); err != nil {
			t.Fatalf("select edit interval field: %v", err)
		}
		if session.Step != stepInterval {
			t.Fatalf("expected interval step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "120"); err != nil {
			t.Fatalf("apply edited interval: %v", err)
		}
		persisted, err := db.GetMonitorConfig(presetConfig.ID)
		if err != nil {
			t.Fatalf("load edited interval monitor: %v", err)
		}
		if persisted == nil || persisted.CheckInterval != 120 {
			t.Fatalf("expected edited interval to persist, got %#v", persisted)
		}
	})

	t.Run("edit preset arg", func(t *testing.T) {
		newAsset := "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2"
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(presetConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected preset arg edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected preset arg edit session to exist")
		}
		if err := bot.advanceWizard(session, "预设参数"); err != nil {
			t.Fatalf("select preset arg field: %v", err)
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected preset arg step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, newAsset); err != nil {
			t.Fatalf("apply preset arg edit: %v", err)
		}
		persisted, err := db.GetMonitorConfig(presetConfig.ID)
		if err != nil {
			t.Fatalf("load edited preset arg monitor: %v", err)
		}
		if persisted == nil || !strings.EqualFold(persisted.TargetAddress, newAsset) {
			t.Fatalf("expected preset target updated, got %#v", persisted)
		}
		if !strings.Contains(strings.ToLower(persisted.QueryPlan), strings.ToLower(newAsset)) {
			t.Fatalf("expected rebuilt preset query plan to contain new asset, got %s", persisted.QueryPlan)
		}
	})

	t.Run("edit preset chain", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(presetConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected preset chain edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected preset chain edit session to exist")
		}
		if err := bot.advanceWizard(session, "链"); err != nil {
			t.Fatalf("select chain field: %v", err)
		}
		if session.Step != stepChain {
			t.Fatalf("expected chain step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "8453"); err != nil {
			t.Fatalf("apply chain edit: %v", err)
		}
		persisted, err := db.GetMonitorConfig(presetConfig.ID)
		if err != nil {
			t.Fatalf("load edited preset chain monitor: %v", err)
		}
		if persisted == nil || persisted.ChainID != 8453 {
			t.Fatalf("expected preset chain updated to 8453, got %#v", persisted)
		}
		if !strings.Contains(strings.ToLower(persisted.QueryPlan), strings.ToLower("0xe20fCBdBfFC4Dd138cE8b2E6FBb6CB49777ad64D")) {
			t.Fatalf("expected rebuilt query plan to contain base provider, got %s", persisted.QueryPlan)
		}
		if !strings.Contains(strings.ToLower(persisted.QueryPlan), strings.ToLower("0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2")) {
			t.Fatalf("expected rebuilt query plan to retain edited preset asset, got %s", persisted.QueryPlan)
		}
		if _, exists := monitorMgr.GetMonitor(presetConfig.ID); !exists {
			t.Fatalf("expected chain-edited preset monitor to be loaded in manager")
		}
	})

	t.Run("edit state method", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(rawStateConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected state method edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected state method edit session to exist")
		}
		if err := bot.advanceWizard(session, "方法"); err != nil {
			t.Fatalf("select edit method field: %v", err)
		}
		if session.Step != stepStateMethod {
			t.Fatalf("expected state method step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "decimals()"); err != nil {
			t.Fatalf("set edited method: %v", err)
		}
		if session.Step != stepStateParams {
			t.Fatalf("expected params step after method edit, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "[]"); err != nil {
			t.Fatalf("set edited method params: %v", err)
		}
		if session.Step != stepStateReturnType {
			t.Fatalf("expected return type step after params edit, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "uint8"); err != nil {
			t.Fatalf("set edited return type: %v", err)
		}
		persisted, err := db.GetMonitorConfig(rawStateConfig.ID)
		if err != nil {
			t.Fatalf("load edited raw state monitor: %v", err)
		}
		if persisted == nil || persisted.MethodSignature != "decimals()" || persisted.ReturnType != "uint8" {
			t.Fatalf("expected method/return type updated, got %#v", persisted)
		}
		if persisted.MethodABI == "" {
			t.Fatalf("expected method ABI to be rebuilt")
		}
		if _, exists := monitorMgr.GetMonitor(rawStateConfig.ID); !exists {
			t.Fatalf("expected edited raw state monitor to be loaded in manager")
		}
	})

	t.Run("edit balance asset", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(basicConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected balance asset edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected balance asset edit session to exist")
		}
		if err := bot.advanceWizard(session, "资产"); err != nil {
			t.Fatalf("select asset field: %v", err)
		}
		if session.Step != stepBalanceToken {
			t.Fatalf("expected balance token step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"); err != nil {
			t.Fatalf("set balance asset token: %v", err)
		}
		persisted, err := db.GetMonitorConfig(basicConfig.ID)
		if err != nil {
			t.Fatalf("load edited balance monitor: %v", err)
		}
		if persisted == nil || !strings.EqualFold(persisted.TokenAddress, "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48") {
			t.Fatalf("expected token address to persist, got %#v", persisted)
		}
	})

	t.Run("edit event topics", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(eventConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected event topics edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected event topics edit session to exist")
		}
		if err := bot.advanceWizard(session, "topics"); err != nil {
			t.Fatalf("select topics field: %v", err)
		}
		if session.Step != stepEventTopics {
			t.Fatalf("expected event topics step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "[\"0x0000000000000000000000000000000000000000000000000000000000000001\"]"); err != nil {
			t.Fatalf("set event topics: %v", err)
		}
		persisted, err := db.GetMonitorConfig(eventConfig.ID)
		if err != nil {
			t.Fatalf("load edited event monitor: %v", err)
		}
		if persisted == nil || len(persisted.EventTopics) != 1 || persisted.EventTopics[0] != "0x0000000000000000000000000000000000000000000000000000000000000001" {
			t.Fatalf("expected event topics updated, got %#v", persisted)
		}
	})

	t.Run("edit transaction fields", func(t *testing.T) {
		message, started := bot.handleEditMonitor(0, user, fmt.Sprint(txConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected tx direction edit session to start, got started=%v message=%q", started, message)
		}
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected tx direction edit session to exist")
		}
		if err := bot.advanceWizard(session, "方向"); err != nil {
			t.Fatalf("select tx direction field: %v", err)
		}
		if session.Step != stepTxDirection {
			t.Fatalf("expected tx direction step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "in"); err != nil {
			t.Fatalf("set tx direction: %v", err)
		}
		persisted, err := db.GetMonitorConfig(txConfig.ID)
		if err != nil {
			t.Fatalf("load edited tx monitor after direction: %v", err)
		}
		if persisted == nil || persisted.TxDirection != models.TxDirectionIn {
			t.Fatalf("expected tx direction updated, got %#v", persisted)
		}

		message, started = bot.handleEditMonitor(0, user, fmt.Sprint(txConfig.ID))
		if !started || message != "" {
			t.Fatalf("expected tx min value edit session to start, got started=%v message=%q", started, message)
		}
		session, ok = bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected tx min value edit session to exist")
		}
		if err := bot.advanceWizard(session, "最小金额"); err != nil {
			t.Fatalf("select tx min value field: %v", err)
		}
		if session.Step != stepTxMinValue {
			t.Fatalf("expected tx min value step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "100"); err != nil {
			t.Fatalf("set tx min value: %v", err)
		}
		persisted, err = db.GetMonitorConfig(txConfig.ID)
		if err != nil {
			t.Fatalf("load edited tx monitor after min value: %v", err)
		}
		if persisted == nil || persisted.MinValue != "100" {
			t.Fatalf("expected tx min value updated, got %#v", persisted)
		}
	})

	t.Run("pause monitor", func(t *testing.T) {
		message := bot.handlePauseMonitor(user, fmt.Sprint(lifecycleConfig.ID))
		if !strings.Contains(message, fmt.Sprintf("已暂停监控 #%d", lifecycleConfig.ID)) {
			t.Fatalf("pause output mismatch: %s", message)
		}
		persisted, err := db.GetMonitorConfig(lifecycleConfig.ID)
		if err != nil {
			t.Fatalf("load paused monitor: %v", err)
		}
		if persisted == nil || persisted.IsActive {
			t.Fatalf("expected paused monitor to be inactive: %#v", persisted)
		}
		if _, exists := monitorMgr.GetMonitor(lifecycleConfig.ID); exists {
			t.Fatalf("expected paused monitor %d to be absent from manager", lifecycleConfig.ID)
		}
	})

	t.Run("pause monitor invalid usage", func(t *testing.T) {
		message := bot.handlePauseMonitor(user, "")
		if !strings.Contains(message, "请选择一个有效监控") {
			t.Fatalf("unexpected pause usage output: %s", message)
		}
	})

	t.Run("resume monitor", func(t *testing.T) {
		message := bot.handleResumeMonitor(user, fmt.Sprint(lifecycleConfig.ID))
		if !strings.Contains(message, fmt.Sprintf("已恢复监控 #%d", lifecycleConfig.ID)) {
			t.Fatalf("resume output mismatch: %s", message)
		}
		persisted, err := db.GetMonitorConfig(lifecycleConfig.ID)
		if err != nil {
			t.Fatalf("load resumed monitor: %v", err)
		}
		if persisted == nil || !persisted.IsActive {
			t.Fatalf("expected resumed monitor to be active: %#v", persisted)
		}
		if _, exists := monitorMgr.GetMonitor(lifecycleConfig.ID); !exists {
			t.Fatalf("expected resumed monitor %d to exist in manager", lifecycleConfig.ID)
		}
	})

	t.Run("resume monitor invalid usage", func(t *testing.T) {
		message := bot.handleResumeMonitor(user, "bad")
		if !strings.Contains(message, "请选择一个有效监控") && !strings.Contains(message, "监控 ID 必须是正整数") {
			t.Fatalf("unexpected resume usage output: %s", message)
		}
	})

	if err := db.CreateAlert(&models.Alert{
		MonitorConfigID: lifecycleConfig.ID,
		AlertType:       "state",
		Title:           "lifecycle alert",
		Message:         "lifecycle alert body",
		BlockNumber:     4,
	}); err != nil {
		t.Fatalf("create lifecycle alert: %v", err)
	}
	if err := db.RecordDedupKey(lifecycleConfig.ID, "lifecycle-dedup", 60); err != nil {
		t.Fatalf("record lifecycle dedup key: %v", err)
	}

	t.Run("delete monitor", func(t *testing.T) {
		message := bot.handleDeleteMonitor(user, fmt.Sprint(lifecycleConfig.ID))
		if !strings.Contains(message, fmt.Sprintf("已删除监控 #%d", lifecycleConfig.ID)) {
			t.Fatalf("delete output mismatch: %s", message)
		}
		persisted, err := db.GetMonitorConfig(lifecycleConfig.ID)
		if err != nil {
			t.Fatalf("load deleted monitor: %v", err)
		}
		if persisted != nil {
			t.Fatalf("expected deleted monitor to be removed, got %#v", persisted)
		}
		if _, exists := monitorMgr.GetMonitor(lifecycleConfig.ID); exists {
			t.Fatalf("expected deleted monitor %d to be absent from manager", lifecycleConfig.ID)
		}
		assertMonitorRowCount(t, db, "alert_history", lifecycleConfig.ID, 0)
		assertMonitorRowCount(t, db, "alert_dedup", lifecycleConfig.ID, 0)
	})

	t.Run("delete monitor invalid usage", func(t *testing.T) {
		message := bot.handleDeleteMonitor(user, "")
		if !strings.Contains(message, "请选择一个有效监控") {
			t.Fatalf("unexpected delete usage output: %s", message)
		}
	})
}

func TestWizardInlineCallbacks(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	base := testutil.LoadChain(t, 8453)
	testutil.SeedChain(t, db, eth)
	testutil.SeedChain(t, db, base)
	user := testutil.SeedUser(t, db, 30003)

	bot := &Bot{
		storage:  db,
		log:      zap.NewNop(),
		sessions: make(map[int64]*monitorWizardSession),
	}

	const chatID int64 = 30003

	t.Run("create wizard monitor type and chain use callbacks", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)

		session, ok := bot.getSession(user.TelegramID)
		if !ok || session.Step != stepMonitorType {
			t.Fatalf("expected monitor type step, got %#v", session)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionMonitorType, "state"))) {
			t.Fatalf("expected monitor type callback to be handled")
		}
		if session.Step != stepChain {
			t.Fatalf("expected chain step after monitor type callback, got %s", session.Step)
		}
		if session.Draft.MonitorType != string(models.MonitorTypeState) {
			t.Fatalf("expected state monitor type, got %s", session.Draft.MonitorType)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionChain, "8453"))) {
			t.Fatalf("expected chain callback to be handled")
		}
		if session.Step != stepName {
			t.Fatalf("expected name step after chain callback, got %s", session.Step)
		}
		if session.Draft.ChainID != 8453 {
			t.Fatalf("expected chain id 8453, got %d", session.Draft.ChainID)
		}
	})

	t.Run("edit condition uses callbacks", func(t *testing.T) {
		config := &models.MonitorConfig{
			UserID:             user.ID,
			ChainID:            eth.ChainID,
			MonitorType:        string(models.MonitorTypeBalance),
			Name:               "Callback Balance",
			TargetAddress:      "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
			ThresholdCondition: string(models.ThresholdAbove),
			BalanceThreshold:   "1",
			CheckInterval:      60,
			IsActive:           true,
		}
		mustCreateMonitorConfig(t, db, config)

		message, started := bot.handleEditMonitor(chatID, user, fmt.Sprint(config.ID))
		if !started || message != "" {
			t.Fatalf("expected edit session to start, got started=%v message=%q", started, message)
		}

		session, ok := bot.getSession(user.TelegramID)
		if !ok || session.Step != stepEditField {
			t.Fatalf("expected edit field step, got %#v", session)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionEditField, string(editFieldCondition)))) {
			t.Fatalf("expected edit field callback to be handled")
		}
		if session.Step != stepCondition {
			t.Fatalf("expected condition step after callback, got %s", session.Step)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionCondition, "not_equals"))) {
			t.Fatalf("expected condition callback to be handled")
		}
		if _, exists := bot.getSession(user.TelegramID); exists {
			t.Fatalf("expected condition edit session to be cleared")
		}

		persisted, err := db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load edited callback balance monitor: %v", err)
		}
		if persisted == nil || persisted.ThresholdCondition != string(models.ThresholdNotEquals) {
			t.Fatalf("expected not_equals condition, got %#v", persisted)
		}
		if persisted.BalanceThreshold != "" || persisted.ExpectedValue != "" {
			t.Fatalf("expected threshold values cleared for not_equals, got %#v", persisted)
		}
	})

	t.Run("edit tx direction uses callbacks", func(t *testing.T) {
		config := &models.MonitorConfig{
			UserID:        user.ID,
			ChainID:       eth.ChainID,
			MonitorType:   string(models.MonitorTypeTransaction),
			Name:          "Callback Tx",
			TargetAddress: "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
			TxDirection:   models.TxDirectionBoth,
			MinValue:      "0",
			CheckInterval: 60,
			IsActive:      true,
		}
		mustCreateMonitorConfig(t, db, config)

		message, started := bot.handleEditMonitor(chatID, user, fmt.Sprint(config.ID))
		if !started || message != "" {
			t.Fatalf("expected tx edit session to start, got started=%v message=%q", started, message)
		}

		session, ok := bot.getSession(user.TelegramID)
		if !ok || session.Step != stepEditField {
			t.Fatalf("expected tx edit field step, got %#v", session)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionEditField, string(editFieldTxDirection)))) {
			t.Fatalf("expected tx direction field callback to be handled")
		}
		if session.Step != stepTxDirection {
			t.Fatalf("expected tx direction step, got %s", session.Step)
		}

		if !bot.handleWizardCallback(newWizardCallback(user.TelegramID, chatID, wizardCallbackData(wizardCallbackActionTxDirection, "out"))) {
			t.Fatalf("expected tx direction callback to be handled")
		}
		if _, exists := bot.getSession(user.TelegramID); exists {
			t.Fatalf("expected tx direction edit session to be cleared")
		}

		persisted, err := db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load edited callback tx monitor: %v", err)
		}
		if persisted == nil || persisted.TxDirection != models.TxDirectionOut {
			t.Fatalf("expected tx direction updated to out, got %#v", persisted)
		}
	})
}

func TestCommandInlineButtons(t *testing.T) {
	t.Run("main menu keyboard exposes command buttons", func(t *testing.T) {
		got := keyboardCallbackData(mainMenuKeyboard())
		for _, want := range []string{
			commandCallbackData("menu", "newmonitor"),
			commandCallbackData("menu", "mymonitors"),
			commandCallbackData("menu", "recentalerts"),
			commandCallbackData("menu", "chains"),
			commandCallbackData("menu", "stats"),
			commandCallbackData("menu", "help"),
		} {
			if !got[want] {
				t.Fatalf("main menu keyboard missing %q", want)
			}
		}
	})

	t.Run("monitor detail keyboard exposes monitor actions", func(t *testing.T) {
		active := monitorDetailKeyboard(&models.MonitorConfig{ID: 11, IsActive: true})
		activeData := keyboardCallbackData(active)
		for _, want := range []string{
			commandCallbackData("monitor", "view", "11"),
			commandCallbackData("monitor", "edit", "11"),
			commandCallbackData("monitor", "pause", "11"),
			commandCallbackData("monitor", "delete", "11"),
		} {
			if !activeData[want] {
				t.Fatalf("active monitor keyboard missing %q", want)
			}
		}

		inactive := monitorDetailKeyboard(&models.MonitorConfig{ID: 12, IsActive: false})
		inactiveData := keyboardCallbackData(inactive)
		if !inactiveData[commandCallbackData("monitor", "resume", "12")] {
			t.Fatalf("inactive monitor keyboard missing resume action")
		}
	})

	t.Run("active wizard session appends cancel button", func(t *testing.T) {
		bot := &Bot{
			log:      zap.NewNop(),
			sessions: make(map[int64]*monitorWizardSession),
		}
		bot.setSession(50005, &monitorWizardSession{
			TelegramID: 50005,
			ChatID:     50005,
			Step:       stepName,
		})

		markup, ok := bot.normalizeReplyMarkup(50005, mainMenuKeyboard()).(tgbotapi.InlineKeyboardMarkup)
		if !ok {
			t.Fatalf("expected inline keyboard markup after normalization")
		}
		if !keyboardCallbackData(markup)[commandCallbackData("menu", "cancel")] {
			t.Fatalf("normalized markup should include cancel button")
		}
	})
}

func TestCommandCallbacks(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	testutil.SeedChain(t, db, eth)
	user := testutil.SeedUser(t, db, 40004)

	bot := &Bot{
		storage:  db,
		log:      zap.NewNop(),
		sessions: make(map[int64]*monitorWizardSession),
	}

	config := &models.MonitorConfig{
		UserID:        user.ID,
		ChainID:       eth.ChainID,
		MonitorType:   string(models.MonitorTypeTransaction),
		Name:          "Command Callback Monitor",
		TargetAddress: "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
		TxDirection:   models.TxDirectionBoth,
		MinValue:      "0",
		CheckInterval: 60,
		IsActive:      true,
	}
	mustCreateMonitorConfig(t, db, config)

	const chatID int64 = 40004

	t.Run("menu newmonitor starts wizard", func(t *testing.T) {
		bot.handleCallbackQuery(newWizardCallback(user.TelegramID, chatID, commandCallbackData("menu", "newmonitor")))
		session, ok := bot.getSession(user.TelegramID)
		if !ok || session.Step != stepMonitorType {
			t.Fatalf("expected create wizard session, got %#v", session)
		}
		bot.clearSession(user.TelegramID)
	})

	t.Run("monitor edit starts edit wizard", func(t *testing.T) {
		bot.handleCallbackQuery(newWizardCallback(user.TelegramID, chatID, commandCallbackData("monitor", "edit", fmt.Sprint(config.ID))))
		session, ok := bot.getSession(user.TelegramID)
		if !ok || session.Step != stepEditField {
			t.Fatalf("expected edit wizard session, got %#v", session)
		}
		bot.clearSession(user.TelegramID)
	})

	t.Run("pause and resume callbacks mutate monitor", func(t *testing.T) {
		bot.handleCallbackQuery(newWizardCallback(user.TelegramID, chatID, commandCallbackData("monitor", "pause", fmt.Sprint(config.ID))))
		persisted, err := db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load paused monitor: %v", err)
		}
		if persisted == nil || persisted.IsActive {
			t.Fatalf("expected monitor paused, got %#v", persisted)
		}

		bot.handleCallbackQuery(newWizardCallback(user.TelegramID, chatID, commandCallbackData("monitor", "resume", fmt.Sprint(config.ID))))
		persisted, err = db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load resumed monitor: %v", err)
		}
		if persisted == nil || !persisted.IsActive {
			t.Fatalf("expected monitor resumed, got %#v", persisted)
		}
	})

	t.Run("delete confirm callback removes monitor", func(t *testing.T) {
		deleteConfig := &models.MonitorConfig{
			UserID:        user.ID,
			ChainID:       eth.ChainID,
			MonitorType:   string(models.MonitorTypeBalance),
			Name:          "Delete Me",
			TargetAddress: "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045",
			CheckInterval: 60,
			IsActive:      true,
		}
		mustCreateMonitorConfig(t, db, deleteConfig)

		bot.handleCallbackQuery(newWizardCallback(user.TelegramID, chatID, commandCallbackData("monitor", "delete_confirm", fmt.Sprint(deleteConfig.ID))))
		persisted, err := db.GetMonitorConfig(deleteConfig.ID)
		if err != nil {
			t.Fatalf("load deleted monitor: %v", err)
		}
		if persisted != nil {
			t.Fatalf("expected monitor deleted, got %#v", persisted)
		}
	})
}

func TestDEXPresetWizardFlows(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	base := testutil.LoadChain(t, 8453)
	testutil.SeedChain(t, db, eth)
	testutil.SeedChain(t, db, base)
	user := testutil.SeedUser(t, db, 40004)

	chainMgr := testutil.NewRealChainManager(t, eth, base)
	monitorMgr := monitor.NewManager(db, chainMgr, alert.NewQueue(128), zap.NewNop())
	t.Cleanup(monitorMgr.Stop)

	bot := &Bot{
		storage:    db,
		monitorMgr: monitorMgr,
		log:        zap.NewNop(),
		sessions:   make(map[int64]*monitorWizardSession),
	}

	const (
		chatID               int64 = 40004
		uniswapPool                = "0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640"
		uniswapV4PoolKey           = "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48,0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2,500,10"
		uniswapV4PoolManager       = "0x000000000004444c5dc75cB358380D2e3dE08A90"
		uniswapV4PoolID            = "0x4f88f7c99022eace4740c6898f59ce6a2e798a1e64ce54589720b7153eb224a7"
		uniswapV2Pair              = "0xB4e16d0168e52d35CaCD2c6185b44281Ec28C9Dc"
		otherUniswapPool           = "0x8ad599c3a0ff1de082011efddc58f1908eb6e6d8"
		aerodromePool              = "0xc758d81B9b81A6FCDAd075bD471874A2c46B54e0"
		baseswapPool               = "0x9831e0fc5da8fB5147fB5a52CDC3fD3fdBE517Ff"
	)

	t.Run("create uniswap price preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected create session")
		}

		for _, input := range []string{"state", "1", "skip", "uniswap"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance create wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetUniswapPrice {
			t.Fatalf("expected uniswap price preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, uniswapPool); err != nil {
			t.Fatalf("apply uniswap price preset: %v", err)
		}
		if session.Step != stepCondition {
			t.Fatalf("expected condition step after DEX state preset, got %s", session.Step)
		}
		if session.Draft.MethodSignature != "Uniswap pool price" {
			t.Fatalf("expected uniswap method signature, got %s", session.Draft.MethodSignature)
		}
		if session.Draft.ReturnType != "uint256" {
			t.Fatalf("expected uint256 return type, got %s", session.Draft.ReturnType)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, uniswapPool) {
			t.Fatalf("expected uniswap pool target, got %s", session.Draft.TargetAddress)
		}
		if !strings.Contains(session.Draft.QueryPlan, "sqrt_price_x96_to_price") {
			t.Fatalf("expected v3 price calc op in query plan, got %s", session.Draft.QueryPlan)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Uniswap V3 Pool 价格") {
			t.Fatalf("expected default DEX preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create uniswap v4 price preset", func(t *testing.T) {
		key, err := contract.ParseUniswapV4PoolKey(uniswapV4PoolKey)
		if err != nil {
			t.Fatalf("parse uniswap v4 pool key: %v", err)
		}
		expectedCanonical := key.CanonicalString()

		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected create session")
		}

		for _, input := range []string{"state", "1", "skip", "uniswap_v4"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance create wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetUniswapV4Price {
			t.Fatalf("expected uniswap v4 price preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, uniswapV4PoolKey); err != nil {
			t.Fatalf("apply uniswap v4 price preset: %v", err)
		}
		if session.Step != stepCondition {
			t.Fatalf("expected condition step after DEX state preset, got %s", session.Step)
		}
		if session.Draft.MethodSignature != "Uniswap V4 pool price" {
			t.Fatalf("expected uniswap v4 method signature, got %s", session.Draft.MethodSignature)
		}
		if session.Draft.ReturnType != "uint256" {
			t.Fatalf("expected uint256 return type, got %s", session.Draft.ReturnType)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, uniswapV4PoolManager) {
			t.Fatalf("expected uniswap v4 pool manager target, got %s", session.Draft.TargetAddress)
		}
		if !strings.Contains(session.Draft.QueryPlan, "uniswap_v4_slot0_to_price") {
			t.Fatalf("expected uniswap v4 calc op in query plan, got %s", session.Draft.QueryPlan)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Uniswap V4 Pool 价格") {
			t.Fatalf("expected default DEX preset name, got %s", session.Draft.Name)
		}
		presetArg, ok := extractDEXPresetArg(session.Draft)
		if !ok || !strings.EqualFold(presetArg, expectedCanonical) {
			t.Fatalf("expected stored canonical pool key, got %q", presetArg)
		}
		poolID, ok := dexPresetMetadataString(session.Draft.MethodParams, dexPresetMetadataPoolIDKey)
		if !ok || !strings.EqualFold(poolID, uniswapV4PoolID) {
			t.Fatalf("expected stored pool id, got %q", poolID)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create uniswap tx preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected tx create session")
		}

		for _, input := range []string{"transaction", "1", "skip", "uniswap_tx"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance tx wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected tx DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetUniswapTx {
			t.Fatalf("expected uniswap tx preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, uniswapPool); err != nil {
			t.Fatalf("apply uniswap tx preset: %v", err)
		}
		if session.Step != stepTxDirection {
			t.Fatalf("expected tx direction step after tx preset, got %s", session.Step)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, uniswapPool) {
			t.Fatalf("expected uniswap pool tx target, got %s", session.Draft.TargetAddress)
		}
		if session.Draft.MethodSignature != dexTxPresetMarker(dexPresetUniswapTx) {
			t.Fatalf("expected uniswap tx marker, got %s", session.Draft.MethodSignature)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Uniswap V3 Pool 交易") {
			t.Fatalf("expected default DEX tx preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create uniswap v2 price preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected create session")
		}

		for _, input := range []string{"state", "1", "skip", "uniswap_v2"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance create wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetUniswapV2Price {
			t.Fatalf("expected uniswap v2 price preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, uniswapV2Pair); err != nil {
			t.Fatalf("apply uniswap v2 price preset: %v", err)
		}
		if session.Step != stepCondition {
			t.Fatalf("expected condition step after DEX state preset, got %s", session.Step)
		}
		if session.Draft.MethodSignature != "Uniswap V2 pair price" {
			t.Fatalf("expected uniswap v2 method signature, got %s", session.Draft.MethodSignature)
		}
		if session.Draft.ReturnType != "uint256" {
			t.Fatalf("expected uint256 return type, got %s", session.Draft.ReturnType)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, uniswapV2Pair) {
			t.Fatalf("expected uniswap v2 pair target, got %s", session.Draft.TargetAddress)
		}
		if !strings.Contains(session.Draft.QueryPlan, "reserve_ratio_to_price") {
			t.Fatalf("expected reserve ratio calc op in query plan, got %s", session.Draft.QueryPlan)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Uniswap V2 Pair 价格") {
			t.Fatalf("expected default DEX preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create uniswap v2 tx preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected tx create session")
		}

		for _, input := range []string{"transaction", "1", "skip", "uniswap_v2_tx"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance tx wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected tx DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetUniswapV2Tx {
			t.Fatalf("expected uniswap v2 tx preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, uniswapV2Pair); err != nil {
			t.Fatalf("apply uniswap v2 tx preset: %v", err)
		}
		if session.Step != stepTxDirection {
			t.Fatalf("expected tx direction step after tx preset, got %s", session.Step)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, uniswapV2Pair) {
			t.Fatalf("expected uniswap v2 pair tx target, got %s", session.Draft.TargetAddress)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Uniswap V2 Pair 交易") {
			t.Fatalf("expected default DEX tx preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create aerodrome price preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected create session")
		}

		for _, input := range []string{"state", "8453", "skip", "aerodrome"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance create wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetAerodromePrice {
			t.Fatalf("expected aerodrome price preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, aerodromePool); err != nil {
			t.Fatalf("apply aerodrome price preset: %v", err)
		}
		if session.Step != stepCondition {
			t.Fatalf("expected condition step after DEX state preset, got %s", session.Step)
		}
		if session.Draft.MethodSignature != "Aerodrome pool price" {
			t.Fatalf("expected aerodrome method signature, got %s", session.Draft.MethodSignature)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, aerodromePool) {
			t.Fatalf("expected aerodrome pool target, got %s", session.Draft.TargetAddress)
		}
		if !strings.Contains(session.Draft.QueryPlan, "sqrt_price_x96_to_price") {
			t.Fatalf("expected v3-like price calc op in query plan, got %s", session.Draft.QueryPlan)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "Aerodrome Pool 价格") {
			t.Fatalf("expected default DEX preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("create baseswap tx preset", func(t *testing.T) {
		bot.startMonitorWizard(chatID, user)
		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected tx create session")
		}

		for _, input := range []string{"transaction", "8453", "skip", "baseswap_tx"} {
			if err := bot.advanceWizard(session, input); err != nil {
				t.Fatalf("advance tx wizard with %q: %v", input, err)
			}
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected tx DEX preset arg step, got %s", session.Step)
		}
		if session.DEXPresetKind != dexPresetBaseSwapTx {
			t.Fatalf("expected baseswap tx preset kind, got %s", session.DEXPresetKind)
		}

		if err := bot.advanceWizard(session, baseswapPool); err != nil {
			t.Fatalf("apply baseswap tx preset: %v", err)
		}
		if session.Step != stepTxDirection {
			t.Fatalf("expected tx direction step after tx preset, got %s", session.Step)
		}
		if !strings.EqualFold(session.Draft.TargetAddress, baseswapPool) {
			t.Fatalf("expected baseswap pool tx target, got %s", session.Draft.TargetAddress)
		}
		if session.Draft.Name == "" || !strings.Contains(session.Draft.Name, "BaseSwap Pool 交易") {
			t.Fatalf("expected default DEX tx preset name, got %s", session.Draft.Name)
		}

		bot.clearSession(user.TelegramID)
	})

	t.Run("edit dex preset arg", func(t *testing.T) {
		queryPlan, err := contract.BuildUniswapPoolPriceQueryPlan(uniswapPool)
		if err != nil {
			t.Fatalf("build uniswap price plan: %v", err)
		}
		config := &models.MonitorConfig{
			UserID:             user.ID,
			ChainID:            eth.ChainID,
			MonitorType:        string(models.MonitorTypeState),
			Name:               "Uniswap Pool Price",
			TargetAddress:      uniswapPool,
			MethodSignature:    "Uniswap pool price",
			QueryPlan:          queryPlan,
			ReturnType:         "uint256",
			ThresholdCondition: string(models.ThresholdAbove),
			BalanceThreshold:   "1",
			CheckInterval:      60,
			IsActive:           true,
		}
		mustCreateMonitorConfig(t, db, config)

		message, started := bot.handleEditMonitor(chatID, user, fmt.Sprint(config.ID))
		if !started || message != "" {
			t.Fatalf("expected DEX preset edit session to start, got started=%v message=%q", started, message)
		}

		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected DEX preset edit session")
		}
		if err := bot.advanceWizard(session, "预设参数"); err != nil {
			t.Fatalf("select DEX preset arg field: %v", err)
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, otherUniswapPool); err != nil {
			t.Fatalf("apply DEX preset arg edit: %v", err)
		}

		persisted, err := db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load edited DEX preset monitor: %v", err)
		}
		if persisted == nil || !strings.EqualFold(persisted.TargetAddress, otherUniswapPool) {
			t.Fatalf("expected edited DEX preset target, got %#v", persisted)
		}
		if !strings.Contains(persisted.QueryPlan, "sqrt_price_x96_to_price") {
			t.Fatalf("expected rebuilt DEX query plan to remain a v3 price preset, got %s", persisted.QueryPlan)
		}
	})

	t.Run("edit uniswap v4 preset arg", func(t *testing.T) {
		poolManager, queryPlan, canonicalInput, poolID, err := contract.BuildUniswapV4PoolPriceQueryPlanForChain(1, uniswapV4PoolKey)
		if err != nil {
			t.Fatalf("build uniswap v4 price plan: %v", err)
		}
		config := &models.MonitorConfig{
			UserID:             user.ID,
			ChainID:            eth.ChainID,
			MonitorType:        string(models.MonitorTypeState),
			Name:               "Uniswap V4 Pool Price",
			TargetAddress:      poolManager,
			MethodSignature:    "Uniswap V4 pool price",
			MethodParams:       buildDEXPresetMetadata(canonicalInput, poolID),
			QueryPlan:          queryPlan,
			ReturnType:         "uint256",
			ThresholdCondition: string(models.ThresholdAbove),
			BalanceThreshold:   "1",
			CheckInterval:      60,
			IsActive:           true,
		}
		mustCreateMonitorConfig(t, db, config)

		message, started := bot.handleEditMonitor(chatID, user, fmt.Sprint(config.ID))
		if !started || message != "" {
			t.Fatalf("expected DEX preset edit session to start, got started=%v message=%q", started, message)
		}

		session, ok := bot.getSession(user.TelegramID)
		if !ok {
			t.Fatalf("expected DEX preset edit session")
		}
		if err := bot.advanceWizard(session, "预设参数"); err != nil {
			t.Fatalf("select DEX preset arg field: %v", err)
		}
		if session.Step != stepProtocolPresetArg {
			t.Fatalf("expected DEX preset arg step, got %s", session.Step)
		}
		if err := bot.advanceWizard(session, "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2,0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48,500,10"); err != nil {
			t.Fatalf("apply DEX preset arg edit: %v", err)
		}

		persisted, err := db.GetMonitorConfig(config.ID)
		if err != nil {
			t.Fatalf("load edited DEX preset monitor: %v", err)
		}
		if persisted == nil || !strings.EqualFold(persisted.TargetAddress, uniswapV4PoolManager) {
			t.Fatalf("expected edited DEX preset target, got %#v", persisted)
		}
		if !strings.Contains(persisted.QueryPlan, "uniswap_v4_slot0_to_price") {
			t.Fatalf("expected rebuilt DEX query plan to remain a v4 price preset, got %s", persisted.QueryPlan)
		}
		presetArg, ok := extractDEXPresetArg(persisted)
		if !ok || !strings.EqualFold(presetArg, canonicalInput) {
			t.Fatalf("expected canonical stored preset arg, got %q", presetArg)
		}
		persistedPoolID, ok := dexPresetMetadataString(persisted.MethodParams, dexPresetMetadataPoolIDKey)
		if !ok || !strings.EqualFold(persistedPoolID, poolID) {
			t.Fatalf("expected stored pool id, got %q", persistedPoolID)
		}
	})
}

func TestWizardAutoCompletesABIFromEtherscan(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	testutil.SeedChain(t, db, eth)
	user := testutil.SeedUser(t, db, 50005)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"status": "1",
			"message": "OK",
			"result": [{
				"ABI": "[{\"type\":\"function\",\"name\":\"slot0\",\"stateMutability\":\"view\",\"inputs\":[],\"outputs\":[{\"name\":\"sqrtPriceX96\",\"type\":\"uint160\"},{\"name\":\"tick\",\"type\":\"int24\"},{\"name\":\"observationIndex\",\"type\":\"uint16\"}]}]",
				"Proxy": "0",
				"Implementation": ""
			}]
		}`)
	}))
	defer server.Close()

	t.Setenv("ETHERSCAN_API_KEY", "test-key")
	t.Setenv("ETHERSCAN_API_URL", server.URL)

	bot := &Bot{
		storage:  db,
		log:      zap.NewNop(),
		sessions: make(map[int64]*monitorWizardSession),
	}

	const chatID int64 = 50005
	bot.startMonitorWizard(chatID, user)
	session, ok := bot.getSession(user.TelegramID)
	if !ok {
		t.Fatal("expected wizard session")
	}

	for _, input := range []string{
		"state",
		"1",
		"skip",
		"0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640",
		"slot0()",
		"[]",
		"skip",
		"skip",
		"string",
		"not_equals",
		"60",
	} {
		if err := bot.advanceWizard(session, input); err != nil {
			t.Fatalf("advance wizard with %q: %v", input, err)
		}
	}

	configs, err := db.GetUserMonitorConfigs(user.ID)
	if err != nil {
		t.Fatalf("load saved configs: %v", err)
	}
	if len(configs) != 1 {
		t.Fatalf("expected 1 saved config, got %d", len(configs))
	}

	config := configs[0]
	if !strings.Contains(config.MethodABI, `"name":"slot0"`) {
		t.Fatalf("expected Etherscan-derived ABI to be saved, got %s", config.MethodABI)
	}
	if config.ReturnType != "(uint160,int24,uint16)" {
		t.Fatalf("expected inferred tuple return type, got %s", config.ReturnType)
	}
}

func TestWizardAutoCompletesWriteMethodABIFromEtherscan(t *testing.T) {
	db := testutil.NewTestDB(t)
	eth := testutil.LoadChain(t, 1)
	testutil.SeedChain(t, db, eth)
	user := testutil.SeedUser(t, db, 50006)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"status": "1",
			"message": "OK",
			"result": [{
				"ABI": "[{\"type\":\"function\",\"name\":\"approve\",\"stateMutability\":\"nonpayable\",\"inputs\":[{\"name\":\"spender\",\"type\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\"}]}]",
				"Proxy": "0",
				"Implementation": ""
			}]
		}`)
	}))
	defer server.Close()

	t.Setenv("ETHERSCAN_API_KEY", "test-key")
	t.Setenv("ETHERSCAN_API_URL", server.URL)

	bot := &Bot{
		storage:  db,
		log:      zap.NewNop(),
		sessions: make(map[int64]*monitorWizardSession),
	}

	const chatID int64 = 50006
	bot.startMonitorWizard(chatID, user)
	session, ok := bot.getSession(user.TelegramID)
	if !ok {
		t.Fatal("expected wizard session")
	}

	for _, input := range []string{
		"state",
		"1",
		"skip",
		"0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2",
		"approve(address,uint256)",
		"[\"0x111111125421ca6dc452d289314280a0f8842a65\",\"1\"]",
		"0x000000000000000000000000000000000000dEaD",
		"0",
		"bool",
		"not_equals",
		"60",
	} {
		if err := bot.advanceWizard(session, input); err != nil {
			t.Fatalf("advance wizard with %q: %v", input, err)
		}
	}

	configs, err := db.GetUserMonitorConfigs(user.ID)
	if err != nil {
		t.Fatalf("load saved configs: %v", err)
	}
	if len(configs) != 1 {
		t.Fatalf("expected 1 saved config, got %d", len(configs))
	}

	config := configs[0]
	if !strings.Contains(config.MethodABI, `"name":"approve"`) {
		t.Fatalf("expected Etherscan-derived write ABI to be saved, got %s", config.MethodABI)
	}
	if config.ReturnType != "bool" {
		t.Fatalf("expected inferred bool return type, got %s", config.ReturnType)
	}
	if config.MethodFrom != "0x000000000000000000000000000000000000dEaD" || config.MethodValue != "0" {
		t.Fatalf("expected method call context to persist, got from=%q value=%q", config.MethodFrom, config.MethodValue)
	}
}

func newWizardCallback(userID int64, chatID int64, data string) *tgbotapi.CallbackQuery {
	return &tgbotapi.CallbackQuery{
		ID:   fmt.Sprintf("cb-%d-%s", userID, data),
		From: &tgbotapi.User{ID: userID},
		Message: &tgbotapi.Message{
			Chat: &tgbotapi.Chat{
				ID:   chatID,
				Type: "private",
			},
		},
		Data: data,
	}
}

func keyboardCallbackData(markup tgbotapi.InlineKeyboardMarkup) map[string]bool {
	got := make(map[string]bool)
	for _, row := range markup.InlineKeyboard {
		for _, button := range row {
			if button.CallbackData != nil {
				got[*button.CallbackData] = true
			}
		}
	}
	return got
}

func mustCreateMonitorConfig(t *testing.T, db *storage.DB, config *models.MonitorConfig) {
	t.Helper()
	if err := db.CreateMonitorConfig(config); err != nil {
		t.Fatalf("create monitor config: %v", err)
	}
}

func assertMonitorRowCount(t *testing.T, db *storage.DB, table string, monitorID int64, want int) {
	t.Helper()
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE monitor_config_id = ?", table)
	var got int
	if err := db.Conn().QueryRow(query, monitorID).Scan(&got); err != nil {
		t.Fatalf("count rows in %s: %v", table, err)
	}
	if got != want {
		t.Fatalf("expected %d rows in %s for monitor %d, got %d", want, table, monitorID, got)
	}
}
