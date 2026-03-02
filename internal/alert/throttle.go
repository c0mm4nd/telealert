package alert

import (
	"sync"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
)

// Throttler manages alert throttling and deduplication
type Throttler struct {
	storage     *storage.DB
	dedupWindow time.Duration
	maxRate     int // max alerts per user per minute

	// Rate limiting
	userRates map[int64]*userRateLimit
	mu        sync.RWMutex
}

// userRateLimit tracks alert rate for a user
type userRateLimit struct {
	count      int
	windowStart time.Time
	mu         sync.Mutex
}

// NewThrottler creates a new throttler
func NewThrottler(db *storage.DB, dedupWindowSec, maxAlertsPerMinute int) *Throttler {
	return &Throttler{
		storage:     db,
		dedupWindow: time.Duration(dedupWindowSec) * time.Second,
		maxRate:     maxAlertsPerMinute,
		userRates:   make(map[int64]*userRateLimit),
	}
}

// ShouldSendAlert checks if an alert should be sent
func (t *Throttler) ShouldSendAlert(alert *models.Alert) bool {
	// Check deduplication
	if t.isDuplicate(alert) {
		return false
	}

	// Check rate limit
	if t.isRateLimited(alert.UserID) {
		return false
	}

	return true
}

// isDuplicate checks if the alert is a duplicate
func (t *Throttler) isDuplicate(alert *models.Alert) bool {
	dedupKey := alert.GenerateDedupKey()
	if dedupKey == "" {
		return false
	}

	return t.storage.IsDuplicate(
		alert.MonitorConfigID,
		dedupKey,
		int(t.dedupWindow.Seconds()),
	)
}

// isRateLimited checks if the user has exceeded the rate limit
func (t *Throttler) isRateLimited(userID int64) bool {
	t.mu.Lock()
	rateLimit, exists := t.userRates[userID]
	if !exists {
		rateLimit = &userRateLimit{
			count:      0,
			windowStart: time.Now(),
		}
		t.userRates[userID] = rateLimit
	}
	t.mu.Unlock()

	rateLimit.mu.Lock()
	defer rateLimit.mu.Unlock()

	now := time.Now()

	// Reset window if expired
	if now.Sub(rateLimit.windowStart) >= time.Minute {
		rateLimit.count = 0
		rateLimit.windowStart = now
	}

	// Check limit
	if rateLimit.count >= t.maxRate {
		return true
	}

	rateLimit.count++
	return false
}

// RecordAlert records the alert for deduplication
func (t *Throttler) RecordAlert(alert *models.Alert) error {
	dedupKey := alert.GenerateDedupKey()
	if dedupKey == "" {
		return nil
	}

	return t.storage.RecordDedupKey(
		alert.MonitorConfigID,
		dedupKey,
		int(t.dedupWindow.Seconds()),
	)
}

// CleanupExpired removes expired deduplication keys
func (t *Throttler) CleanupExpired() error {
	return t.storage.CleanupExpiredDedupKeys()
}

// ResetUserRate resets the rate limit for a user (for testing)
func (t *Throttler) ResetUserRate(userID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.userRates, userID)
}
