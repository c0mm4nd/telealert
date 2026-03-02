package config

import (
	"fmt"
	"os"

	"github.com/c0mm4nd/telealert/internal/models"
	"gopkg.in/yaml.v3"
)

// ChainsConfig holds chain configurations
type ChainsConfig struct {
	Chains []ChainDefinition `yaml:"chains"`
}

// ChainDefinition defines a blockchain network
type ChainDefinition struct {
	ChainID     int64    `yaml:"chain_id"`
	Name        string   `yaml:"name"`
	Symbol      string   `yaml:"symbol"`
	RPCURLs     []string `yaml:"rpc_urls"`
	WSURLs      []string `yaml:"ws_urls"`
	ExplorerURL string   `yaml:"explorer_url"`
	Decimals    int      `yaml:"decimals"`
	IsActive    bool     `yaml:"is_active"`
}

// LoadChains loads chain configurations from YAML file
func LoadChains(path string) ([]*models.Chain, error) {
	if path == "" {
		path = "./configs/chains.yaml"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read chains config: %w", err)
	}

	var config ChainsConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal chains config: %w", err)
	}

	chains := make([]*models.Chain, 0, len(config.Chains))
	for _, def := range config.Chains {
		// Expand environment variables in RPC URLs
		expandedRPCURLs := make([]string, len(def.RPCURLs))
		for i, url := range def.RPCURLs {
			expandedRPCURLs[i] = os.ExpandEnv(url)
		}

		expandedWSURLs := make([]string, len(def.WSURLs))
		for i, url := range def.WSURLs {
			expandedWSURLs[i] = os.ExpandEnv(url)
		}

		chain := &models.Chain{
			ChainID:     def.ChainID,
			Name:        def.Name,
			Symbol:      def.Symbol,
			RPCURLs:     expandedRPCURLs,
			WSURLs:      expandedWSURLs,
			ExplorerURL: def.ExplorerURL,
			Decimals:    def.Decimals,
			IsActive:    def.IsActive,
		}
		chains = append(chains, chain)
	}

	return chains, nil
}
