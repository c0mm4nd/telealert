package contract

import (
	"encoding/json"
	"fmt"
	"strings"
)

type abiArgument struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type abiFunction struct {
	Constant        bool          `json:"constant"`
	Inputs          []abiArgument `json:"inputs"`
	Name            string        `json:"name"`
	Outputs         []abiArgument `json:"outputs"`
	StateMutability string        `json:"stateMutability"`
	Type            string        `json:"type"`
}

func BuildReadOnlyMethodABI(signature, returnType string) (string, error) {
	name, inputTypes, err := parseFunctionSignature(signature)
	if err != nil {
		return "", err
	}

	if returnType == "" {
		return "", fmt.Errorf("return type is required")
	}

	inputs := make([]abiArgument, 0, len(inputTypes))
	for index, inputType := range inputTypes {
		inputs = append(inputs, abiArgument{
			Name: fmt.Sprintf("arg%d", index),
			Type: inputType,
		})
	}

	payload := []abiFunction{{
		Constant:        true,
		Inputs:          inputs,
		Name:            name,
		Outputs:         []abiArgument{{Name: "", Type: returnType}},
		StateMutability: "view",
		Type:            "function",
	}}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal abi: %w", err)
	}

	return string(data), nil
}

func parseFunctionSignature(signature string) (string, []string, error) {
	signature = strings.TrimSpace(signature)
	open := strings.Index(signature, "(")
	close := strings.LastIndex(signature, ")")
	if open <= 0 || close < open {
		return "", nil, fmt.Errorf("invalid method signature: %s", signature)
	}

	name := strings.TrimSpace(signature[:open])
	if name == "" {
		return "", nil, fmt.Errorf("invalid method signature: %s", signature)
	}

	rawParams := strings.TrimSpace(signature[open+1 : close])
	if rawParams == "" {
		return name, nil, nil
	}

	parts := strings.Split(rawParams, ",")
	params := make([]string, 0, len(parts))
	for _, part := range parts {
		paramType := strings.TrimSpace(part)
		if paramType == "" {
			return "", nil, fmt.Errorf("invalid method signature: %s", signature)
		}
		params = append(params, paramType)
	}

	return name, params, nil
}
