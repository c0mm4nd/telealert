package config

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadChains_CoversKyberSwapEVMNetworks(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to resolve current file path")
	}

	chains, err := LoadChains(filepath.Join(filepath.Dir(filename), "..", "..", "configs", "chains.yaml"))
	if err != nil {
		t.Fatalf("load chains: %v", err)
	}

	present := make(map[int64]bool, len(chains))
	for _, chain := range chains {
		present[chain.ChainID] = true
	}

	required := map[int64]string{
		1:      "Ethereum",
		10:     "Optimism",
		56:     "BNB Smart Chain",
		130:    "Unichain",
		137:    "Polygon",
		146:    "Sonic",
		250:    "Fantom",
		324:    "zkSync Era",
		999:    "HyperEVM",
		2020:   "Ronin",
		5000:   "Mantle",
		9745:   "Plasma",
		8453:   "Base",
		42793:  "Etherlink",
		43114:  "Avalanche",
		59144:  "Linea",
		80094:  "Berachain",
		81457:  "Blast",
		42161:  "Arbitrum One",
		534352: "Scroll",
	}

	for chainID, name := range required {
		if !present[chainID] {
			t.Fatalf("expected chain %s (%d) to be present in configs/chains.yaml", name, chainID)
		}
	}
}
