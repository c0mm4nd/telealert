-- Extend monitoring to support arbitrary read-only contract method calls
-- This migration adds fields to support custom method monitoring beyond just balance

-- Add new fields for method call monitoring
ALTER TABLE monitor_configs ADD COLUMN method_signature TEXT;  -- e.g., "totalSupply()", "balanceOf(address)"
ALTER TABLE monitor_configs ADD COLUMN method_abi TEXT;        -- JSON ABI for the method
ALTER TABLE monitor_configs ADD COLUMN method_params TEXT;     -- JSON array of parameters
ALTER TABLE monitor_configs ADD COLUMN return_type TEXT;       -- Return type: uint256, string, bool, address, etc.
ALTER TABLE monitor_configs ADD COLUMN last_value TEXT;        -- Last queried return value (as string)
ALTER TABLE monitor_configs ADD COLUMN expected_value TEXT;    -- Expected value for equals/not_equals conditions

-- Update threshold_condition to support more comparison types
-- Existing values: 'above', 'below', 'change'
-- New values: 'equals', 'not_equals', 'contains' (for strings)

-- Add comments for clarity (SQLite doesn't support ALTER COLUMN COMMENT, so we document here)
-- method_signature: The method to call, e.g., "balanceOf(address)", "totalSupply()", "name()"
-- method_abi: Full ABI JSON for the method (helps with encoding params and decoding results)
-- method_params: JSON array of parameter values, e.g., ["0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb"]
-- return_type: Type of return value - used for proper parsing and display
-- last_value: Cached last return value for comparison
-- expected_value: For equals/not_equals conditions, the value to compare against

-- Example usage:
-- Monitor USDC totalSupply:
--   method_signature: "totalSupply()"
--   method_params: "[]"
--   return_type: "uint256"
--   threshold_condition: "change"
--   balance_threshold: "1000000000000" (trigger if supply changes by > 1M USDC)

-- Monitor specific address's voting power:
--   method_signature: "getVotes(address)"
--   method_params: "[\"0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb\"]"
--   return_type: "uint256"
--   threshold_condition: "above"
--   balance_threshold: "100000000000000000000" (trigger if > 100 tokens)

-- Monitor DAO proposal state:
--   method_signature: "state(uint256)"
--   method_params: "[\"42\"]"
--   return_type: "uint8"
--   threshold_condition: "equals"
--   expected_value: "4" (4 = Executed)

-- Note: For backward compatibility:
-- - Legacy balance monitoring (token_address field) still works
-- - If method_signature is set, it takes precedence over token_address
-- - balanceOf monitoring can be expressed as:
--   method_signature: "balanceOf(address)"
--   method_params: JSON array with the address to check
