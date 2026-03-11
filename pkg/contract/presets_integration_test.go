package contract

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/testutil"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	mainnetUSDCAsset       = "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	eulerPrimeWETHVault    = "0xD8b27CF359b7D15710a5BE299AF6e7Bf904984C2"
	siloHgEthWethConfig    = "0xaE01a8BdA7799A7aE4D56CC255db56a7e7FaF7F8"
	morphoExampleMarketID  = "0xb323495f7e4148be5643a4ea4a8221eef163e4bccfdedc2a6f4696baacbc86cc"
	uniswapV3USDCWETHPool  = "0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640"
	uniswapV4USDCWETHPool  = "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48,0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2,500,10"
	uniswapV2USDCWETHPair  = "0xB4e16d0168e52d35CaCD2c6185b44281Ec28C9Dc"
	pancakeV3ListaUSDTPool = "0x976241c208CC07505a620d768ee7251d47AcB2a0"
	baseSwapWETHUSDCPool   = "0x9831e0fc5da8fB5147fB5a52CDC3fD3fdBE517Ff"
	alienBaseWETHCbBTCPool = "0x1D6CfEe6eeC4688DAD33E6FBB2304a9eFe8BE3C8"
	aerodromeWETHUSDCPool  = "0xc758d81B9b81A6FCDAd075bD471874A2c46B54e0"
	velodromeUSDCWETHPool  = "0x478946BcD4a5a22b316470F5486fAfb928C0bA25"
	curve3Pool             = "0xbEbc44782C7dB0a1A60Cb6Fe97d0b483032FF1C7"
	balancerRatePool       = "0xa13A9247ea42D743238089903570127DdA72fE44"
	fluidBaseFLUIDETHPool  = "0xdE632C3a214D5f14C1d8ddF0b92F8BCd188fee45"
	siloConfigGetSilosABI  = `[{"name":"getSilos","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"silo0","type":"address"},{"name":"silo1","type":"address"}]}]`
)

func TestPresetQueries_RealRPC(t *testing.T) {
	ctx := context.Background()
	mainnetClient := dialRealChainClient(t, 1)
	bscClient := dialRealChainClient(t, 56)
	optimismClient := dialRealChainClient(t, 10)
	baseClient := dialRealChainClientWithURLs(t, 8453, []string{
		"https://base.publicnode.com",
		"https://mainnet.base.org",
	})

	t.Run("AAVE Deposit APR", func(t *testing.T) {
		plan, err := BuildAaveDepositRateQueryPlan(1, mainnetUSDCAsset)
		if err != nil {
			t.Fatalf("build aave deposit plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, "", plan)
		if err != nil {
			t.Fatalf("execute aave deposit plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive AAVE deposit APR, got %s", result.StringValue)
		}
	})

	t.Run("AAVE Borrow APR", func(t *testing.T) {
		plan, err := BuildAaveBorrowRateQueryPlan(1, mainnetUSDCAsset)
		if err != nil {
			t.Fatalf("build aave borrow plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, "", plan)
		if err != nil {
			t.Fatalf("execute aave borrow plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive AAVE borrow APR, got %s", result.StringValue)
		}
	})

	t.Run("Euler Borrow APY", func(t *testing.T) {
		plan, err := BuildEulerBorrowRateQueryPlan(eulerPrimeWETHVault)
		if err != nil {
			t.Fatalf("build euler borrow plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, eulerPrimeWETHVault, plan)
		if err != nil {
			t.Fatalf("execute euler borrow plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Euler borrow APY, got %s", result.StringValue)
		}
	})

	t.Run("Euler Deposit APY", func(t *testing.T) {
		plan, err := BuildEulerDepositRateQueryPlan(eulerPrimeWETHVault)
		if err != nil {
			t.Fatalf("build euler deposit plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, eulerPrimeWETHVault, plan)
		if err != nil {
			t.Fatalf("execute euler deposit plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Euler deposit APY, got %s", result.StringValue)
		}
	})

	t.Run("Silo Borrow APR", func(t *testing.T) {
		siloAddress := discoverSiloAddress(t, mainnetClient, siloHgEthWethConfig, "silo1")
		plan, err := BuildSiloBorrowRateQueryPlan(1, siloAddress)
		if err != nil {
			t.Fatalf("build silo borrow plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, "", plan)
		if err != nil {
			t.Fatalf("execute silo borrow plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Silo borrow APR, got %s", result.StringValue)
		}
	})

	t.Run("Silo Deposit APR", func(t *testing.T) {
		siloAddress := discoverSiloAddress(t, mainnetClient, siloHgEthWethConfig, "silo1")
		plan, err := BuildSiloDepositRateQueryPlan(1, siloAddress)
		if err != nil {
			t.Fatalf("build silo deposit plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, "", plan)
		if err != nil {
			t.Fatalf("execute silo deposit plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Silo deposit APR, got %s", result.StringValue)
		}
	})

	t.Run("Morpho Borrow APY", func(t *testing.T) {
		morphoAddress, ok := MorphoCoreAddress(1)
		if !ok {
			t.Fatal("expected Morpho core address for mainnet")
		}
		plan, err := BuildMorphoBorrowAPYQueryPlan(morphoExampleMarketID)
		if err != nil {
			t.Fatalf("build morpho borrow plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, morphoAddress, plan)
		if err != nil {
			t.Fatalf("execute morpho borrow plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Morpho borrow APY, got %s", result.StringValue)
		}
	})

	t.Run("Morpho Supply APY", func(t *testing.T) {
		morphoAddress, ok := MorphoCoreAddress(1)
		if !ok {
			t.Fatal("expected Morpho core address for mainnet")
		}
		plan, err := BuildMorphoSupplyAPYQueryPlan(morphoExampleMarketID)
		if err != nil {
			t.Fatalf("build morpho supply plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, morphoAddress, plan)
		if err != nil {
			t.Fatalf("execute morpho supply plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Morpho supply APY, got %s", result.StringValue)
		}
	})

	t.Run("Uniswap Pool Price", func(t *testing.T) {
		plan, err := BuildUniswapPoolPriceQueryPlan(uniswapV3USDCWETHPool)
		if err != nil {
			t.Fatalf("build uniswap pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, uniswapV3USDCWETHPool, plan)
		if err != nil {
			t.Fatalf("execute uniswap pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Uniswap pool price, got %s", result.StringValue)
		}
	})

	t.Run("Uniswap V4 Pool Price", func(t *testing.T) {
		poolManager, plan, canonicalInput, poolID, err := BuildUniswapV4PoolPriceQueryPlanForChain(1, uniswapV4USDCWETHPool)
		if err != nil {
			t.Fatalf("build uniswap v4 pool price plan: %v", err)
		}
		if canonicalInput == "" || poolID == "" {
			t.Fatalf("expected canonical input and pool id, got input=%q poolID=%q", canonicalInput, poolID)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, poolManager, plan)
		if err != nil {
			t.Fatalf("execute uniswap v4 pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Uniswap V4 pool price, got %s", result.StringValue)
		}
	})

	t.Run("Uniswap V2 Pair Price", func(t *testing.T) {
		plan, err := BuildUniswapV2PairPriceQueryPlan(uniswapV2USDCWETHPair)
		if err != nil {
			t.Fatalf("build uniswap v2 pair price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, uniswapV2USDCWETHPair, plan)
		if err != nil {
			t.Fatalf("execute uniswap v2 pair price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Uniswap V2 pair price, got %s", result.StringValue)
		}
	})

	t.Run("Pancake Pool Price", func(t *testing.T) {
		plan, err := BuildPancakePoolPriceQueryPlan(pancakeV3ListaUSDTPool)
		if err != nil {
			t.Fatalf("build pancake pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, bscClient, pancakeV3ListaUSDTPool, plan)
		if err != nil {
			t.Fatalf("execute pancake pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Pancake pool price, got %s", result.StringValue)
		}
	})

	t.Run("BaseSwap Pool Price", func(t *testing.T) {
		plan, err := BuildBaseSwapPoolPriceQueryPlan(baseSwapWETHUSDCPool)
		if err != nil {
			t.Fatalf("build baseswap pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, baseClient, baseSwapWETHUSDCPool, plan)
		if err != nil {
			t.Fatalf("execute baseswap pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive BaseSwap pool price, got %s", result.StringValue)
		}
	})

	t.Run("AlienBase Pool Price", func(t *testing.T) {
		plan, err := BuildAlienBasePoolPriceQueryPlan(alienBaseWETHCbBTCPool)
		if err != nil {
			t.Fatalf("build alienbase pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, baseClient, alienBaseWETHCbBTCPool, plan)
		if err != nil {
			t.Fatalf("execute alienbase pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive AlienBase pool price, got %s", result.StringValue)
		}
	})

	t.Run("Aerodrome Pool Price", func(t *testing.T) {
		plan, err := BuildAerodromePoolPriceQueryPlan(aerodromeWETHUSDCPool)
		if err != nil {
			t.Fatalf("build aerodrome pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, baseClient, aerodromeWETHUSDCPool, plan)
		if err != nil {
			t.Fatalf("execute aerodrome pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Aerodrome pool price, got %s", result.StringValue)
		}
	})

	t.Run("Velodrome Pool Price", func(t *testing.T) {
		plan, err := BuildVelodromePoolPriceQueryPlan(velodromeUSDCWETHPool)
		if err != nil {
			t.Fatalf("build velodrome pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, optimismClient, velodromeUSDCWETHPool, plan)
		if err != nil {
			t.Fatalf("execute velodrome pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Velodrome pool price, got %s", result.StringValue)
		}
	})

	t.Run("Curve Pool Price", func(t *testing.T) {
		plan, err := BuildCurvePoolPriceQueryPlan(curve3Pool)
		if err != nil {
			t.Fatalf("build curve pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, curve3Pool, plan)
		if err != nil {
			t.Fatalf("execute curve pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Curve pool price, got %s", result.StringValue)
		}
	})

	t.Run("Balancer Pool Price", func(t *testing.T) {
		plan, err := BuildBalancerPoolPriceQueryPlan(balancerRatePool)
		if err != nil {
			t.Fatalf("build balancer pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, mainnetClient, balancerRatePool, plan)
		if err != nil {
			t.Fatalf("execute balancer pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Balancer pool price, got %s", result.StringValue)
		}
	})

	t.Run("Fluid Pool Price", func(t *testing.T) {
		plan, err := BuildFluidPoolPriceQueryPlan(fluidBaseFLUIDETHPool)
		if err != nil {
			t.Fatalf("build fluid pool price plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, baseClient, fluidBaseFLUIDETHPool, plan)
		if err != nil {
			t.Fatalf("execute fluid pool price plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Fluid pool price, got %s", result.StringValue)
		}
	})
}

func dialRealChainClient(t *testing.T, chainID int64) *ethclient.Client {
	t.Helper()
	chain := testutil.LoadChain(t, chainID)
	return dialRPCClient(t, chainID, chain.RPCURLs)
}

func dialRealChainClientWithURLs(t *testing.T, chainID int64, preferredRPCURLs []string) *ethclient.Client {
	t.Helper()
	chain := testutil.LoadChain(t, chainID)

	rpcURLs := make([]string, 0, len(preferredRPCURLs)+len(chain.RPCURLs))
	seen := make(map[string]struct{}, len(preferredRPCURLs)+len(chain.RPCURLs))
	for _, url := range preferredRPCURLs {
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}
		if _, ok := seen[url]; ok {
			continue
		}
		seen[url] = struct{}{}
		rpcURLs = append(rpcURLs, url)
	}
	for _, url := range chain.RPCURLs {
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}
		if _, ok := seen[url]; ok {
			continue
		}
		seen[url] = struct{}{}
		rpcURLs = append(rpcURLs, url)
	}

	return dialRPCClient(t, chainID, rpcURLs)
}

func dialRPCClient(t *testing.T, chainID int64, rpcURLs []string) *ethclient.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, url := range rpcURLs {
		client, err := ethclient.Dial(url)
		if err != nil {
			continue
		}
		resolvedChainID, err := client.ChainID(ctx)
		if err == nil && resolvedChainID != nil && resolvedChainID.Int64() == chainID {
			t.Cleanup(client.Close)
			return client
		}
		client.Close()
	}
	t.Fatalf("failed to dial any healthy rpc for chain %d", chainID)
	return nil
}

func discoverSiloAddress(t *testing.T, client *ethclient.Client, configAddress string, field string) string {
	t.Helper()
	result, err := CallReadOnlyMethod(context.Background(), client, &MethodCall{
		ContractAddress: configAddress,
		MethodSignature: "getSilos()",
		MethodABI:       siloConfigGetSilosABI,
	})
	if err != nil {
		t.Fatalf("load silo addresses from %s: %v", configAddress, err)
	}
	values, ok := result.NormalizedValue.(map[string]interface{})
	if !ok {
		t.Fatalf("unexpected silo config result type: %T", result.NormalizedValue)
	}
	address, ok := values[field].(string)
	if !ok || address == "" {
		t.Fatalf("missing %s in silo config result: %#v", field, values)
	}
	return address
}

func mustParseBigInt(t *testing.T, raw string) *big.Int {
	t.Helper()
	value := new(big.Int)
	if _, ok := value.SetString(raw, 10); !ok {
		t.Fatalf("invalid big integer result: %s", raw)
	}
	return value
}
