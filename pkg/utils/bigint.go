package utils

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/shopspring/decimal"
)

// FormatTokenAmount formats a big.Int token amount with decimals
func FormatTokenAmount(amount *big.Int, decimals int) string {
	if amount == nil {
		return "0"
	}

	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)

	// Convert to decimal for precise formatting
	amountDec := decimal.NewFromBigInt(amount, 0)
	divisorDec := decimal.NewFromBigInt(divisor, 0)
	result := amountDec.Div(divisorDec)

	// Format with up to 6 decimal places, remove trailing zeros
	formatted := result.StringFixed(6)
	formatted = strings.TrimRight(formatted, "0")
	formatted = strings.TrimRight(formatted, ".")

	return formatted
}

// ParseTokenAmount parses a string amount to big.Int with decimals
func ParseTokenAmount(amount string, decimals int) (*big.Int, error) {
	// Parse as decimal
	dec, err := decimal.NewFromString(amount)
	if err != nil {
		return nil, fmt.Errorf("invalid amount: %w", err)
	}

	// Multiply by 10^decimals
	multiplier := decimal.NewFromInt(10).Pow(decimal.NewFromInt(int64(decimals)))
	result := dec.Mul(multiplier)

	// Convert to big.Int
	return result.BigInt(), nil
}

// CompareBigInt compares two big.Int values
// Returns: -1 if a < b, 0 if a == b, 1 if a > b
func CompareBigInt(a, b *big.Int) int {
	if a == nil || b == nil {
		if a == b {
			return 0
		}
		if a == nil {
			return -1
		}
		return 1
	}
	return a.Cmp(b)
}

// AddCommas adds thousands separators to a number string
func AddCommas(s string) string {
	// Split on decimal point
	parts := strings.Split(s, ".")
	intPart := parts[0]

	// Add commas to integer part
	var result strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			result.WriteString(",")
		}
		result.WriteRune(r)
	}

	// Add decimal part if exists
	if len(parts) > 1 {
		result.WriteString(".")
		result.WriteString(parts[1])
	}

	return result.String()
}
