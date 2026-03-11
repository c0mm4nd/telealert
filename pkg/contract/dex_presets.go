package contract

const v3PoolSlot0ABI = `[{"name":"slot0","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"sqrtPriceX96","type":"uint160"},{"name":"tick","type":"int24"},{"name":"observationIndex","type":"uint16"},{"name":"observationCardinality","type":"uint16"},{"name":"observationCardinalityNext","type":"uint16"},{"name":"feeProtocol","type":"uint8"},{"name":"unlocked","type":"bool"}]}]`
const pancakeV3PoolSlot0ABI = `[{"name":"slot0","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"sqrtPriceX96","type":"uint160"},{"name":"tick","type":"int24"},{"name":"observationIndex","type":"uint16"},{"name":"observationCardinality","type":"uint16"},{"name":"observationCardinalityNext","type":"uint16"},{"name":"feeProtocol","type":"uint32"},{"name":"unlocked","type":"bool"}]}]`
const slipstreamPoolSlot0ABI = `[{"name":"slot0","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"sqrtPriceX96","type":"uint160"},{"name":"tick","type":"int24"},{"name":"observationIndex","type":"uint16"},{"name":"observationCardinality","type":"uint16"},{"name":"observationCardinalityNext","type":"uint16"},{"name":"unlocked","type":"bool"}]}]`
const v2PairReservesABI = `[{"name":"getReserves","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"reserve0","type":"uint112"},{"name":"reserve1","type":"uint112"},{"name":"blockTimestampLast","type":"uint32"}]}]`
const v3PoolTokenABI = `[{"name":"token0","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"address"}]},{"name":"token1","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"address"}]}]`
const erc20DecimalsABI = `[{"name":"decimals","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"uint8"}]}]`
const curveGetVirtualPriceABI = `[{"name":"get_virtual_price","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"uint256"}]}]`
const balancerGetRateABI = `[{"name":"getRate","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"uint256"}]}]`
const fluidGetPricesAndExchangePricesABI = `[
  {
    "type": "error",
    "name": "FluidDexPricesAndExchangeRates",
    "inputs": [
      {
        "name": "pex_",
        "type": "tuple",
        "components": [
          {"name": "lastStoredPrice", "type": "uint256"},
          {"name": "centerPrice", "type": "uint256"},
          {"name": "upperRange", "type": "uint256"},
          {"name": "lowerRange", "type": "uint256"},
          {"name": "geometricMean", "type": "uint256"},
          {"name": "supplyToken0ExchangePrice", "type": "uint256"},
          {"name": "borrowToken0ExchangePrice", "type": "uint256"},
          {"name": "supplyToken1ExchangePrice", "type": "uint256"},
          {"name": "borrowToken1ExchangePrice", "type": "uint256"}
        ]
      }
    ]
  },
  {
    "type": "function",
    "name": "getPricesAndExchangePrices",
    "stateMutability": "nonpayable",
    "inputs": [],
    "outputs": []
  }
]`

func BuildUniswapPoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "Uniswap pool", v3PoolSlot0ABI)
}

func BuildUniswapV2PairPriceQueryPlan(pair string) (string, error) {
	return buildV2PairPriceQueryPlan(pair, "Uniswap V2 pair")
}

func BuildPancakePoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "Pancake pool", pancakeV3PoolSlot0ABI)
}

func BuildBaseSwapPoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "BaseSwap pool", v3PoolSlot0ABI)
}

func BuildAlienBasePoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "Alien Base pool", v3PoolSlot0ABI)
}

func BuildAerodromePoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "Aerodrome pool", slipstreamPoolSlot0ABI)
}

func BuildVelodromePoolPriceQueryPlan(pool string) (string, error) {
	return buildV3PoolPriceQueryPlan(pool, "Velodrome pool", slipstreamPoolSlot0ABI)
}

func BuildCurvePoolPriceQueryPlan(pool string) (string, error) {
	if _, err := normalizePresetAddress(pool, "pool"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "virtual_price",
				MethodSignature: "get_virtual_price()",
				MethodABI:       curveGetVirtualPriceABI,
			},
		},
		ResultRef: "virtual_price",
	}

	return marshalQueryPlan(plan, "Curve pool")
}

func BuildBalancerPoolPriceQueryPlan(pool string) (string, error) {
	if _, err := normalizePresetAddress(pool, "pool"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "rate",
				MethodSignature: "getRate()",
				MethodABI:       balancerGetRateABI,
			},
		},
		ResultRef: "rate",
	}

	return marshalQueryPlan(plan, "Balancer pool")
}

func BuildFluidPoolPriceQueryPlan(pool string) (string, error) {
	if _, err := normalizePresetAddress(pool, "pool"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "prices",
				MethodSignature: "getPricesAndExchangePrices()",
				MethodABI:       fluidGetPricesAndExchangePricesABI,
				ExpectRevert:    true,
				ExpectedError:   "FluidDexPricesAndExchangeRates",
			},
		},
		ResultRef: "prices.lastStoredPrice",
	}

	return marshalQueryPlan(plan, "Fluid pool")
}

func buildV3PoolPriceQueryPlan(pool string, label string, slot0ABI string) (string, error) {
	if _, err := normalizePresetAddress(pool, "pool"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "slot0",
				MethodSignature: "slot0()",
				MethodABI:       slot0ABI,
			},
			{
				Name:            "token0",
				MethodSignature: "token0()",
				MethodABI:       v3PoolTokenABI,
			},
			{
				Name:            "token1",
				MethodSignature: "token1()",
				MethodABI:       v3PoolTokenABI,
			},
			{
				Name:            "token0_decimals",
				ContractAddress: map[string]interface{}{"$ref": "token0"},
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Name:            "token1_decimals",
				ContractAddress: map[string]interface{}{"$ref": "token1"},
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Kind: "calc",
				Name: "price",
				Op:   "sqrt_price_x96_to_price",
				Args: []interface{}{
					map[string]interface{}{"$ref": "slot0.sqrtPriceX96"},
					map[string]interface{}{"$ref": "token0_decimals"},
					map[string]interface{}{"$ref": "token1_decimals"},
				},
			},
		},
		ResultRef: "price",
	}

	return marshalQueryPlan(plan, label)
}

func buildV2PairPriceQueryPlan(pair string, label string) (string, error) {
	if _, err := normalizePresetAddress(pair, "pair"); err != nil {
		return "", err
	}

	plan := QueryPlan{
		Steps: []QueryPlanStep{
			{
				Name:            "reserves",
				MethodSignature: "getReserves()",
				MethodABI:       v2PairReservesABI,
			},
			{
				Name:            "token0",
				MethodSignature: "token0()",
				MethodABI:       v3PoolTokenABI,
			},
			{
				Name:            "token1",
				MethodSignature: "token1()",
				MethodABI:       v3PoolTokenABI,
			},
			{
				Name:            "token0_decimals",
				ContractAddress: map[string]interface{}{"$ref": "token0"},
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Name:            "token1_decimals",
				ContractAddress: map[string]interface{}{"$ref": "token1"},
				MethodSignature: "decimals()",
				MethodABI:       erc20DecimalsABI,
			},
			{
				Kind: "calc",
				Name: "price",
				Op:   "reserve_ratio_to_price",
				Args: []interface{}{
					map[string]interface{}{"$ref": "reserves.reserve0"},
					map[string]interface{}{"$ref": "reserves.reserve1"},
					map[string]interface{}{"$ref": "token0_decimals"},
					map[string]interface{}{"$ref": "token1_decimals"},
				},
			},
		},
		ResultRef: "price",
	}

	return marshalQueryPlan(plan, label)
}
