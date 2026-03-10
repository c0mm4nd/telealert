package contract

import (
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

type MethodInfo struct {
	ReadOnly    bool
	OutputCount int
}

func DescribeMethod(methodABI string, methodSignature string) (*MethodInfo, error) {
	contractABI, err := abi.JSON(strings.NewReader(methodABI))
	if err != nil {
		return nil, fmt.Errorf("parse method abi: %w", err)
	}

	methodName := extractMethodName(methodSignature)
	method, exists := contractABI.Methods[methodName]
	if !exists {
		return nil, fmt.Errorf("method %s not found in ABI", methodName)
	}

	return &MethodInfo{
		ReadOnly:    method.IsConstant(),
		OutputCount: len(method.Outputs),
	}, nil
}
