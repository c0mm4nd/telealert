package monitor

import (
	"strings"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/pkg/contract"
)

func stateMethodUsesSimulationStatus(config *models.MonitorConfig, info *contract.MethodInfo, returnType string) bool {
	if info == nil {
		return false
	}
	if info.ReadOnly && !stateMethodHasExplicitCallContext(config) {
		return false
	}

	normalized := strings.ToLower(strings.TrimSpace(returnType))
	return info.OutputCount == 0 || normalized == "" || normalized == "bool"
}

func applyStateMethodReturnTypeDefaults(config *models.MonitorConfig, info *contract.MethodInfo, returnType string) string {
	if info != nil && (!info.ReadOnly || stateMethodHasExplicitCallContext(config)) && info.OutputCount == 0 {
		return "bool"
	}
	return strings.TrimSpace(returnType)
}

func stateMethodHasExplicitCallContext(config *models.MonitorConfig) bool {
	if config == nil {
		return false
	}
	return strings.TrimSpace(config.MethodFrom) != "" || strings.TrimSpace(config.MethodValue) != ""
}

func simulatedWriteStatusResult(success bool) *contract.CallResult {
	if success {
		return &contract.CallResult{
			DecodedValue:    true,
			NormalizedValue: true,
			StringValue:     "true",
		}
	}

	return &contract.CallResult{
		DecodedValue:    false,
		NormalizedValue: false,
		StringValue:     "false",
	}
}
