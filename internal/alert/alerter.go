package alert

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"go.uber.org/zap"
)

// Alerter manages alert sending
type Alerter struct {
	queue     *Queue
	throttler *Throttler
	storage   *storage.DB
	log       *zap.Logger

	// Sender interface (will be implemented by bot)
	sender AlertSender

	// Control
	wg     sync.WaitGroup
	closed bool
	mu     sync.Mutex
}

// AlertSender interface for sending alerts
type AlertSender interface {
	SendAlert(userID int64, message string) error
}

// NewAlerter creates a new alerter
func NewAlerter(queue *Queue, throttler *Throttler, storage *storage.DB, log *zap.Logger) *Alerter {
	return &Alerter{
		queue:     queue,
		throttler: throttler,
		storage:   storage,
		log:       log,
	}
}

// SetSender sets the alert sender
func (a *Alerter) SetSender(sender AlertSender) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sender = sender
}

// Start starts the alerter
func (a *Alerter) Start(ctx context.Context) {
	a.wg.Add(1)
	go a.run(ctx)

	// Cleanup goroutine
	a.wg.Add(1)
	go a.cleanupLoop(ctx)

	a.log.Info("Alerter started")
}

// run processes alerts from the queue
func (a *Alerter) run(ctx context.Context) {
	defer a.wg.Done()

	for {
		alert, ok := a.queue.Pop(ctx)
		if !ok {
			return
		}

		if err := a.processAlert(alert); err != nil {
			a.log.Error("Failed to process alert",
				zap.Int64("alert_id", alert.ID),
				zap.Error(err),
			)
		}
	}
}

// processAlert processes a single alert
func (a *Alerter) processAlert(alert *models.Alert) error {
	// Check if should send
	if !a.throttler.ShouldSendAlert(alert) {
		a.log.Debug("Alert throttled",
			zap.Int64("alert_id", alert.ID),
			zap.Int64("user_id", alert.UserID),
		)
		return nil
	}

	if alert.CreatedAt.IsZero() {
		alert.CreatedAt = time.Now()
	}

	// Save alert to database
	if err := a.storage.CreateAlert(alert); err != nil {
		return fmt.Errorf("failed to save alert: %w", err)
	}

	// Send alert if sender is configured
	a.mu.Lock()
	sender := a.sender
	a.mu.Unlock()

	if sender != nil {
		telegramID, message, err := a.resolveDelivery(alert)
		if err != nil {
			return err
		}

		if err := sender.SendAlert(telegramID, message); err != nil {
			a.log.Error("Failed to send alert",
				zap.Int64("alert_id", alert.ID),
				zap.Int64("user_id", alert.UserID),
				zap.Int64("telegram_id", telegramID),
				zap.Error(err),
			)

			// Increment retry count
			if err := a.storage.IncrementAlertRetry(alert.ID); err != nil {
				a.log.Error("Failed to increment retry count", zap.Error(err))
			}

			return err
		}

		// Mark as sent
		if err := a.storage.MarkAlertSent(alert.ID); err != nil {
			a.log.Error("Failed to mark alert as sent", zap.Error(err))
		}

		// Record for deduplication
		if err := a.throttler.RecordAlert(alert); err != nil {
			a.log.Error("Failed to record alert for dedup", zap.Error(err))
		}

		a.log.Info("Alert sent",
			zap.Int64("alert_id", alert.ID),
			zap.Int64("user_id", alert.UserID),
			zap.String("type", alert.AlertType),
		)
	} else {
		a.log.Warn("No alert sender configured, alert not sent",
			zap.Int64("alert_id", alert.ID),
		)
	}

	return nil
}

func (a *Alerter) resolveDelivery(alert *models.Alert) (int64, string, error) {
	user, err := a.storage.GetUserByID(alert.UserID)
	if err != nil {
		return 0, "", fmt.Errorf("failed to load user: %w", err)
	}
	if user == nil {
		return 0, "", fmt.Errorf("user %d not found", alert.UserID)
	}

	config, err := a.storage.GetMonitorConfig(alert.MonitorConfigID)
	if err != nil {
		return 0, "", fmt.Errorf("failed to load monitor config: %w", err)
	}
	if config == nil {
		return 0, "", fmt.Errorf("monitor config %d not found", alert.MonitorConfigID)
	}

	chain, err := a.storage.GetChainByChainID(config.ChainID)
	if err != nil {
		return 0, "", fmt.Errorf("failed to load chain info: %w", err)
	}

	message := alert.Message
	if chain != nil {
		message = FormatAlert(alert, config, chain)
	}

	return user.TelegramID, message, nil
}

// cleanupLoop periodically cleans up expired dedup keys
func (a *Alerter) cleanupLoop(ctx context.Context) {
	defer a.wg.Done()

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.throttler.CleanupExpired(); err != nil {
				a.log.Error("Failed to cleanup expired dedup keys", zap.Error(err))
			}
		}
	}
}

// Wait waits for the alerter to shutdown
func (a *Alerter) Wait() {
	a.wg.Wait()
	a.log.Info("Alerter stopped")
}

// Stop stops the alerter
func (a *Alerter) Stop() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	a.mu.Unlock()

	a.queue.Close()
}

// GetQueueStats returns queue statistics
func (a *Alerter) GetQueueStats() map[string]int {
	return map[string]int{
		"length":   a.queue.Len(),
		"capacity": a.queue.Cap(),
	}
}
