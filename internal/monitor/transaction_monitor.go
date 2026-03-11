package monitor

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"go.uber.org/zap"
)

type TransactionMonitor struct {
	config     *models.MonitorConfig
	client     *chain.Client
	chainInfo  *models.Chain
	alertQueue *alert.Queue
	storage    *storage.DB
	log        *zap.Logger

	stopCh chan struct{}
	done   chan struct{}
}

func NewTransactionMonitor(
	config *models.MonitorConfig,
	client *chain.Client,
	chainInfo *models.Chain,
	alertQueue *alert.Queue,
	storage *storage.DB,
	log *zap.Logger,
) *TransactionMonitor {
	return &TransactionMonitor{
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

func (m *TransactionMonitor) Start(ctx context.Context) error {
	go m.run(ctx)
	return nil
}

func (m *TransactionMonitor) Stop() error {
	close(m.stopCh)
	<-m.done
	return nil
}

func (m *TransactionMonitor) Type() string {
	return "transaction"
}

func (m *TransactionMonitor) IsRunning() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *TransactionMonitor) run(ctx context.Context) {
	defer close(m.done)

	ticker := time.NewTicker(time.Duration(m.config.CheckInterval) * time.Second)
	defer ticker.Stop()

	m.log.Info("Transaction monitor started",
		zap.Int64("config_id", m.config.ID),
		zap.String("name", m.config.Name),
	)

	if err := m.check(ctx); err != nil {
		m.log.Error("Initial transaction check failed", zap.Error(err))
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			if err := m.check(ctx); err != nil {
				m.log.Error("Transaction check failed",
					zap.Int64("config_id", m.config.ID),
					zap.Error(err),
				)
			}
		}
	}
}

func (m *TransactionMonitor) check(ctx context.Context) (err error) {
	checkedAt := time.Now()
	defer persistMonitorCheckState(m.storage, m.log, m.config, checkedAt, &err, m.Type())

	latestBlock, err := m.client.GetLatestBlockNumber(ctx)
	if err != nil {
		return fmt.Errorf("get latest block: %w", err)
	}

	if m.config.LastCheckedBlock == 0 {
		m.config.LastCheckedBlock = int64(latestBlock)
		m.config.QueryCount++
		return nil
	}

	fromBlock := m.config.LastCheckedBlock + 1
	if fromBlock > int64(latestBlock) {
		m.config.QueryCount++
		return nil
	}

	if kind, ok := detectDEXTxPresetKind(m.config); ok {
		if err := m.checkDEXTrades(ctx, kind, fromBlock, int64(latestBlock)); err != nil {
			return err
		}
		m.config.LastCheckedBlock = int64(latestBlock)
		m.config.QueryCount++
		return nil
	}

	signer := types.LatestSignerForChainID(big.NewInt(m.chainInfo.ChainID))
	minValue := parseMinValue(m.config.MinValue)
	targetAddress := common.HexToAddress(m.config.TargetAddress)

	for blockNumber := fromBlock; blockNumber <= int64(latestBlock); blockNumber++ {
		block, err := m.client.GetBlockByNumber(ctx, big.NewInt(blockNumber))
		if err != nil {
			return fmt.Errorf("get block %d: %w", blockNumber, err)
		}

		for _, tx := range block.Transactions() {
			matched, direction, counterparty, err := matchTransaction(tx, signer, targetAddress, m.config.TxDirection)
			if err != nil || !matched {
				continue
			}
			if tx.Value() != nil && tx.Value().Cmp(minValue) < 0 {
				continue
			}

			queued := m.alertQueue.Push(&models.Alert{
				MonitorConfigID: m.config.ID,
				UserID:          m.config.UserID,
				AlertType:       "transaction",
				Title:           fmt.Sprintf("检测到交易 - %s", m.config.Name),
				Message:         fmt.Sprintf("金额: %s Wei\n方向: %s\n对手方: %s", tx.Value().String(), direction, counterparty),
				BlockNumber:     blockNumber,
				TransactionHash: tx.Hash().Hex(),
			})
			if !queued {
				m.log.Warn("Alert queue full", zap.Int64("config_id", m.config.ID))
			}
		}
	}

	m.config.LastCheckedBlock = int64(latestBlock)
	m.config.QueryCount++
	return nil
}

func matchTransaction(
	tx *types.Transaction,
	signer types.Signer,
	target common.Address,
	direction models.TxDirection,
) (bool, string, string, error) {
	from, err := types.Sender(signer, tx)
	if err != nil {
		return false, "", "", err
	}

	incoming := tx.To() != nil && strings.EqualFold(tx.To().Hex(), target.Hex())
	outgoing := strings.EqualFold(from.Hex(), target.Hex())

	switch direction {
	case models.TxDirectionIn:
		if incoming {
			return true, "接收", from.Hex(), nil
		}
	case models.TxDirectionOut:
		if outgoing {
			counterparty := "合约创建"
			if tx.To() != nil {
				counterparty = tx.To().Hex()
			}
			return true, "发送", counterparty, nil
		}
	default:
		if incoming {
			return true, "接收", from.Hex(), nil
		}
		if outgoing {
			counterparty := "合约创建"
			if tx.To() != nil {
				counterparty = tx.To().Hex()
			}
			return true, "发送", counterparty, nil
		}
	}

	return false, "", "", nil
}

func parseMinValue(raw string) *big.Int {
	if strings.TrimSpace(raw) == "" {
		return big.NewInt(0)
	}

	value := new(big.Int)
	if _, ok := value.SetString(strings.TrimSpace(raw), 10); ok {
		return value
	}

	return big.NewInt(0)
}
