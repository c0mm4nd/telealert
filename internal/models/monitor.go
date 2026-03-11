package models

import (
	"encoding/json"
	"strings"
	"time"
)

// MonitorType represents the type of monitoring
type MonitorType string

const (
	MonitorTypeEvent       MonitorType = "event"
	MonitorTypeBalance     MonitorType = "balance" // Legacy: use MonitorTypeState instead
	MonitorTypeState       MonitorType = "state"   // Generic contract state monitoring
	MonitorTypeTransaction MonitorType = "transaction"
)

// ThresholdCondition for balance monitoring
type ThresholdCondition string

const (
	ThresholdAbove     ThresholdCondition = "above"
	ThresholdBelow     ThresholdCondition = "below"
	ThresholdChange    ThresholdCondition = "change"
	ThresholdEquals    ThresholdCondition = "equals"     // For exact value matching
	ThresholdNotEquals ThresholdCondition = "not_equals" // For value change detection
	ThresholdContains  ThresholdCondition = "contains"   // For string matching
)

// TxDirection for transaction monitoring
type TxDirection string

const (
	TxDirectionIn   TxDirection = "in"
	TxDirectionOut  TxDirection = "out"
	TxDirectionBoth TxDirection = "both"
)

// MonitorConfig represents a monitoring configuration
type MonitorConfig struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"user_id"`
	ChainID       int64  `json:"chain_id"`
	MonitorType   string `json:"monitor_type"`
	Name          string `json:"name"`
	TargetAddress string `json:"target_address"`

	// Event monitoring fields
	EventSignature string   `json:"event_signature,omitempty"`
	EventTopics    []string `json:"event_topics,omitempty"`

	// Balance monitoring fields (legacy - use state monitoring instead)
	TokenAddress       string `json:"token_address,omitempty"`
	BalanceThreshold   string `json:"balance_threshold,omitempty"`
	ThresholdCondition string `json:"threshold_condition,omitempty"`
	LastBalance        string `json:"last_balance,omitempty"`

	// State monitoring fields (generic contract method call monitoring)
	MethodSignature string        `json:"method_signature,omitempty"` // e.g., "totalSupply()", "balanceOf(address)"
	MethodABI       string        `json:"method_abi,omitempty"`       // JSON ABI for the method
	MethodParams    []interface{} `json:"method_params,omitempty"`    // Parameters for the method call
	MethodFrom      string        `json:"method_from,omitempty"`      // Optional msg.sender used for eth_call simulation
	MethodValue     string        `json:"method_value,omitempty"`     // Optional msg.value in wei used for eth_call simulation
	QueryPlan       string        `json:"query_plan,omitempty"`       // JSON-encoded multi-step query plan
	ReturnType      string        `json:"return_type,omitempty"`      // Return type: uint256, string, bool, address, etc.
	LastValue       string        `json:"last_value,omitempty"`       // Last queried return value
	ExpectedValue   string        `json:"expected_value,omitempty"`   // For equals/not_equals conditions

	// Transaction monitoring fields
	TxDirection TxDirection `json:"tx_direction,omitempty"`
	MinValue    string      `json:"min_value,omitempty"`

	// Common fields
	CheckInterval    int        `json:"check_interval"`
	LastCheckedBlock int64      `json:"last_checked_block"`
	QueryCount       int64      `json:"query_count"`
	LastQueryAt      *time.Time `json:"last_query_at,omitempty"`
	LastError        string     `json:"last_error,omitempty"`
	IsActive         bool       `json:"is_active"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// EventTopicsJSON returns EventTopics as JSON string
func (m *MonitorConfig) EventTopicsJSON() (string, error) {
	if len(m.EventTopics) == 0 {
		return "", nil
	}
	data, err := json.Marshal(m.EventTopics)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// LoadEventTopicsFromJSON loads EventTopics from JSON string
func (m *MonitorConfig) LoadEventTopicsFromJSON(jsonStr string) error {
	if jsonStr == "" {
		return nil
	}
	return json.Unmarshal([]byte(jsonStr), &m.EventTopics)
}

// MethodParamsJSON returns MethodParams as JSON string
func (m *MonitorConfig) MethodParamsJSON() (string, error) {
	if len(m.MethodParams) == 0 {
		return "", nil
	}
	data, err := json.Marshal(m.MethodParams)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// LoadMethodParamsFromJSON loads MethodParams from JSON string
func (m *MonitorConfig) LoadMethodParamsFromJSON(jsonStr string) error {
	if jsonStr == "" {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(jsonStr))
	decoder.UseNumber()
	return decoder.Decode(&m.MethodParams)
}

// IsStateMonitor checks if this is a state monitoring configuration
func (m *MonitorConfig) IsStateMonitor() bool {
	return m.MonitorType == string(MonitorTypeState) ||
		(m.MonitorType == string(MonitorTypeBalance) && m.MethodSignature != "")
}

// IsLegacyBalanceMonitor checks if this is a legacy balance monitor (without method signature)
func (m *MonitorConfig) IsLegacyBalanceMonitor() bool {
	return m.MonitorType == string(MonitorTypeBalance) && m.MethodSignature == ""
}

func (m *MonitorConfig) QueryPlanSummaryLabel() string {
	switch strings.TrimSpace(m.MethodSignature) {
	case "Morpho borrowRateView", "Morpho borrow APY":
		return "Morpho 借款利率预设"
	case "Morpho supply APY":
		return "Morpho 存款 / Earn 利率预设"
	case "AAVE deposit APR":
		return "AAVE 存款利率预设"
	case "AAVE borrow APR":
		return "AAVE 借款利率预设"
	case "Euler deposit APY":
		return "Euler 存款利率预设"
	case "Euler borrow APY":
		return "Euler 借款利率预设"
	case "Silo deposit APR":
		return "Silo 存款利率预设"
	case "Silo borrow APR":
		return "Silo 借款利率预设"
	case "Uniswap pool price":
		return "Uniswap Pool 价格预设"
	case "Uniswap V4 pool price":
		return "Uniswap V4 Pool 价格预设"
	case "Uniswap V2 pair price":
		return "Uniswap V2 Pair 价格预设"
	case "Pancake pool price":
		return "Pancake Pool 价格预设"
	case "BaseSwap pool price":
		return "BaseSwap Pool 价格预设"
	case "Alien Base pool price":
		return "Alien Base Pool 价格预设"
	case "Aerodrome pool price":
		return "Aerodrome Pool 价格预设"
	case "Velodrome pool price":
		return "Velodrome Pool 价格预设"
	case "Curve pool price":
		return "Curve Pool 价格预设"
	case "Fluid pool price":
		return "Fluid Pool 价格预设"
	case "Balancer pool price":
		return "Balancer Pool 价格预设"
	default:
		return "advanced multi-call"
	}
}
