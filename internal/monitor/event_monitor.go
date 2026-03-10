package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
)

type EventMonitor struct {
	config     *models.MonitorConfig
	client     *chain.Client
	chainInfo  *models.Chain
	alertQueue *alert.Queue
	storage    *storage.DB
	log        *zap.Logger

	stopCh chan struct{}
	done   chan struct{}
}

func NewEventMonitor(
	config *models.MonitorConfig,
	client *chain.Client,
	chainInfo *models.Chain,
	alertQueue *alert.Queue,
	storage *storage.DB,
	log *zap.Logger,
) *EventMonitor {
	return &EventMonitor{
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

func (m *EventMonitor) Start(ctx context.Context) error {
	go m.run(ctx)
	return nil
}

func (m *EventMonitor) Stop() error {
	close(m.stopCh)
	<-m.done
	return nil
}

func (m *EventMonitor) Type() string {
	return "event"
}

func (m *EventMonitor) IsRunning() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *EventMonitor) run(ctx context.Context) {
	defer close(m.done)

	ticker := time.NewTicker(time.Duration(m.config.CheckInterval) * time.Second)
	defer ticker.Stop()

	m.log.Info("Event monitor started",
		zap.Int64("config_id", m.config.ID),
		zap.String("name", m.config.Name),
		zap.String("event", m.config.EventSignature),
	)

	if err := m.check(ctx); err != nil {
		m.log.Error("Initial event check failed", zap.Error(err))
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			if err := m.check(ctx); err != nil {
				m.log.Error("Event check failed",
					zap.Int64("config_id", m.config.ID),
					zap.Error(err),
				)
			}
		}
	}
}

func (m *EventMonitor) check(ctx context.Context) (err error) {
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

	topics, err := m.buildTopics()
	if err != nil {
		return err
	}

	logs, err := m.client.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: big.NewInt(fromBlock),
		ToBlock:   big.NewInt(int64(latestBlock)),
		Addresses: []common.Address{common.HexToAddress(m.config.TargetAddress)},
		Topics:    topics,
	})
	if err != nil {
		return fmt.Errorf("filter logs: %w", err)
	}

	for _, currentLog := range logs {
		eventData, err := m.formatEventData(currentLog)
		if err != nil {
			return err
		}

		queued := m.alertQueue.Push(&models.Alert{
			MonitorConfigID: m.config.ID,
			UserID:          m.config.UserID,
			AlertType:       "event",
			Title:           fmt.Sprintf("检测到事件 - %s", m.config.Name),
			Message:         fmt.Sprintf("检测到事件 %s", m.config.EventSignature),
			BlockNumber:     int64(currentLog.BlockNumber),
			TransactionHash: currentLog.TxHash.Hex(),
			EventData:       eventData,
		})
		if !queued {
			m.log.Warn("Alert queue full", zap.Int64("config_id", m.config.ID))
		}
	}

	m.config.LastCheckedBlock = int64(latestBlock)
	m.config.QueryCount++
	return nil
}

func (m *EventMonitor) buildTopics() ([][]common.Hash, error) {
	topics := make([][]common.Hash, 1, len(m.config.EventTopics)+1)
	topics[0] = []common.Hash{crypto.Keccak256Hash([]byte(m.config.EventSignature))}

	for _, rawTopic := range m.config.EventTopics {
		trimmed := strings.TrimSpace(rawTopic)
		if trimmed == "" || trimmed == "*" {
			topics = append(topics, nil)
			continue
		}

		topicHash, err := normalizeTopic(trimmed)
		if err != nil {
			return nil, err
		}
		topics = append(topics, []common.Hash{topicHash})
	}

	return topics, nil
}

func (m *EventMonitor) formatEventData(currentLog types.Log) (string, error) {
	payload := map[string]interface{}{
		"address": currentLog.Address.Hex(),
		"topics":  make([]string, 0, len(currentLog.Topics)),
		"data":    hexutil.Encode(currentLog.Data),
	}

	topics := payload["topics"].([]string)
	for _, topic := range currentLog.Topics {
		topics = append(topics, topic.Hex())
	}
	payload["topics"] = topics

	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal event data: %w", err)
	}

	return string(data), nil
}

func normalizeTopic(raw string) (common.Hash, error) {
	if common.IsHexAddress(raw) {
		return common.BytesToHash(common.HexToAddress(raw).Bytes()), nil
	}

	if len(raw) == 66 && strings.HasPrefix(raw, "0x") {
		return common.HexToHash(raw), nil
	}

	return common.Hash{}, fmt.Errorf("invalid event topic: %s", raw)
}
