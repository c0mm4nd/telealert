package monitor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"go.uber.org/zap"
)

// StateMonitor monitors contract state by calling contract methods via eth_call.
type StateMonitor struct {
	config     *models.MonitorConfig
	client     *chain.Client
	chainInfo  *models.Chain
	alertQueue *alert.Queue
	storage    *storage.DB
	log        *zap.Logger

	stopCh chan struct{}
	done   chan struct{}
}

// NewStateMonitor creates a new state monitor
func NewStateMonitor(
	config *models.MonitorConfig,
	client *chain.Client,
	chainInfo *models.Chain,
	alertQueue *alert.Queue,
	storage *storage.DB,
	log *zap.Logger,
) *StateMonitor {
	return &StateMonitor{
		config:     config,
		client:     client,
		chainInfo:  chainInfo,
		alertQueue: alertQueue,
		storage:    storage,
		log:        log,
		stopCh:     make(chan struct{}),
		done:       make(chan struct{}),
	}
}

// Start starts the monitor
func (m *StateMonitor) Start(ctx context.Context) error {
	go m.run(ctx)
	return nil
}

// Stop stops the monitor
func (m *StateMonitor) Stop() error {
	close(m.stopCh)
	<-m.done
	return nil
}

// Type returns the monitor type
func (m *StateMonitor) Type() string {
	return "state"
}

// IsRunning checks if the monitor is running
func (m *StateMonitor) IsRunning() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

// run is the main monitoring loop
func (m *StateMonitor) run(ctx context.Context) {
	defer close(m.done)

	ticker := time.NewTicker(time.Duration(m.config.CheckInterval) * time.Second)
	defer ticker.Stop()

	m.log.Info("State monitor started",
		zap.Int64("config_id", m.config.ID),
		zap.String("name", m.config.Name),
		zap.String("method", m.config.MethodSignature),
	)

	// Initial check
	if err := m.check(ctx); err != nil {
		m.log.Error("Initial check failed", zap.Error(err))
	}

	for {
		select {
		case <-ctx.Done():
			m.log.Info("Monitor stopped by context", zap.Int64("config_id", m.config.ID))
			return
		case <-m.stopCh:
			m.log.Info("Monitor stopped", zap.Int64("config_id", m.config.ID))
			return
		case <-ticker.C:
			if err := m.check(ctx); err != nil {
				m.log.Error("Check failed",
					zap.Int64("config_id", m.config.ID),
					zap.Error(err),
				)
			}
		}
	}
}

// check performs a state check
func (m *StateMonitor) check(ctx context.Context) (err error) {
	checkedAt := time.Now()
	defer persistMonitorCheckState(m.storage, m.log, m.config, checkedAt, &err, m.Type())

	result, err := m.executeQuery(ctx)
	if err != nil {
		return fmt.Errorf("contract call failed: %w", err)
	}

	currentValue := result.StringValue
	comparisonTarget := m.comparisonTarget()

	shouldAlert, err := contract.CompareValues(
		currentValue,
		m.config.LastValue,
		comparisonTarget,
		m.config.ThresholdCondition,
		m.config.ReturnType,
	)
	if err != nil {
		return fmt.Errorf("comparison failed: %w", err)
	}

	if shouldAlert {
		alert := &models.Alert{
			MonitorConfigID: m.config.ID,
			UserID:          m.config.UserID,
			AlertType:       "state",
			Title:           fmt.Sprintf("合约状态变化 - %s", m.config.Name),
			Message:         m.formatMessage(m.config.LastValue, currentValue),
			BlockNumber:     0,
		}

		if !m.alertQueue.Push(alert) {
			m.log.Warn("Alert queue full",
				zap.Int64("config_id", m.config.ID),
			)
		} else {
			m.log.Info("Alert queued",
				zap.Int64("config_id", m.config.ID),
				zap.String("old_value", m.config.LastValue),
				zap.String("new_value", currentValue),
			)
		}
	}

	m.config.LastValue = currentValue
	m.config.QueryCount++
	return nil
}

func (m *StateMonitor) executeQuery(ctx context.Context) (*contract.CallResult, error) {
	if strings.TrimSpace(m.config.QueryPlan) != "" {
		return contract.ExecuteQueryPlan(ctx, m.client.Client(), m.config.TargetAddress, m.config.QueryPlan)
	}

	methodABI := strings.TrimSpace(m.config.MethodABI)
	if methodABI == "" {
		var err error
		methodABI, resolvedReturnType, _, err := contract.BuildMethodABIWithAutoComplete(
			ctx,
			m.config.ChainID,
			m.config.TargetAddress,
			m.config.MethodSignature,
			m.config.ReturnType,
		)
		if err != nil {
			return nil, err
		}
		m.config.MethodABI = methodABI
		if strings.TrimSpace(resolvedReturnType) != "" {
			m.config.ReturnType = resolvedReturnType
		}
	}

	methodInfo, err := contract.DescribeMethod(methodABI, m.config.MethodSignature)
	if err != nil {
		return nil, err
	}
	m.config.ReturnType = applyStateMethodReturnTypeDefaults(m.config, methodInfo, m.config.ReturnType)

	result, err := contract.CallReadOnlyMethod(ctx, m.client.Client(), &contract.MethodCall{
		ContractAddress: m.config.TargetAddress,
		MethodSignature: m.config.MethodSignature,
		MethodABI:       methodABI,
		Params:          m.config.MethodParams,
		FromAddress:     m.config.MethodFrom,
		Value:           m.config.MethodValue,
	})
	if err != nil {
		if stateMethodUsesSimulationStatus(m.config, methodInfo, m.config.ReturnType) {
			return simulatedWriteStatusResult(false), nil
		}
		return nil, err
	}
	if stateMethodUsesSimulationStatus(m.config, methodInfo, m.config.ReturnType) && methodInfo.OutputCount == 0 {
		return simulatedWriteStatusResult(true), nil
	}

	return result, nil
}

func (m *StateMonitor) comparisonTarget() string {
	switch m.config.ThresholdCondition {
	case string(models.ThresholdEquals), string(models.ThresholdContains):
		return m.config.ExpectedValue
	default:
		return m.config.BalanceThreshold
	}
}

// formatMessage formats the alert message
func (m *StateMonitor) formatMessage(oldValue, newValue string) string {
	if oldValue == "" {
		return fmt.Sprintf("当前值: %s", newValue)
	}

	return fmt.Sprintf("变化:\n  之前: %s\n  现在: %s\n  条件: %s",
		oldValue,
		newValue,
		m.config.ThresholdCondition,
	)
}
