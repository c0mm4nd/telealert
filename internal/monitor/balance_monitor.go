package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	commonabi "github.com/c0mm4nd/telealert/pkg/abi"
	"github.com/c0mm4nd/telealert/pkg/contract"
	"github.com/ethereum/go-ethereum/common"
	"go.uber.org/zap"
)

type BalanceMonitor struct {
	config     *models.MonitorConfig
	client     *chain.Client
	chainInfo  *models.Chain
	alertQueue *alert.Queue
	storage    *storage.DB
	log        *zap.Logger

	stopCh chan struct{}
	done   chan struct{}
}

func NewBalanceMonitor(
	config *models.MonitorConfig,
	client *chain.Client,
	chainInfo *models.Chain,
	alertQueue *alert.Queue,
	storage *storage.DB,
	log *zap.Logger,
) *BalanceMonitor {
	return &BalanceMonitor{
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

func (m *BalanceMonitor) Start(ctx context.Context) error {
	go m.run(ctx)
	return nil
}

func (m *BalanceMonitor) Stop() error {
	close(m.stopCh)
	<-m.done
	return nil
}

func (m *BalanceMonitor) Type() string {
	return "balance"
}

func (m *BalanceMonitor) IsRunning() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *BalanceMonitor) run(ctx context.Context) {
	defer close(m.done)

	ticker := time.NewTicker(time.Duration(m.config.CheckInterval) * time.Second)
	defer ticker.Stop()

	m.log.Info("Balance monitor started",
		zap.Int64("config_id", m.config.ID),
		zap.String("name", m.config.Name),
	)

	if err := m.check(ctx); err != nil {
		m.log.Error("Initial balance check failed", zap.Error(err))
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			if err := m.check(ctx); err != nil {
				m.log.Error("Balance check failed",
					zap.Int64("config_id", m.config.ID),
					zap.Error(err),
				)
			}
		}
	}
}

func (m *BalanceMonitor) check(ctx context.Context) (err error) {
	checkedAt := time.Now()
	defer persistMonitorCheckState(m.storage, m.log, m.config, checkedAt, &err, m.Type())

	currentBalance, err := m.getCurrentBalance(ctx)
	if err != nil {
		return err
	}

	blockNumber, err := m.client.GetLatestBlockNumber(ctx)
	if err != nil {
		return fmt.Errorf("get latest block: %w", err)
	}

	shouldAlert, err := contract.CompareValues(
		currentBalance,
		m.config.LastBalance,
		m.config.BalanceThreshold,
		m.config.ThresholdCondition,
		"uint256",
	)
	if err != nil {
		return fmt.Errorf("compare balances: %w", err)
	}

	if shouldAlert {
		alertMessage := fmt.Sprintf("变化:\n  之前: %s\n  现在: %s\n  条件: %s",
			m.config.LastBalance,
			currentBalance,
			m.config.ThresholdCondition,
		)

		queued := m.alertQueue.Push(&models.Alert{
			MonitorConfigID: m.config.ID,
			UserID:          m.config.UserID,
			AlertType:       "balance",
			Title:           fmt.Sprintf("余额变化 - %s", m.config.Name),
			Message:         alertMessage,
			BlockNumber:     int64(blockNumber),
		})
		if !queued {
			m.log.Warn("Alert queue full", zap.Int64("config_id", m.config.ID))
		}
	}

	m.config.LastBalance = currentBalance
	m.config.LastCheckedBlock = int64(blockNumber)
	m.config.QueryCount++
	return nil
}

func (m *BalanceMonitor) getCurrentBalance(ctx context.Context) (string, error) {
	if m.config.TokenAddress == "" {
		balance, err := m.client.GetBalance(ctx, common.HexToAddress(m.config.TargetAddress), nil)
		if err != nil {
			return "", fmt.Errorf("get native balance: %w", err)
		}
		return balance.String(), nil
	}

	result, err := contract.CallReadOnlyMethod(ctx, m.client.Client(), &contract.MethodCall{
		ContractAddress: m.config.TokenAddress,
		MethodSignature: "balanceOf(address)",
		MethodABI:       commonabi.ERC20ABI,
		Params:          []interface{}{m.config.TargetAddress},
	})
	if err != nil {
		return "", fmt.Errorf("get token balance: %w", err)
	}

	return result.StringValue, nil
}
