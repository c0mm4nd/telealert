package contract

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBuildReadOnlyMethodABIWithAutoComplete_UsesVerifiedABI(t *testing.T) {
	t.Setenv(etherscanAPIKeyEnv, "test-key")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("action"); got != "getsourcecode" {
			t.Fatalf("expected getsourcecode action, got %s", got)
		}
		fmt.Fprint(w, `{
			"status": "1",
			"message": "OK",
			"result": [{
				"ABI": "[{\"type\":\"event\",\"name\":\"Transfer\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"indexed\":true}]},{\"type\":\"function\",\"name\":\"balanceOf\",\"stateMutability\":\"view\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\"}]}]",
				"Proxy": "0",
				"Implementation": ""
			}]
		}`)
	}))
	defer server.Close()
	t.Setenv(etherscanAPIURLEnv, server.URL)

	methodABI, returnType, autoCompleted, err := BuildReadOnlyMethodABIWithAutoComplete(
		context.Background(),
		1,
		"0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		"balanceOf(address)",
		"string",
	)
	if err != nil {
		t.Fatalf("auto-complete method abi: %v", err)
	}
	if !autoCompleted {
		t.Fatal("expected Etherscan ABI auto-completion to be used")
	}
	if returnType != "uint256" {
		t.Fatalf("expected inferred uint256 return type, got %s", returnType)
	}
	if !strings.Contains(methodABI, `"name":"balanceOf"`) {
		t.Fatalf("expected ABI to contain balanceOf, got %s", methodABI)
	}
	if strings.Contains(methodABI, `"name":"Transfer"`) {
		t.Fatalf("expected ABI to be narrowed to a single method, got %s", methodABI)
	}
}

func TestBuildReadOnlyMethodABIWithAutoComplete_UsesImplementationForProxy(t *testing.T) {
	t.Setenv(etherscanAPIKeyEnv, "test-key")

	const (
		proxyAddress = "0x1111111111111111111111111111111111111111"
		implAddress  = "0x2222222222222222222222222222222222222222"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.ToLower(r.URL.Query().Get("address")) {
		case strings.ToLower(proxyAddress):
			fmt.Fprintf(w, `{
				"status": "1",
				"message": "OK",
				"result": [{
					"ABI": "[{\"type\":\"function\",\"name\":\"admin\",\"stateMutability\":\"view\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\"}]}]",
					"Proxy": "1",
					"Implementation": "%s"
				}]
			}`, implAddress)
		case strings.ToLower(implAddress):
			fmt.Fprint(w, `{
				"status": "1",
				"message": "OK",
				"result": [{
					"ABI": "[{\"type\":\"function\",\"name\":\"slot0\",\"stateMutability\":\"view\",\"inputs\":[],\"outputs\":[{\"name\":\"sqrtPriceX96\",\"type\":\"uint160\"},{\"name\":\"tick\",\"type\":\"int24\"}]}]",
					"Proxy": "0",
					"Implementation": ""
				}]
			}`)
		default:
			t.Fatalf("unexpected address lookup: %s", r.URL.Query().Get("address"))
		}
	}))
	defer server.Close()
	t.Setenv(etherscanAPIURLEnv, server.URL)

	methodABI, returnType, autoCompleted, err := BuildReadOnlyMethodABIWithAutoComplete(
		context.Background(),
		1,
		proxyAddress,
		"slot0()",
		"string",
	)
	if err != nil {
		t.Fatalf("auto-complete proxy method abi: %v", err)
	}
	if !autoCompleted {
		t.Fatal("expected proxy implementation ABI auto-completion to be used")
	}
	if returnType != "(uint160,int24)" {
		t.Fatalf("expected tuple return type, got %s", returnType)
	}
	if !strings.Contains(methodABI, `"name":"slot0"`) {
		t.Fatalf("expected ABI to contain slot0, got %s", methodABI)
	}
}

func TestBuildReadOnlyMethodABIWithAutoComplete_FallsBackWithoutAPIKey(t *testing.T) {
	t.Setenv(etherscanAPIKeyEnv, "")
	t.Setenv(etherscanAPIURLEnv, "")

	methodABI, returnType, autoCompleted, err := BuildReadOnlyMethodABIWithAutoComplete(
		context.Background(),
		1,
		"0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		"totalSupply()",
		"uint256",
	)
	if err != nil {
		t.Fatalf("fallback method abi: %v", err)
	}
	if autoCompleted {
		t.Fatal("expected fallback ABI when Etherscan API key is missing")
	}
	if returnType != "uint256" {
		t.Fatalf("expected fallback return type, got %s", returnType)
	}
	if !strings.Contains(methodABI, `"name":"totalSupply"`) {
		t.Fatalf("expected generated fallback ABI, got %s", methodABI)
	}
}

func TestBuildMethodABIWithAutoComplete_UsesVerifiedWriteABI(t *testing.T) {
	t.Setenv(etherscanAPIKeyEnv, "test-key")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"status": "1",
			"message": "OK",
			"result": [{
				"ABI": "[{\"type\":\"function\",\"name\":\"approve\",\"stateMutability\":\"nonpayable\",\"inputs\":[{\"name\":\"spender\",\"type\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\"}]}]",
				"Proxy": "0",
				"Implementation": ""
			}]
		}`)
	}))
	defer server.Close()
	t.Setenv(etherscanAPIURLEnv, server.URL)

	methodABI, returnType, autoCompleted, err := BuildMethodABIWithAutoComplete(
		context.Background(),
		1,
		"0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		"approve(address,uint256)",
		"string",
	)
	if err != nil {
		t.Fatalf("auto-complete write method abi: %v", err)
	}
	if !autoCompleted {
		t.Fatal("expected Etherscan ABI auto-completion to be used")
	}
	if returnType != "bool" {
		t.Fatalf("expected inferred bool return type, got %s", returnType)
	}
	if !strings.Contains(methodABI, `"name":"approve"`) {
		t.Fatalf("expected ABI to contain approve, got %s", methodABI)
	}
}

func TestBuildReadOnlyMethodABIWithAutoComplete_RealEtherscan(t *testing.T) {
	if strings.TrimSpace(os.Getenv(etherscanAPIKeyEnv)) == "" {
		t.Skip("ETHERSCAN_API_KEY is not set")
	}

	methodABI, returnType, autoCompleted, err := BuildReadOnlyMethodABIWithAutoComplete(
		context.Background(),
		1,
		"0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		"totalSupply()",
		"string",
	)
	if err != nil {
		t.Fatalf("real Etherscan auto-complete method abi: %v", err)
	}
	if !autoCompleted {
		t.Fatal("expected Etherscan ABI auto-completion to be used")
	}
	if returnType != "uint256" {
		t.Fatalf("expected inferred uint256 return type, got %s", returnType)
	}
	if !strings.Contains(methodABI, `"name":"totalSupply"`) {
		t.Fatalf("expected ABI to contain totalSupply, got %s", methodABI)
	}
}
