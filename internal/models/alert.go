package models

import (
	"fmt"
	"time"
)

// Alert represents an alert to be sent
type Alert struct {
	ID              int64      `json:"id"`
	MonitorConfigID int64      `json:"monitor_config_id"`
	UserID          int64      `json:"user_id"` // Cached for quick access
	AlertType       string     `json:"alert_type"`
	Title           string     `json:"title"`
	Message         string     `json:"message"`
	BlockNumber     int64      `json:"block_number,omitempty"`
	TransactionHash string     `json:"transaction_hash,omitempty"`
	EventData       string     `json:"event_data,omitempty"` // JSON formatted
	SentAt          *time.Time `json:"sent_at,omitempty"`
	IsSent          bool       `json:"is_sent"`
	RetryCount      int        `json:"retry_count"`
	CreatedAt       time.Time  `json:"created_at"`
}

// GenerateDedupKey generates a unique key for deduplication
func (a *Alert) GenerateDedupKey() string {
	// For transaction-based alerts, use tx hash
	if a.TransactionHash != "" {
		return a.TransactionHash
	}
	// For block-based alerts without tx, use block number + alert type
	if a.BlockNumber > 0 {
		return fmt.Sprintf("%d_%s", a.BlockNumber, a.AlertType)
	}
	return fmt.Sprintf("%d_%s_%s", a.MonitorConfigID, a.AlertType, a.Message)
}
