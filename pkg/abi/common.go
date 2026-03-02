package abi

// Common ERC20 ABI
const ERC20ABI = `[
	{
		"constant": true,
		"inputs": [],
		"name": "name",
		"outputs": [{"name": "", "type": "string"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "symbol",
		"outputs": [{"name": "", "type": "string"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "decimals",
		"outputs": [{"name": "", "type": "uint8"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [{"name": "account", "type": "address"}],
		"name": "balanceOf",
		"outputs": [{"name": "", "type": "uint256"}],
		"type": "function"
	},
	{
		"anonymous": false,
		"inputs": [
			{"indexed": true, "name": "from", "type": "address"},
			{"indexed": true, "name": "to", "type": "address"},
			{"indexed": false, "name": "value", "type": "uint256"}
		],
		"name": "Transfer",
		"type": "event"
	},
	{
		"anonymous": false,
		"inputs": [
			{"indexed": true, "name": "owner", "type": "address"},
			{"indexed": true, "name": "spender", "type": "address"},
			{"indexed": false, "name": "value", "type": "uint256"}
		],
		"name": "Approval",
		"type": "event"
	}
]`

// Common event signatures
const (
	// ERC20 events
	EventTransfer        = "Transfer(address,address,uint256)"
	EventApproval        = "Approval(address,address,uint256)"

	// ERC721 events
	EventTransferNFT     = "Transfer(address,address,uint256)"
	EventApprovalNFT     = "Approval(address,address,uint256)"
	EventApprovalForAll  = "ApprovalForAll(address,address,bool)"

	// Uniswap V2 events
	EventSwap            = "Swap(address,uint256,uint256,uint256,uint256,address)"
	EventSync            = "Sync(uint112,uint112)"
	EventMint            = "Mint(address,uint256,uint256)"
	EventBurn            = "Burn(address,uint256,uint256,address)"
)

// CommonEventSignatures returns a map of common event signatures
func CommonEventSignatures() map[string]string {
	return map[string]string{
		"Transfer (ERC20)":       EventTransfer,
		"Approval (ERC20)":       EventApproval,
		"Transfer (ERC721)":      EventTransferNFT,
		"Approval (ERC721)":      EventApprovalNFT,
		"ApprovalForAll":         EventApprovalForAll,
		"Swap (Uniswap)":         EventSwap,
		"Sync (Uniswap)":         EventSync,
		"Mint (Uniswap)":         EventMint,
		"Burn (Uniswap)":         EventBurn,
	}
}
