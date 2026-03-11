package contract

import (
	"strings"
	"testing"
)

const testPresetAddress = "0x0000000000000000000000000000000000000001"

func TestAavePresetAddressesCoverNewChains(t *testing.T) {
	tests := map[int64]string{
		146:    "0x5C2e738F6E27bCE0F7558051Bf90605dD6176900",
		324:    "0x2A3948BB219D6B2Fa83D64100006391a96bE6cb7",
		9745:   "0x061D8e131F26512348ee5FA42e2DF1bA9d6505E9",
		59144:  "0x89502c3731F69DDC95B65753708A07F8Cd0373F4",
		534352: "0x69850D0B276776781C063771b161bd8894BCdD04",
	}

	for chainID, want := range tests {
		plan, err := BuildAaveDepositRateQueryPlan(chainID, testPresetAddress)
		if err != nil {
			t.Fatalf("build aave deposit plan for chain %d: %v", chainID, err)
		}
		if !strings.Contains(strings.ToLower(plan), strings.ToLower(want)) {
			t.Fatalf("expected aave provider %s in plan for chain %d, got %s", want, chainID, plan)
		}
	}
}

func TestSiloPresetAddressesCoverNewChains(t *testing.T) {
	tests := map[int64]string{
		10:  "0x315a8319e94eFF8aa5FB11923c32E73Fca00E479",
		146: "0xeA5359C6AbA077Bcd19AB5F7CcB8245AAc45687B",
	}

	for chainID, want := range tests {
		plan, err := BuildSiloDepositRateQueryPlan(chainID, testPresetAddress)
		if err != nil {
			t.Fatalf("build silo deposit plan for chain %d: %v", chainID, err)
		}
		if !strings.Contains(strings.ToLower(plan), strings.ToLower(want)) {
			t.Fatalf("expected silo lens %s in plan for chain %d, got %s", want, chainID, plan)
		}
	}
}

func TestUniswapV4PoolManagersCoverNewChains(t *testing.T) {
	tests := map[int64]string{
		130:   "0x1f98400000000000000000000000000000000004",
		81457: "0x1631559198A9E474033433B2958DAbc135Ab6446",
	}

	input := "0x0000000000000000000000000000000000000001,0x0000000000000000000000000000000000000002,500,10"

	for chainID, want := range tests {
		poolManager, _, _, _, err := BuildUniswapV4PoolPriceQueryPlanForChain(chainID, input)
		if err != nil {
			t.Fatalf("build uniswap v4 plan for chain %d: %v", chainID, err)
		}
		if !strings.EqualFold(poolManager, want) {
			t.Fatalf("expected uniswap v4 pool manager %s for chain %d, got %s", want, chainID, poolManager)
		}
	}
}
