package monitor

import (
	"context"
)

// Monitor defines the interface for all monitor types
type Monitor interface {
	// Start starts the monitoring
	Start(ctx context.Context) error

	// Stop stops the monitoring
	Stop() error

	// Type returns the monitor type
	Type() string

	// IsRunning checks if the monitor is running
	IsRunning() bool
}
