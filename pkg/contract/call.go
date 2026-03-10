package contract

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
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
	FromAddress     string        // Optional msg.sender for eth_call simulation
	Value           string        // Optional msg.value in wei for eth_call simulation
	ExpectRevert    bool          // Decode the expected revert payload as a result
	ExpectedError   string        // Optional custom error name for revert decoding
}

// CallResult represents the result of a contract method call
type CallResult struct {
	RawValue        []byte      // Raw bytes returned
	DecodedValue    interface{} // Decoded value
	NormalizedValue interface{} // JSON-friendly normalized value
	StringValue     string      // String representation
}

// CallReadOnlyMethod calls a read-only contract method and returns the result
func CallReadOnlyMethod(ctx context.Context, client *ethclient.Client, call *MethodCall) (*CallResult, error) {
	contractAddr := common.HexToAddress(call.ContractAddress)

	contractABI, err := abi.JSON(strings.NewReader(call.MethodABI))
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse ABI")
	}

	methodName := extractMethodName(call.MethodSignature)
	method, exists := contractABI.Methods[methodName]
	if !exists {
		return nil, fmt.Errorf("method %s not found in ABI", methodName)
	}

	normalizedParams, err := normalizeMethodParams(call.Params, method.Inputs)
	if err != nil {
		return nil, errors.Wrap(err, "failed to normalize method params")
	}

	callData, err := contractABI.Pack(methodName, normalizedParams...)
	if err != nil {
		return nil, errors.Wrap(err, "failed to pack method call")
	}

	msg := ethereum.CallMsg{To: &contractAddr, Data: callData}
	if from := strings.TrimSpace(call.FromAddress); from != "" {
		if !common.IsHexAddress(from) {
			return nil, fmt.Errorf("invalid from address: %s", from)
		}
		msg.From = common.HexToAddress(from)
	}
	if rawValue := strings.TrimSpace(call.Value); rawValue != "" {
		value, err := parseBigInt(rawValue)
		if err != nil {
			return nil, errors.Wrap(err, "failed to parse call value")
		}
		if value.Sign() < 0 {
			return nil, fmt.Errorf("call value must be non-negative")
		}
		msg.Value = value
	}

	result, err := client.CallContract(ctx, msg, nil)
	if err != nil {
		if call.ExpectRevert {
			decoded, decodeErr := decodeRevertCallResult(contractABI, call.ExpectedError, err)
			if decodeErr != nil {
				return nil, errors.Wrap(decodeErr, "failed to decode revert result")
			}
			return decoded, nil
		}
		return nil, errors.Wrap(err, "contract call failed")
	}
	if call.ExpectRevert {
		label := strings.TrimSpace(call.ExpectedError)
		if label == "" {
			label = "custom error"
		}
		return nil, fmt.Errorf("expected revert result %s but call succeeded", label)
	}

	outputs, err := method.Outputs.Unpack(result)
	if err != nil {
		return nil, errors.Wrap(err, "failed to unpack result")
	}

	stringValue, err := formatOutputValue(outputs, method.Outputs)
	if err != nil {
		return nil, errors.Wrap(err, "failed to format output")
	}

	normalizedValue, err := normalizeOutputs(outputs, method.Outputs)
	if err != nil {
		return nil, errors.Wrap(err, "failed to normalize output")
	}

	var decodedValue interface{}
	if len(outputs) == 1 {
		decodedValue = outputs[0]
	} else {
		decodedValue = outputs
	}

	return &CallResult{
		RawValue:        result,
		DecodedValue:    decodedValue,
		NormalizedValue: normalizedValue,
		StringValue:     stringValue,
	}, nil
}

func decodeRevertCallResult(contractABI abi.ABI, expectedError string, callErr error) (*CallResult, error) {
	revertData, ok := ethclient.RevertErrorData(callErr)
	if !ok {
		return nil, callErr
	}
	if len(revertData) < 4 {
		return nil, fmt.Errorf("revert data too short")
	}

	var errABI abi.Error
	if label := strings.TrimSpace(expectedError); label != "" {
		resolved, exists := contractABI.Errors[label]
		if !exists {
			return nil, fmt.Errorf("error %s not found in ABI", label)
		}
		if !bytes.Equal(revertData[:4], resolved.ID.Bytes()[:4]) {
			return nil, fmt.Errorf("unexpected revert error selector for %s", label)
		}
		errABI = resolved
	} else {
		var selector [4]byte
		copy(selector[:], revertData[:4])
		resolved, err := contractABI.ErrorByID(selector)
		if err != nil {
			return nil, err
		}
		errABI = *resolved
	}

	outputs, err := errABI.Inputs.Unpack(revertData[4:])
	if err != nil {
		return nil, err
	}

	stringValue, err := formatOutputValue(outputs, errABI.Inputs)
	if err != nil {
		return nil, err
	}
	normalizedValue, err := normalizeOutputs(outputs, errABI.Inputs)
	if err != nil {
		return nil, err
	}

	var decodedValue interface{}
	if len(outputs) == 1 {
		decodedValue = outputs[0]
	} else {
		decodedValue = outputs
	}

	return &CallResult{
		RawValue:        revertData,
		DecodedValue:    decodedValue,
		NormalizedValue: normalizedValue,
		StringValue:     stringValue,
	}, nil
}

func normalizeMethodParams(params []interface{}, inputs abi.Arguments) ([]interface{}, error) {
	if len(params) != len(inputs) {
		return nil, fmt.Errorf("parameter count mismatch: expected %d, got %d", len(inputs), len(params))
	}

	normalized := make([]interface{}, len(params))
	for index, input := range inputs {
		value, err := normalizeMethodParam(params[index], input.Type)
		if err != nil {
			return nil, fmt.Errorf("param %d: %w", index, err)
		}
		normalized[index] = value
	}

	return normalized, nil
}

func normalizeMethodParam(value interface{}, abiType abi.Type) (interface{}, error) {
	switch abiType.T {
	case abi.AddressTy:
		return normalizeAddressParam(value)
	case abi.UintTy, abi.IntTy:
		return normalizeNumericParam(value, abiType)
	case abi.BoolTy:
		return normalizeBoolParam(value)
	case abi.StringTy:
		if typed, ok := value.(string); ok {
			return typed, nil
		}
		return fmt.Sprintf("%v", value), nil
	case abi.BytesTy:
		return normalizeBytesParam(value)
	case abi.FixedBytesTy:
		return normalizeFixedBytesParam(value, abiType)
	case abi.ArrayTy, abi.SliceTy:
		return normalizeArrayOrSliceParam(value, abiType)
	case abi.TupleTy:
		return normalizeTupleParam(value, abiType)
	default:
		return value, nil
	}
}

func normalizeAddressParam(value interface{}) (common.Address, error) {
	switch typed := value.(type) {
	case common.Address:
		return typed, nil
	case string:
		if !common.IsHexAddress(typed) {
			return common.Address{}, fmt.Errorf("invalid address: %s", typed)
		}
		return common.HexToAddress(typed), nil
	default:
		return common.Address{}, fmt.Errorf("unsupported address param type: %T", value)
	}
}

func normalizeNumericParam(value interface{}, abiType abi.Type) (interface{}, error) {
	targetType := abiType.GetType()
	parsed, err := parseBigInt(value)
	if err != nil {
		return nil, err
	}

	if targetType == reflect.TypeOf(&big.Int{}) {
		return parsed, nil
	}

	kind := targetType.Kind()
	switch kind {
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		if parsed.Sign() < 0 || parsed.BitLen() > targetType.Bits() {
			return nil, fmt.Errorf("value %s overflows %s", parsed.String(), targetType)
		}
		result := reflect.New(targetType).Elem()
		result.SetUint(parsed.Uint64())
		return result.Interface(), nil
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		if !parsed.IsInt64() {
			return nil, fmt.Errorf("value %s overflows %s", parsed.String(), targetType)
		}
		valueInt := parsed.Int64()
		bits := targetType.Bits()
		minValue := int64(math.MinInt64)
		maxValue := int64(math.MaxInt64)
		if bits < 64 {
			minValue = -(int64(1) << (bits - 1))
			maxValue = (int64(1) << (bits - 1)) - 1
		}
		if valueInt < minValue || valueInt > maxValue {
			return nil, fmt.Errorf("value %s overflows %s", parsed.String(), targetType)
		}
		result := reflect.New(targetType).Elem()
		result.SetInt(valueInt)
		return result.Interface(), nil
	default:
		return nil, fmt.Errorf("unsupported numeric type: %s", targetType)
	}
}

func normalizeBoolParam(value interface{}) (bool, error) {
	switch typed := value.(type) {
	case bool:
		return typed, nil
	case string:
		lower := strings.ToLower(strings.TrimSpace(typed))
		if lower == "true" {
			return true, nil
		}
		if lower == "false" {
			return false, nil
		}
		return false, fmt.Errorf("invalid bool value: %s", typed)
	default:
		return false, fmt.Errorf("unsupported bool param type: %T", value)
	}
}

func normalizeBytesParam(value interface{}) ([]byte, error) {
	switch typed := value.(type) {
	case []byte:
		return typed, nil
	case string:
		trimmed := strings.TrimPrefix(typed, "0x")
		decoded, err := hex.DecodeString(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid bytes value: %w", err)
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("unsupported bytes param type: %T", value)
	}
}

func normalizeFixedBytesParam(value interface{}, abiType abi.Type) (interface{}, error) {
	targetType := abiType.GetType()
	result := reflect.New(targetType).Elem()

	var raw []byte
	switch typed := value.(type) {
	case string:
		decoded, err := hex.DecodeString(strings.TrimPrefix(typed, "0x"))
		if err != nil {
			return nil, fmt.Errorf("invalid fixed bytes value: %w", err)
		}
		raw = decoded
	case []byte:
		raw = typed
	default:
		valueOf := reflect.ValueOf(value)
		if valueOf.IsValid() && valueOf.Type() == targetType {
			return value, nil
		}
		if hash, ok := value.(common.Hash); ok {
			raw = hash[:]
		} else {
			return nil, fmt.Errorf("unsupported fixed bytes param type: %T", value)
		}
	}

	if len(raw) != targetType.Len() {
		return nil, fmt.Errorf("invalid fixed bytes length: expected %d, got %d", targetType.Len(), len(raw))
	}
	reflect.Copy(result, reflect.ValueOf(raw))
	return result.Interface(), nil
}

func normalizeArrayOrSliceParam(value interface{}, abiType abi.Type) (interface{}, error) {
	items, err := asInterfaceSlice(value)
	if err != nil {
		return nil, err
	}

	targetType := abiType.GetType()
	if abiType.T == abi.ArrayTy && len(items) != targetType.Len() {
		return nil, fmt.Errorf("array length mismatch: expected %d, got %d", targetType.Len(), len(items))
	}

	var result reflect.Value
	if abiType.T == abi.SliceTy {
		result = reflect.MakeSlice(targetType, len(items), len(items))
	} else {
		result = reflect.New(targetType).Elem()
	}

	for index, item := range items {
		normalized, err := normalizeMethodParam(item, *abiType.Elem)
		if err != nil {
			return nil, fmt.Errorf("index %d: %w", index, err)
		}
		if err := setReflectValue(result.Index(index), normalized); err != nil {
			return nil, fmt.Errorf("index %d: %w", index, err)
		}
	}

	return result.Interface(), nil
}

func normalizeTupleParam(value interface{}, abiType abi.Type) (interface{}, error) {
	targetType := abiType.GetType()
	valueOf := reflect.ValueOf(value)
	if valueOf.IsValid() && valueOf.Type().AssignableTo(targetType) {
		return value, nil
	}

	items, err := tupleValues(value, abiType)
	if err != nil {
		return nil, err
	}
	if len(items) != len(abiType.TupleElems) {
		return nil, fmt.Errorf("tuple length mismatch: expected %d, got %d", len(abiType.TupleElems), len(items))
	}

	result := reflect.New(targetType).Elem()
	for index, item := range items {
		normalized, err := normalizeMethodParam(item, *abiType.TupleElems[index])
		if err != nil {
			return nil, fmt.Errorf("tuple field %s: %w", abiType.TupleRawNames[index], err)
		}
		if err := setReflectValue(result.Field(index), normalized); err != nil {
			return nil, fmt.Errorf("tuple field %s: %w", abiType.TupleRawNames[index], err)
		}
	}

	return result.Interface(), nil
}

func tupleValues(value interface{}, abiType abi.Type) ([]interface{}, error) {
	switch typed := value.(type) {
	case map[string]interface{}:
		items := make([]interface{}, len(abiType.TupleElems))
		for index, name := range abiType.TupleRawNames {
			resolved, ok := typed[name]
			if !ok {
				fieldName := abiType.GetType().Field(index).Name
				resolved, ok = typed[fieldName]
			}
			if !ok {
				return nil, fmt.Errorf("tuple field %s missing", name)
			}
			items[index] = resolved
		}
		return items, nil
	default:
		valueOf := reflect.ValueOf(value)
		if !valueOf.IsValid() {
			return nil, fmt.Errorf("tuple value is nil")
		}
		switch valueOf.Kind() {
		case reflect.Slice, reflect.Array:
			items := make([]interface{}, valueOf.Len())
			for index := 0; index < valueOf.Len(); index++ {
				items[index] = valueOf.Index(index).Interface()
			}
			return items, nil
		case reflect.Struct:
			items := make([]interface{}, valueOf.NumField())
			for index := 0; index < valueOf.NumField(); index++ {
				items[index] = valueOf.Field(index).Interface()
			}
			return items, nil
		default:
			return nil, fmt.Errorf("unsupported tuple param type: %T", value)
		}
	}
}

func setReflectValue(target reflect.Value, value interface{}) error {
	if !target.CanSet() {
		return fmt.Errorf("target is not settable")
	}
	valueOf := reflect.ValueOf(value)
	if !valueOf.IsValid() {
		return fmt.Errorf("invalid value")
	}
	if valueOf.Type().AssignableTo(target.Type()) {
		target.Set(valueOf)
		return nil
	}
	if valueOf.Type().ConvertibleTo(target.Type()) {
		target.Set(valueOf.Convert(target.Type()))
		return nil
	}
	return fmt.Errorf("cannot assign %s to %s", valueOf.Type(), target.Type())
}

func asInterfaceSlice(value interface{}) ([]interface{}, error) {
	if typed, ok := value.([]interface{}); ok {
		return typed, nil
	}
	valueOf := reflect.ValueOf(value)
	if !valueOf.IsValid() {
		return nil, fmt.Errorf("value is nil")
	}
	if valueOf.Kind() != reflect.Slice && valueOf.Kind() != reflect.Array {
		return nil, fmt.Errorf("expected array or slice, got %T", value)
	}
	items := make([]interface{}, valueOf.Len())
	for index := 0; index < valueOf.Len(); index++ {
		items[index] = valueOf.Index(index).Interface()
	}
	return items, nil
}

func parseBigInt(value interface{}) (*big.Int, error) {
	switch typed := value.(type) {
	case *big.Int:
		return typed, nil
	case int:
		return big.NewInt(int64(typed)), nil
	case int8:
		return big.NewInt(int64(typed)), nil
	case int16:
		return big.NewInt(int64(typed)), nil
	case int32:
		return big.NewInt(int64(typed)), nil
	case int64:
		return big.NewInt(typed), nil
	case uint:
		return new(big.Int).SetUint64(uint64(typed)), nil
	case uint8:
		return new(big.Int).SetUint64(uint64(typed)), nil
	case uint16:
		return new(big.Int).SetUint64(uint64(typed)), nil
	case uint32:
		return new(big.Int).SetUint64(uint64(typed)), nil
	case uint64:
		return new(big.Int).SetUint64(typed), nil
	case float64:
		if typed != math.Trunc(typed) {
			return nil, fmt.Errorf("invalid numeric value: %v", typed)
		}
		return big.NewInt(int64(typed)), nil
	case json.Number:
		result := new(big.Int)
		if _, ok := result.SetString(typed.String(), 10); !ok {
			return nil, fmt.Errorf("invalid numeric value: %s", typed.String())
		}
		return result, nil
	case string:
		result := new(big.Int)
		if _, ok := result.SetString(strings.TrimSpace(typed), 10); !ok {
			return nil, fmt.Errorf("invalid numeric value: %s", typed)
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported numeric param type: %T", value)
	}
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

func formatOutputValue(outputs []interface{}, types abi.Arguments) (string, error) {
	normalized, err := normalizeOutputs(outputs, types)
	if err != nil {
		return "", err
	}
	return formatResolvedValue(normalized), nil
}

func normalizeOutputs(outputs []interface{}, types abi.Arguments) (interface{}, error) {
	if len(outputs) == 0 {
		return nil, nil
	}
	if len(outputs) == 1 {
		return normalizeOutputValue(outputs[0], types[0].Type)
	}

	allNamed := true
	for _, outputType := range types {
		if outputType.Name == "" {
			allNamed = false
			break
		}
	}

	if allNamed {
		result := make(map[string]interface{}, len(outputs))
		for index, output := range outputs {
			normalized, err := normalizeOutputValue(output, types[index].Type)
			if err != nil {
				return nil, err
			}
			result[types[index].Name] = normalized
		}
		return result, nil
	}

	result := make([]interface{}, len(outputs))
	for index, output := range outputs {
		normalized, err := normalizeOutputValue(output, types[index].Type)
		if err != nil {
			return nil, err
		}
		result[index] = normalized
	}
	return result, nil
}

func normalizeOutputValue(value interface{}, abiType abi.Type) (interface{}, error) {
	switch abiType.T {
	case abi.UintTy, abi.IntTy:
		parsed, err := parseBigInt(value)
		if err != nil {
			valueOf := reflect.ValueOf(value)
			if valueOf.IsValid() && isIntKind(valueOf.Kind()) {
				return fmt.Sprintf("%d", valueOf.Int()), nil
			}
			if valueOf.IsValid() && isUintKind(valueOf.Kind()) {
				return fmt.Sprintf("%d", valueOf.Uint()), nil
			}
			return nil, err
		}
		return parsed.String(), nil
	case abi.AddressTy:
		if addr, ok := value.(common.Address); ok {
			return addr.Hex(), nil
		}
		return fmt.Sprintf("%v", value), nil
	case abi.BoolTy:
		if typed, ok := value.(bool); ok {
			return typed, nil
		}
		return fmt.Sprintf("%v", value) == "true", nil
	case abi.StringTy:
		return fmt.Sprintf("%v", value), nil
	case abi.BytesTy:
		if bytesValue, ok := value.([]byte); ok {
			return "0x" + hex.EncodeToString(bytesValue), nil
		}
		return fmt.Sprintf("%v", value), nil
	case abi.FixedBytesTy:
		valueOf := reflect.ValueOf(value)
		if valueOf.IsValid() && valueOf.Kind() == reflect.Array && valueOf.Type().Elem().Kind() == reflect.Uint8 {
			bytesValue := make([]byte, valueOf.Len())
			for index := 0; index < valueOf.Len(); index++ {
				bytesValue[index] = byte(valueOf.Index(index).Uint())
			}
			return "0x" + hex.EncodeToString(bytesValue), nil
		}
		return fmt.Sprintf("%v", value), nil
	case abi.ArrayTy, abi.SliceTy:
		items, err := asInterfaceSlice(value)
		if err != nil {
			return nil, err
		}
		result := make([]interface{}, len(items))
		for index, item := range items {
			normalized, err := normalizeOutputValue(item, *abiType.Elem)
			if err != nil {
				return nil, err
			}
			result[index] = normalized
		}
		return result, nil
	case abi.TupleTy:
		items, err := tupleValues(value, abiType)
		if err != nil {
			return nil, err
		}
		result := make(map[string]interface{}, len(items))
		for index, item := range items {
			name := abiType.TupleRawNames[index]
			if name == "" {
				name = fmt.Sprintf("field%d", index)
			}
			normalized, err := normalizeOutputValue(item, *abiType.TupleElems[index])
			if err != nil {
				return nil, err
			}
			result[name] = normalized
		}
		return result, nil
	default:
		return fmt.Sprintf("%v", value), nil
	}
}

func isIntKind(kind reflect.Kind) bool {
	return kind >= reflect.Int && kind <= reflect.Int64
}

func isUintKind(kind reflect.Kind) bool {
	return kind >= reflect.Uint && kind <= reflect.Uint64
}

// CompareValues compares two values based on the condition
func CompareValues(current, previous, threshold string, condition string, returnType string) (bool, error) {
	switch returnType {
	case "uint256", "uint128", "uint64", "uint32", "uint16", "uint8",
		"int256", "int128", "int64", "int32", "int16", "int8":
		return compareNumericValues(current, previous, threshold, condition)
	case "bool":
		return compareBoolValues(current, previous, threshold, condition)
	case "string":
		return compareStringValues(current, previous, threshold, condition)
	case "address":
		return compareAddressValues(current, previous, threshold, condition)
	default:
		return compareStringValues(current, previous, threshold, condition)
	}
}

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
			return false, nil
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

func compareBoolValues(current, previous, threshold string, condition string) (bool, error) {
	switch condition {
	case "equals":
		return current == threshold, nil
	case "not_equals":
		if previous == "" {
			return false, nil
		}
		return current != previous, nil
	default:
		return false, fmt.Errorf("unsupported condition for bool: %s", condition)
	}
}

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

func compareAddressValues(current, previous, threshold string, condition string) (bool, error) {
	switch condition {
	case "equals":
		return strings.EqualFold(current, threshold), nil
	case "not_equals":
		if previous == "" {
			return false, nil
		}
		return !strings.EqualFold(current, previous), nil
	default:
		return false, fmt.Errorf("unsupported condition for address: %s", condition)
	}
}
