# Changelog

All notable changes to TeleAlert will be documented in this file.

## [Unreleased]

### Added
- **Generic Contract State Monitoring** - Major feature expansion beyond simple balance monitoring
  - Support for calling arbitrary read-only contract methods (view/pure functions)
  - Custom method signature and parameters configuration
  - Support for multiple return types: uint256, string, bool, address, bytes, tuples
  - Extended threshold conditions: above, below, change, equals, not_equals, contains
  - Backward compatible with legacy balance monitoring

- **New Monitor Type**: `state` - Generic contract state monitoring
  - `method_signature` field for method name and parameters
  - `method_abi` field for method ABI JSON
  - `method_params` field for method call parameters
  - `return_type` field for return value type specification
  - `last_value` field for caching previous query results
  - `expected_value` field for equals/not_equals conditions

- **Contract Call Utilities** (`pkg/contract/call.go`)
  - `CallReadOnlyMethod()` - Execute read-only contract calls via RPC
  - `CompareValues()` - Compare values based on type and condition
  - Support for numeric, boolean, string, and address comparisons
  - Automatic value formatting and conversion

- **Enhanced Threshold Conditions**
  - `ThresholdEquals` - Match exact value
  - `ThresholdNotEquals` - Detect any value change
  - `ThresholdContains` - String substring matching

- **Documentation**
  - Comprehensive state monitoring examples
  - Quick start guide for contract state monitoring
  - Method ABI reference and best practices

### Changed
- Database schema extended with new fields for state monitoring
  - Migration `003_extend_state_monitoring.sql` adds support for custom methods
  - All Storage layer methods updated to handle new fields
  - MonitorConfig model enhanced with state monitoring capabilities

### Migration Notes
- Run database migrations to add new fields: `method_signature`, `method_abi`, `method_params`, `return_type`, `last_value`, `expected_value`
- Legacy balance monitoring continues to work without changes
- New monitors should use `monitor_type: "state"` for full feature access

## [1.0.0] - 2026-03-02

### Added
- Initial project structure and architecture
- Database layer with SQLite support
  - User management
  - Chain configuration
  - Monitor configuration
  - Alert history
  - Alert deduplication

- Configuration management
  - Viper-based config loading
  - Multi-chain support
  - Environment variable override

- Data models
  - User, Chain, MonitorConfig, Alert models
  - JSON serialization support

- Utilities
  - Zap logger integration
  - Address validation and formatting
  - Big integer handling
  - Common ERC20/ERC721 ABIs

- Deployment support
  - Dockerfile for containerization
  - docker-compose configuration
  - Comprehensive README

### Planned Features (Phase 2-4)
- Telegram Bot implementation
- Blockchain RPC client and chain manager
- Event monitoring system
- Transaction monitoring system
- Alert queue and notification system
- Monitor manager and scheduler

---

## Version Naming

We use [Semantic Versioning](https://semver.org/):
- MAJOR version for incompatible API changes
- MINOR version for new functionality in a backward compatible manner
- PATCH version for backward compatible bug fixes

## Categories

- **Added** - New features
- **Changed** - Changes in existing functionality
- **Deprecated** - Soon-to-be removed features
- **Removed** - Removed features
- **Fixed** - Bug fixes
- **Security** - Security fixes
