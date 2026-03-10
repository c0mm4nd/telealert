package monitor

import (
	"strings"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"go.uber.org/zap"
)

const maxMonitorErrorLength = 240

func persistMonitorCheckState(storage *storage.DB, log *zap.Logger, config *models.MonitorConfig, checkedAt time.Time, checkErr *error, monitorType string) {
	timestamp := checkedAt
	config.LastQueryAt = &timestamp
	if checkErr != nil && *checkErr != nil {
		config.LastError = summarizeMonitorError(*checkErr)
	} else {
		config.LastError = ""
	}

	if err := storage.UpdateMonitorConfig(config); err != nil {
		log.Error("Failed to persist monitor runtime state",
			zap.String("monitor_type", monitorType),
			zap.Int64("config_id", config.ID),
			zap.Error(err),
		)
	}
}

func summarizeMonitorError(err error) string {
	if err == nil {
		return ""
	}

	message := strings.TrimSpace(err.Error())
	if message == "" {
		return "unknown error"
	}

	runes := []rune(message)
	if len(runes) <= maxMonitorErrorLength {
		return message
	}
	return string(runes[:maxMonitorErrorLength]) + "..."
}
