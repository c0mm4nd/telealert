package utils

import (
	"regexp"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

var addressRegex = regexp.MustCompile("^0x[0-9a-fA-F]{40}$")

// IsValidAddress checks if a string is a valid Ethereum address
func IsValidAddress(address string) bool {
	if !addressRegex.MatchString(address) {
		return false
	}
	return true
}

// NormalizeAddress normalizes an Ethereum address to checksummed format
func NormalizeAddress(address string) string {
	if !IsValidAddress(address) {
		return ""
	}
	return common.HexToAddress(address).Hex()
}

// ShortenAddress shortens an Ethereum address for display (0x1234...5678)
func ShortenAddress(address string) string {
	if len(address) < 10 {
		return address
	}
	return address[:6] + "..." + address[len(address)-4:]
}

// AddressesEqual compares two addresses for equality (case-insensitive)
func AddressesEqual(addr1, addr2 string) bool {
	return strings.EqualFold(addr1, addr2)
}
