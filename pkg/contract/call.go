package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/pkg/errors"
)

// MethodCall represents a contract method call configuration
type MethodCall struct {
	ContractAddress string        // Contract address
	MethodSignature string        // e.g., "balanceOf(address)", "totalSupply()"
	MethodABI       string        // JSON ABI for the method
	Params          []interface{} // Parameters for the call
}

// CallResult represents the result of a contract method call
type CallResult struct {
	RawValue    []byte        // Raw bytes returned
	DecodedValue interface{}   // Decoded value
	StringValue string        // String representation
}

// CallReadOnlyMethod calls a read-only contract method and returns the result
func CallReadOnlyMethod(ctx context.Context, client *ethclient.Client, call *MethodCall) (*CallResult, error) {
	// Parse contract address
	contractAddr := common.HexToAddress(call.ContractAddress)

	// Parse ABI
	contractABI, err := abi.JSON(strings.NewReader(call.MethodABI))
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse ABI")
	}

	// Extract method name from signature
	methodName := extractMethodName(call.MethodSignature)

	// Pack method call data
	callData, err := contractABI.Pack(methodName, call.Params...)
	if err != nil {
		return nil, errors.Wrap(err, "failed to pack method call")
	}

	// Perform call
	msg := ethereum.CallMsg{
		To:   &contractAddr,
		Data: callData,
	}

	result, err := client.CallContract(ctx, msg, nil) // nil = latest block
	if err != nil {
		return nil, errors.Wrap(err, "contract call failed")
	}

	// Unpack result
	method, exists := contractABI.Methods[methodName]
	if !exists {
		return nil, fmt.Errorf("method %s not found in ABI", methodName)
	}

	outputs := make([]interface{}, len(method.Outputs))
	if err := contractABI.UnpackIntoInterface(&outputs, methodName, result); err != nil {
		return nil, errors.Wrap(err, "failed to unpack result")
	}

	// Convert to string representation
	stringValue, err := formatOutputValue(outputs, method.Outputs)
	if err != nil {
		return nil, errors.Wrap(err, "failed to format output")
	}

	var decodedValue interface{}
	if len(outputs) == 1 {
		decodedValue = outputs[0]
	} else {
		decodedValue = outputs
	}

	return &CallResult{
		RawValue:    result,
		DecodedValue: decodedValue,
		StringValue: stringValue,
	}, nil
}

// extractMethodName extracts method name from signature
// e.g., "balanceOf(address)" -> "balanceOf"
func extractMethodName(signature string) string {
	idx := strings.Index(signature, "(")
	if idx == -1 {
		return signature
	}
	return signature[:idx]
}

// formatOutputValue formats the output value as a string
func formatOutputValue(outputs []interface{}, types abi.Arguments) (string, error) {
	if len(outputs) == 0 {
		return "", nil
	}

	// Single output
	if len(outputs) == 1 {
		return formatSingleValue(outputs[0], types[0].Type)
	}

	// Multiple outputs
	var result strings.Builder
	result.WriteString("{")
	for i, output := range outputs {
		if i > 0 {
			result.WriteString(", ")
		}
		formatted, err := formatSingleValue(output, types[i].Type)
		if err != nil {
			return "", err
		}
		result.WriteString(fmt.Sprintf("%s: %s", types[i].Name, formatted))
	}
	result.WriteString("}")

	return result.String(), nil
}

// formatSingleValue formats a single value based on its type
func formatSingleValue(value interface{}, abiType abi.Type) (string, error) {
	switch abiType.T {
	case abi.UintTy, abi.IntTy:
		if bigInt, ok := value.(*big.Int); ok {
			return bigInt.String(), nil
		}
		return fmt.Sprintf("%v", value), nil

	case abi.AddressTy:
		if addr, ok := value.(common.Address); ok {
			return addr.Hex(), nil
		}
		return fmt.Sprintf("%v", value), nil

	case abi.BoolTy:
		return fmt.Sprintf("%v", value), nil

	case abi.StringTy:
		return fmt.Sprintf("%v", value), nil

	case abi.BytesTy, abi.FixedBytesTy:
		if bytes, ok := value.([]byte); ok {
			return common.Bytes2Hex(bytes), nil
		}
		return fmt.Sprintf("%v", value), nil

	case abi.ArrayTy, abi.SliceTy:
		// For arrays/slices, convert to JSON
		jsonBytes, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		return string(jsonBytes), nil

	default:
		// Fallback to default formatting
		return fmt.Sprintf("%v", value), nil
	}
}

// CompareValues compares two values based on the condition
func CompareValues(current, previous, threshold string, condition string, returnType string) (bool, error) {
	switch returnType {
	case "uint256", "uint128", "uint64", "uint32", "uint16", "uint8",
	     "int256", "int128", "int64", "int32", "int16", "int8":
		return compareNumericValues(current, previous, threshold, condition)

	case "bool":
		return compareBoolValues(current, previous, condition)

	case "string":
		return compareStringValues(current, previous, threshold, condition)

	case "address":
		return compareAddressValues(current, previous, condition)

	default:
		// Default to string comparison
		return compareStringValues(current, previous, threshold, condition)
	}
}

// compareNumericValues compares numeric values
func compareNumericValues(current, previous, threshold string, condition string) (bool, error) {
	currVal := new(big.Int)
	if _, ok := currVal.SetString(current, 10); !ok {
		return false, fmt.Errorf("invalid current value: %s", current)
	}

	switch condition {
	case "above":
		thresholdVal := new(big.Int)
		if _, ok := thresholdVal.SetString(threshold, 10); !ok {
			return false, fmt.Errorf("invalid threshold: %s", threshold)
		}
		return currVal.Cmp(thresholdVal) > 0, nil

	case "below":
		thresholdVal := new(big.Int)
		if _, ok := thresholdVal.SetString(threshold, 10); !ok {
			return false, fmt.Errorf("invalid threshold: %s", threshold)
		}
		return currVal.Cmp(thresholdVal) < 0, nil

	case "change":
		if previous == "" {
			return false, nil // No previous value to compare
		}
		prevVal := new(big.Int)
		if _, ok := prevVal.SetString(previous, 10); !ok {
			return false, fmt.Errorf("invalid previous value: %s", previous)
		}
		diff := new(big.Int).Sub(currVal, prevVal)
		diff = diff.Abs(diff)

		thresholdVal := new(big.Int)
		if _, ok := thresholdVal.SetString(threshold, 10); !ok {
			return false, fmt.Errorf("invalid threshold: %s", threshold)
		}
		return diff.Cmp(thresholdVal) >= 0, nil

	case "equals":
		thresholdVal := new(big.Int)
		if _, ok := thresholdVal.SetString(threshold, 10); !ok {
			return false, fmt.Errorf("invalid threshold: %s", threshold)
		}
		return currVal.Cmp(thresholdVal) == 0, nil

	case "not_equals":
		if previous == "" {
			return false, nil
		}
		prevVal := new(big.Int)
		if _, ok := prevVal.SetString(previous, 10); !ok {
			return false, fmt.Errorf("invalid previous value: %s", previous)
		}
		return currVal.Cmp(prevVal) != 0, nil

	default:
		return false, fmt.Errorf("unsupported condition: %s", condition)
	}
}

// compareBoolValues compares boolean values
func compareBoolValues(current, previous string, condition string) (bool, error) {
	switch condition {
	case "equals":
		return current == "true", nil

	case "not_equals":
		if previous == "" {
			return false, nil
		}
		return current != previous, nil

	default:
		return false, fmt.Errorf("unsupported condition for bool: %s", condition)
	}
}

// compareStringValues compares string values
func compareStringValues(current, previous, threshold string, condition string) (bool, error) {
	switch condition {
	case "equals":
		return current == threshold, nil

	case "not_equals":
		if previous == "" {
			return false, nil
		}
		return current != previous, nil

	case "contains":
		return strings.Contains(current, threshold), nil

	default:
		return false, fmt.Errorf("unsupported condition for string: %s", condition)
	}
}

// compareAddressValues compares address values
func compareAddressValues(current, previous string, condition string) (bool, error) {
	switch condition {
	case "equals":
		// Case-insensitive comparison
		return strings.EqualFold(current, previous), nil

	case "not_equals":
		if previous == "" {
			return false, nil
		}
		return !strings.EqualFold(current, previous), nil

	default:
		return false, fmt.Errorf("unsupported condition for address: %s", condition)
	}
}
