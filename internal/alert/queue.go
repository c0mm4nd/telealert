package alert

import (
	"context"
	"sync"

	"github.com/c0mm4nd/telealert/internal/models"
)

// Queue represents an alert queue
type Queue struct {
	alerts chan *models.Alert
	mu     sync.RWMutex
	closed bool
}

// NewQueue creates a new alert queue
func NewQueue(size int) *Queue {
	return &Queue{
		alerts: make(chan *models.Alert, size),
	}
}

// Push adds an alert to the queue (non-blocking)
func (q *Queue) Push(alert *models.Alert) bool {
	q.mu.RLock()
	defer q.mu.RUnlock()

	if q.closed {
		return false
	}

	select {
	case q.alerts <- alert:
		return true
	default:
		// Queue is full
		return false
	}
}

// Pop removes and returns an alert from the queue (blocking)
func (q *Queue) Pop(ctx context.Context) (*models.Alert, bool) {
	select {
	case <-ctx.Done():
		return nil, false
	case alert, ok := <-q.alerts:
		return alert, ok
	}
}

// Close closes the queue
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.closed {
		q.closed = true
		close(q.alerts)
	}
}

// Len returns the current queue length
func (q *Queue) Len() int {
	return len(q.alerts)
}

// Cap returns the queue capacity
func (q *Queue) Cap() int {
	return cap(q.alerts)
}
