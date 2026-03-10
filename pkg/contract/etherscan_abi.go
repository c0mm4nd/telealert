package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

const (
	etherscanAPIKeyEnv     = "ETHERSCAN_API_KEY"
	etherscanAPIURLEnv     = "ETHERSCAN_API_URL"
	defaultEtherscanAPIURL = "https://api.etherscan.io/v2/api"
)

type etherscanEnvelope struct {
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Result  json.RawMessage `json:"result"`
}

type etherscanSourceCodeResult struct {
	ABI            string `json:"ABI"`
	Proxy          string `json:"Proxy"`
	Implementation string `json:"Implementation"`
}

type verifiedABIArgument struct {
	Type       string                `json:"type"`
	Components []verifiedABIArgument `json:"components,omitempty"`
}

type verifiedABIEntry struct {
	Type            string                `json:"type"`
	Name            string                `json:"name,omitempty"`
	Inputs          []verifiedABIArgument `json:"inputs,omitempty"`
	Outputs         []verifiedABIArgument `json:"outputs,omitempty"`
	StateMutability string                `json:"stateMutability,omitempty"`
	Constant        bool                  `json:"constant,omitempty"`
}

func BuildReadOnlyMethodABIWithAutoComplete(ctx context.Context, chainID int64, contractAddress, methodSignature, fallbackReturnType string) (string, string, bool, error) {
	return BuildMethodABIWithAutoComplete(ctx, chainID, contractAddress, methodSignature, fallbackReturnType)
}

func BuildMethodABIWithAutoComplete(ctx context.Context, chainID int64, contractAddress, methodSignature, fallbackReturnType string) (string, string, bool, error) {
	fallbackABI, err := BuildReadOnlyMethodABI(methodSignature, fallbackReturnType)
	if err != nil {
		return "", "", false, err
	}

	methodABI, returnType, err := lookupVerifiedMethodABI(ctx, chainID, contractAddress, methodSignature)
	if err != nil || strings.TrimSpace(methodABI) == "" {
		return fallbackABI, fallbackReturnType, false, nil
	}
	if strings.TrimSpace(returnType) == "" {
		returnType = fallbackReturnType
	}
	return methodABI, returnType, true, nil
}

func lookupVerifiedReadOnlyMethodABI(ctx context.Context, chainID int64, contractAddress, methodSignature string) (string, string, error) {
	return lookupVerifiedMethodABI(ctx, chainID, contractAddress, methodSignature)
}

func lookupVerifiedMethodABI(ctx context.Context, chainID int64, contractAddress, methodSignature string) (string, string, error) {
	apiKey := strings.TrimSpace(os.Getenv(etherscanAPIKeyEnv))
	if apiKey == "" {
		return "", "", nil
	}
	if !common.IsHexAddress(strings.TrimSpace(contractAddress)) {
		return "", "", fmt.Errorf("invalid contract address")
	}

	sourceCode, err := fetchEtherscanSourceCode(ctx, chainID, contractAddress, apiKey)
	if err != nil || len(sourceCode) == 0 {
		return "", "", err
	}

	methodABI, returnType, ok, err := extractMethodABI(sourceCode[0].ABI, methodSignature)
	if err != nil {
		return "", "", err
	}
	if ok {
		return methodABI, returnType, nil
	}

	implementation := strings.TrimSpace(sourceCode[0].Implementation)
	if strings.EqualFold(strings.TrimSpace(sourceCode[0].Proxy), "1") && common.IsHexAddress(implementation) && !strings.EqualFold(implementation, contractAddress) {
		implSourceCode, err := fetchEtherscanSourceCode(ctx, chainID, implementation, apiKey)
		if err != nil || len(implSourceCode) == 0 {
			return "", "", err
		}
		methodABI, returnType, ok, err = extractMethodABI(implSourceCode[0].ABI, methodSignature)
		if err != nil {
			return "", "", err
		}
		if ok {
			return methodABI, returnType, nil
		}
	}

	return "", "", nil
}

func fetchEtherscanSourceCode(ctx context.Context, chainID int64, contractAddress, apiKey string) ([]etherscanSourceCodeResult, error) {
	baseURL := strings.TrimSpace(os.Getenv(etherscanAPIURLEnv))
	if baseURL == "" {
		baseURL = defaultEtherscanAPIURL
	}

	reqURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}

	query := reqURL.Query()
	query.Set("chainid", strconv.FormatInt(chainID, 10))
	query.Set("module", "contract")
	query.Set("action", "getsourcecode")
	query.Set("address", common.HexToAddress(contractAddress).Hex())
	query.Set("apikey", apiKey)
	reqURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("etherscan returned status %d", resp.StatusCode)
	}

	var envelope etherscanEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if strings.TrimSpace(envelope.Status) != "1" {
		return nil, nil
	}

	var result []etherscanSourceCodeResult
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func extractReadOnlyMethodABI(rawABI string, methodSignature string) (string, string, bool, error) {
	return extractMethodABI(rawABI, methodSignature)
}

func extractMethodABI(rawABI string, methodSignature string) (string, string, bool, error) {
	targetSignature, err := canonicalMethodSignature(methodSignature)
	if err != nil {
		return "", "", false, err
	}

	var entries []verifiedABIEntry
	if err := json.Unmarshal([]byte(rawABI), &entries); err != nil {
		return "", "", false, nil
	}

	for _, entry := range entries {
		if entry.Type != "function" {
			continue
		}
		if canonicalABIEntrySignature(entry) != targetSignature {
			continue
		}

		data, err := json.Marshal([]verifiedABIEntry{entry})
		if err != nil {
			return "", "", false, err
		}
		return string(data), inferABIEntryReturnType(entry), true, nil
	}

	return "", "", false, nil
}

func canonicalMethodSignature(signature string) (string, error) {
	name, inputTypes, err := parseFunctionSignature(signature)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(inputTypes, ",")), nil
}

func canonicalABIEntrySignature(entry verifiedABIEntry) string {
	types := make([]string, 0, len(entry.Inputs))
	for _, input := range entry.Inputs {
		types = append(types, canonicalABIArgumentType(input))
	}
	return fmt.Sprintf("%s(%s)", entry.Name, strings.Join(types, ","))
}

func canonicalABIArgumentType(argument verifiedABIArgument) string {
	if !strings.HasPrefix(argument.Type, "tuple") {
		return argument.Type
	}
	suffix := strings.TrimPrefix(argument.Type, "tuple")
	components := make([]string, 0, len(argument.Components))
	for _, component := range argument.Components {
		components = append(components, canonicalABIArgumentType(component))
	}
	return fmt.Sprintf("(%s)%s", strings.Join(components, ","), suffix)
}

func inferABIEntryReturnType(entry verifiedABIEntry) string {
	switch len(entry.Outputs) {
	case 0:
		return ""
	case 1:
		return canonicalABIArgumentType(entry.Outputs[0])
	default:
		types := make([]string, 0, len(entry.Outputs))
		for _, output := range entry.Outputs {
			types = append(types, canonicalABIArgumentType(output))
		}
		return fmt.Sprintf("(%s)", strings.Join(types, ","))
	}
}

func isReadOnlyABIEntry(entry verifiedABIEntry) bool {
	switch strings.ToLower(strings.TrimSpace(entry.StateMutability)) {
	case "view", "pure":
		return true
	default:
		return entry.Constant
	}
}
