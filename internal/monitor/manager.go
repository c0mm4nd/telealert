package monitor

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	commonabi "github.com/c0mm4nd/telealert/pkg/abi"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/ethereum/go-ethereum/common"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"go.uber.org/zap"
)

// Manager manages all monitor instances
type Manager struct {
	monitors   map[int64]Monitor // config_id -> Monitor
	storage    *storage.DB
	chainMgr   *chain.Manager
	alertQueue *alert.Queue
	log        *zap.Logger

	mu     sync.RWMutex
	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
}

// NewManager creates a new monitor manager
func NewManager(
	storage *storage.DB,
	chainMgr *chain.Manager,
	alertQueue *alert.Queue,
	log *zap.Logger,
) *Manager {
	ctx, cancel := context.WithCancel(context.Background())

	return &Manager{
		monitors:   make(map[int64]Monitor),
		storage:    storage,
		chainMgr:   chainMgr,
		alertQueue: alertQueue,
		log:        log,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Start starts the monitor manager
func (m *Manager) Start(ctx context.Context) {
	m.log.Info("Monitor manager starting...")

	// Load and start all active monitors
	configs, err := m.storage.GetActiveMonitorConfigs()
	if err != nil {
		m.log.Error("Failed to load active monitor configs", zap.Error(err))
		return
	}

	m.log.Info("Loading active monitors", zap.Int("count", len(configs)))

	for _, config := range configs {
		if err := m.AddMonitor(config); err != nil {
			m.log.Error("Failed to add monitor",
				zap.Int64("config_id", config.ID),
				zap.String("name", config.Name),
				zap.Error(err),
			)
		}
	}

	// Start health check loop
	m.wg.Add(1)
	go m.healthCheckLoop()

	m.log.Info("Monitor manager started",
		zap.Int("active_monitors", len(m.monitors)),
	)
}

// AddMonitor adds and starts a new monitor
func (m *Manager) AddMonitor(config *models.MonitorConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if already exists
	if _, exists := m.monitors[config.ID]; exists {
		return fmt.Errorf("monitor %d already exists", config.ID)
	}

	// Create monitor based on type
	monitor, err := m.createMonitor(config)
	if err != nil {
		return err
	}

	// Start monitor
	if err := monitor.Start(m.ctx); err != nil {
		return fmt.Errorf("failed to start monitor: %w", err)
	}

	m.monitors[config.ID] = monitor

	m.log.Info("Monitor added",
		zap.Int64("config_id", config.ID),
		zap.String("name", config.Name),
		zap.String("type", monitor.Type()),
	)

	return nil
}

// RemoveMonitor removes and stops a monitor
func (m *Manager) RemoveMonitor(configID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	monitor, exists := m.monitors[configID]
	if !exists {
		return fmt.Errorf("monitor %d not found", configID)
	}

	if err := monitor.Stop(); err != nil {
		m.log.Error("Failed to stop monitor",
			zap.Int64("config_id", configID),
			zap.Error(err),
		)
	}

	delete(m.monitors, configID)

	m.log.Info("Monitor removed", zap.Int64("config_id", configID))

	return nil
}

// createMonitor creates a monitor instance based on config type
func (m *Manager) createMonitor(config *models.MonitorConfig) (Monitor, error) {
	// Get chain client
	client, err := m.chainMgr.GetClient(config.ChainID)
	if err != nil {
		return nil, fmt.Errorf("failed to get chain client: %w", err)
	}

	// Get chain info
	chainInfo, err := m.chainMgr.GetChain(config.ChainID)
	if err != nil {
		return nil, fmt.Errorf("failed to get chain info: %w", err)
	}

	// Create monitor based on type
	switch config.MonitorType {
	case string(models.MonitorTypeState):
		return NewStateMonitor(config, client, chainInfo, m.alertQueue, m.storage, m.log), nil

	case string(models.MonitorTypeBalance):
		// Legacy balance monitoring or new state monitoring
		if config.IsStateMonitor() {
			return NewStateMonitor(config, client, chainInfo, m.alertQueue, m.storage, m.log), nil
		}
		return NewBalanceMonitor(config, client, chainInfo, m.alertQueue, m.storage, m.log), nil

	case string(models.MonitorTypeEvent):
		return NewEventMonitor(config, client, chainInfo, m.alertQueue, m.storage, m.log), nil

	case string(models.MonitorTypeTransaction):
		return NewTransactionMonitor(config, client, chainInfo, m.alertQueue, m.storage, m.log), nil

	default:
		return nil, fmt.Errorf("unknown monitor type: %s", config.MonitorType)
	}
}

// healthCheckLoop periodically checks monitor health
func (m *Manager) healthCheckLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.performHealthCheck()
		}
	}
}

// performHealthCheck checks all monitors and restarts if needed
func (m *Manager) performHealthCheck() {
	m.mu.RLock()
	monitorIDs := make([]int64, 0, len(m.monitors))
	for id := range m.monitors {
		monitorIDs = append(monitorIDs, id)
	}
	m.mu.RUnlock()

	for _, id := range monitorIDs {
		m.mu.RLock()
		monitor, exists := m.monitors[id]
		m.mu.RUnlock()

		if !exists {
			continue
		}

		if !monitor.IsRunning() {
			m.log.Warn("Monitor not running, attempting restart",
				zap.Int64("config_id", id),
			)

			// Reload config and restart
			config, err := m.storage.GetMonitorConfig(id)
			if err != nil {
				m.log.Error("Failed to reload config",
					zap.Int64("config_id", id),
					zap.Error(err),
				)
				continue
			}

			if config == nil || !config.IsActive {
				m.log.Info("Config no longer active, removing monitor",
					zap.Int64("config_id", id),
				)
				m.RemoveMonitor(id)
				continue
			}

			// Try to restart
			if err := monitor.Start(m.ctx); err != nil {
				m.log.Error("Failed to restart monitor",
					zap.Int64("config_id", id),
					zap.Error(err),
				)
			} else {
				m.log.Info("Monitor restarted",
					zap.Int64("config_id", id),
				)
			}
		}
	}
}

// GetMonitor returns a monitor by config ID
func (m *Manager) GetMonitor(configID int64) (Monitor, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	monitor, exists := m.monitors[configID]
	return monitor, exists
}

// GetStats returns manager statistics
func (m *Manager) GetStats() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := map[string]interface{}{
		"total_monitors": len(m.monitors),
		"by_type":        make(map[string]int),
	}

	byType := stats["by_type"].(map[string]int)
	for _, monitor := range m.monitors {
		byType[monitor.Type()]++
	}

	return stats
}

// Stop stops all monitors
func (m *Manager) Stop() {
	m.log.Info("Stopping monitor manager...")

	m.cancel()

	m.mu.Lock()
	for id, monitor := range m.monitors {
		if err := monitor.Stop(); err != nil {
			m.log.Error("Failed to stop monitor",
				zap.Int64("config_id", id),
				zap.Error(err),
			)
		}
	}
	m.monitors = make(map[int64]Monitor)
	m.mu.Unlock()

	m.log.Info("Monitor manager stopped")
}

// Wait waits for the manager to shutdown
func (m *Manager) Wait() {
	m.wg.Wait()
}

func (m *Manager) PreviewCurrentValue(ctx context.Context, config *models.MonitorConfig) (string, error) {
	client, err := m.chainMgr.GetClient(config.ChainID)
	if err != nil {
		return "", fmt.Errorf("failed to get chain client: %w", err)
	}

	if config.MonitorType == string(models.MonitorTypeState) || config.IsStateMonitor() {
		if strings.TrimSpace(config.QueryPlan) != "" {
			result, err := contract.ExecuteQueryPlan(ctx, client.Client(), config.TargetAddress, config.QueryPlan)
			if err != nil {
				return "", fmt.Errorf("execute query plan: %w", err)
			}
			return result.StringValue, nil
		}

		methodABI := strings.TrimSpace(config.MethodABI)
		if methodABI == "" {
			if strings.TrimSpace(config.MethodSignature) == "" || strings.TrimSpace(config.ReturnType) == "" {
				return "", fmt.Errorf("state preview requires method_signature and return_type")
			}
			methodABI, _, _, err = contract.BuildMethodABIWithAutoComplete(
				ctx,
				config.ChainID,
				config.TargetAddress,
				config.MethodSignature,
				config.ReturnType,
			)
			if err != nil {
				return "", fmt.Errorf("build method abi: %w", err)
			}
		}

		methodInfo, err := contract.DescribeMethod(methodABI, config.MethodSignature)
		if err != nil {
			return "", fmt.Errorf("describe method: %w", err)
		}
		config.ReturnType = applyStateMethodReturnTypeDefaults(config, methodInfo, config.ReturnType)

		result, err := contract.CallReadOnlyMethod(ctx, client.Client(), &contract.MethodCall{
			ContractAddress: config.TargetAddress,
			MethodSignature: config.MethodSignature,
			MethodABI:       methodABI,
			Params:          config.MethodParams,
			FromAddress:     config.MethodFrom,
			Value:           config.MethodValue,
		})
		if err != nil {
			if stateMethodUsesSimulationStatus(config, methodInfo, config.ReturnType) {
				return simulatedWriteStatusResult(false).StringValue, nil
			}
			return "", fmt.Errorf("call simulated method: %w", err)
		}
		if stateMethodUsesSimulationStatus(config, methodInfo, config.ReturnType) && methodInfo.OutputCount == 0 {
			return simulatedWriteStatusResult(true).StringValue, nil
		}
		return result.StringValue, nil
	}

	if config.MonitorType == string(models.MonitorTypeBalance) {
		if config.TokenAddress == "" {
			balance, err := client.GetBalance(ctx, common.HexToAddress(config.TargetAddress), nil)
			if err != nil {
				return "", fmt.Errorf("get native balance: %w", err)
			}
			return balance.String(), nil
		}

		result, err := contract.CallReadOnlyMethod(ctx, client.Client(), &contract.MethodCall{
			ContractAddress: config.TokenAddress,
			MethodSignature: "balanceOf(address)",
			MethodABI:       commonabi.ERC20ABI,
			Params:          []interface{}{config.TargetAddress},
		})
		if err != nil {
			return "", fmt.Errorf("get token balance: %w", err)
		}
		return result.StringValue, nil
	}

	return "", fmt.Errorf("preview is unsupported for monitor type: %s", config.MonitorType)
}
