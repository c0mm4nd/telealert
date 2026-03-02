package models

import (
	"encoding/json"
	"time"
)

// Chain represents a blockchain network configuration
type Chain struct {
	ID          int64     `json:"id"`
	ChainID     int64     `json:"chain_id"`
	Name        string    `json:"name"`
	Symbol      string    `json:"symbol"`
	RPCURLs     []string  `json:"rpc_urls"`
	WSURLs      []string  `json:"ws_urls,omitempty"`
	ExplorerURL string    `json:"explorer_url,omitempty"`
	Decimals    int       `json:"decimals"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

// RPCURLsJSON returns RPCURLs as JSON string for database storage
func (c *Chain) RPCURLsJSON() (string, error) {
	data, err := json.Marshal(c.RPCURLs)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// WSURLsJSON returns WSURLs as JSON string for database storage
func (c *Chain) WSURLsJSON() (string, error) {
	if len(c.WSURLs) == 0 {
		return "", nil
	}
	data, err := json.Marshal(c.WSURLs)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// LoadRPCURLsFromJSON loads RPCURLs from JSON string
func (c *Chain) LoadRPCURLsFromJSON(jsonStr string) error {
	if jsonStr == "" {
		return nil
	}
	return json.Unmarshal([]byte(jsonStr), &c.RPCURLs)
}

// LoadWSURLsFromJSON loads WSURLs from JSON string
func (c *Chain) LoadWSURLsFromJSON(jsonStr string) error {
	if jsonStr == "" {
		return nil
	}
	return json.Unmarshal([]byte(jsonStr), &c.WSURLs)
}
