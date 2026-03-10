package contract

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/testutil"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	mainnetUSDCAsset      = "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	eulerPrimeWETHVault   = "0xD8b27CF359b7D15710a5BE299AF6e7Bf904984C2"
	siloHgEthWethConfig   = "0xaE01a8BdA7799A7aE4D56CC255db56a7e7FaF7F8"
	morphoExampleMarketID = "0xb323495f7e4148be5643a4ea4a8221eef163e4bccfdedc2a6f4696baacbc86cc"
	siloConfigGetSilosABI = `[{"name":"getSilos","type":"function","stateMutability":"view","inputs":[],"outputs":[{"name":"silo0","type":"address"},{"name":"silo1","type":"address"}]}]`
)

func TestPresetQueries_RealRPC(t *testing.T) {
	client := dialRealChainClient(t, 1)
	ctx := context.Background()

	t.Run("AAVE Deposit APR", func(t *testing.T) {
		plan, err := BuildAaveDepositRateQueryPlan(1, mainnetUSDCAsset)
		if err != nil {
			t.Fatalf("build aave deposit plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, client, "", plan)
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
		result, err := ExecuteQueryPlan(ctx, client, "", plan)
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
		result, err := ExecuteQueryPlan(ctx, client, eulerPrimeWETHVault, plan)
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
		result, err := ExecuteQueryPlan(ctx, client, eulerPrimeWETHVault, plan)
		if err != nil {
			t.Fatalf("execute euler deposit plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Euler deposit APY, got %s", result.StringValue)
		}
	})

	t.Run("Silo Borrow APR", func(t *testing.T) {
		siloAddress := discoverSiloAddress(t, client, siloHgEthWethConfig, "silo1")
		plan, err := BuildSiloBorrowRateQueryPlan(1, siloAddress)
		if err != nil {
			t.Fatalf("build silo borrow plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, client, "", plan)
		if err != nil {
			t.Fatalf("execute silo borrow plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Silo borrow APR, got %s", result.StringValue)
		}
	})

	t.Run("Silo Deposit APR", func(t *testing.T) {
		siloAddress := discoverSiloAddress(t, client, siloHgEthWethConfig, "silo1")
		plan, err := BuildSiloDepositRateQueryPlan(1, siloAddress)
		if err != nil {
			t.Fatalf("build silo deposit plan: %v", err)
		}
		result, err := ExecuteQueryPlan(ctx, client, "", plan)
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
		result, err := ExecuteQueryPlan(ctx, client, morphoAddress, plan)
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
		result, err := ExecuteQueryPlan(ctx, client, morphoAddress, plan)
		if err != nil {
			t.Fatalf("execute morpho supply plan: %v", err)
		}
		if value := mustParseBigInt(t, result.StringValue); value.Sign() <= 0 {
			t.Fatalf("expected positive Morpho supply APY, got %s", result.StringValue)
		}
	})
}

func dialRealChainClient(t *testing.T, chainID int64) *ethclient.Client {
	t.Helper()
	chain := testutil.LoadChain(t, chainID)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, url := range chain.RPCURLs {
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
