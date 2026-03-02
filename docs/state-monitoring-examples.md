# 合约状态监控示例

合约状态监控是一个强大的功能，允许你调用任意只读合约方法并监控其返回值的变化。

## 概述

传统的余额监控局限于 `balanceOf(address)` 方法。通过扩展的状态监控，你可以：

- ✅ 监控任意只读方法 (view/pure functions)
- ✅ 自定义方法参数
- ✅ 支持多种返回值类型 (uint256, string, bool, address, 等)
- ✅ 灵活的比较条件 (above, below, change, equals, not_equals, contains)

## 监控类型和条件

### 支持的返回值类型

- `uint256`, `uint128`, `uint64`, `uint32`, `uint16`, `uint8` - 无符号整数
- `int256`, `int128`, `int64`, `int32`, `int16`, `int8` - 有符号整数
- `string` - 字符串
- `bool` - 布尔值
- `address` - 以太坊地址
- `bytes`, `bytes32` - 字节数组

### 支持的比较条件

| 条件 | 适用类型 | 说明 |
|------|----------|------|
| `above` | 数值 | 当前值 > 阈值 |
| `below` | 数值 | 当前值 < 阈值 |
| `change` | 数值 | 变化量 >= 阈值 |
| `equals` | 所有 | 当前值 == 期望值 |
| `not_equals` | 所有 | 当前值 != 上次值 |
| `contains` | 字符串 | 字符串包含子串 |

## 示例配置

### 1. 监控 ERC20 代币总供应量

监控 USDC 的总供应量，当变化超过 100 万时告警。

```json
{
  "monitor_type": "state",
  "name": "USDC Total Supply Monitor",
  "chain_id": 1,
  "target_address": "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48",
  "method_signature": "totalSupply()",
  "method_abi": "[{\"constant\":true,\"inputs\":[],\"name\":\"totalSupply\",\"outputs\":[{\"name\":\"\",\"type\":\"uint256\"}],\"type\":\"function\"}]",
  "method_params": [],
  "return_type": "uint256",
  "threshold_condition": "change",
  "balance_threshold": "1000000000000",
  "check_interval": 300
}
```

### 2. 监控特定地址的投票权

监控某个地址在 Compound Governor 合约中的投票权，当超过 10 万票时告警。

```json
{
  "monitor_type": "state",
  "name": "Voting Power Monitor",
  "chain_id": 1,
  "target_address": "0xc0Da02939E1441F497fd74F78cE7Decb17B66529",
  "method_signature": "getVotes(address)",
  "method_abi": "[{\"constant\":true,\"inputs\":[{\"name\":\"account\",\"type\":\"address\"}],\"name\":\"getVotes\",\"outputs\":[{\"name\":\"\",\"type\":\"uint256\"}],\"type\":\"function\"}]",
  "method_params": ["0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb"],
  "return_type": "uint256",
  "threshold_condition": "above",
  "balance_threshold": "100000000000000000000000",
  "check_interval": 600
}
```

### 3. 监控 DAO 提案状态

监控提案 #42 的状态，当状态变为"已执行"(4)时告警。

```json
{
  "monitor_type": "state",
  "name": "Proposal #42 Status",
  "chain_id": 1,
  "target_address": "0xc0Da02939E1441F497fd74F78cE7Decb17B66529",
  "method_signature": "state(uint256)",
  "method_abi": "[{\"constant\":true,\"inputs\":[{\"name\":\"proposalId\",\"type\":\"uint256\"}],\"name\":\"state\",\"outputs\":[{\"name\":\"\",\"type\":\"uint8\"}],\"type\":\"function\"}]",
  "method_params": [42],
  "return_type": "uint8",
  "threshold_condition": "equals",
  "expected_value": "4",
  "check_interval": 120
}
```

### 4. 监控合约暂停状态

监控合约的 `paused()` 方法，当状态改变时告警。

```json
{
  "monitor_type": "state",
  "name": "Contract Pause Status",
  "chain_id": 1,
  "target_address": "0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984",
  "method_signature": "paused()",
  "method_abi": "[{\"constant\":true,\"inputs\":[],\"name\":\"paused\",\"outputs\":[{\"name\":\"\",\"type\":\"bool\"}],\"type\":\"function\"}]",
  "method_params": [],
  "return_type": "bool",
  "threshold_condition": "not_equals",
  "check_interval": 60
}
```

### 5. 监控代币名称变化

监控代币名称，检测是否被更改（某些可升级合约可能允许）。

```json
{
  "monitor_type": "state",
  "name": "Token Name Monitor",
  "chain_id": 1,
  "target_address": "0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984",
  "method_signature": "name()",
  "method_abi": "[{\"constant\":true,\"inputs\":[],\"name\":\"name\",\"outputs\":[{\"name\":\"\",\"type\":\"string\"}],\"type\":\"function\"}]",
  "method_params": [],
  "return_type": "string",
  "threshold_condition": "not_equals",
  "check_interval": 3600
}
```

### 6. 监控合约所有者

监控合约所有者地址，当所有权转移时告警。

```json
{
  "monitor_type": "state",
  "name": "Contract Owner Monitor",
  "chain_id": 1,
  "target_address": "0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984",
  "method_signature": "owner()",
  "method_abi": "[{\"constant\":true,\"inputs\":[],\"name\":\"owner\",\"outputs\":[{\"name\":\"\",\"type\":\"address\"}],\"type\":\"function\"}]",
  "method_params": [],
  "return_type": "address",
  "threshold_condition": "not_equals",
  "check_interval": 300
}
```

### 7. 监控 Uniswap V3 Pool 价格

监控 Uniswap V3 池的 `slot0()` 方法获取当前价格。

```json
{
  "monitor_type": "state",
  "name": "UNI/USDC Pool Price",
  "chain_id": 1,
  "target_address": "0x1d42064Fc4Beb5F8aAF85F4617AE8b3b5B8Bd801",
  "method_signature": "slot0()",
  "method_abi": "[{\"constant\":true,\"inputs\":[],\"name\":\"slot0\",\"outputs\":[{\"name\":\"sqrtPriceX96\",\"type\":\"uint160\"},{\"name\":\"tick\",\"type\":\"int24\"},{\"name\":\"observationIndex\",\"type\":\"uint16\"},{\"name\":\"observationCardinality\",\"type\":\"uint16\"},{\"name\":\"observationCardinalityNext\",\"type\":\"uint16\"},{\"name\":\"feeProtocol\",\"type\":\"uint8\"},{\"name\":\"unlocked\",\"type\":\"bool\"}],\"type\":\"function\"}]",
  "method_params": [],
  "return_type": "tuple",
  "threshold_condition": "change",
  "balance_threshold": "1000000000000000000",
  "check_interval": 60
}
```

### 8. 监控 NFT 所有者

监控特定 NFT 的所有者。

```json
{
  "monitor_type": "state",
  "name": "CryptoPunk #1234 Owner",
  "chain_id": 1,
  "target_address": "0xb47e3cd837dDF8e4c57F05d70Ab865de6e193BBB",
  "method_signature": "ownerOf(uint256)",
  "method_abi": "[{\"constant\":true,\"inputs\":[{\"name\":\"tokenId\",\"type\":\"uint256\"}],\"name\":\"ownerOf\",\"outputs\":[{\"name\":\"\",\"type\":\"address\"}],\"type\":\"function\"}]",
  "method_params": [1234],
  "return_type": "address",
  "threshold_condition": "not_equals",
  "check_interval": 300
}
```

## Telegram Bot 使用流程

通过 Telegram Bot 创建状态监控：

```
用户: /newmonitor

Bot: 请选择监控类型:
     [📊 事件监控] [📈 状态监控] [💸 交易监控]

用户: 📈 状态监控

Bot: 请选择区块链:
     [Ethereum] [BSC] [Polygon]

用户: Ethereum

Bot: 请输入合约地址:

用户: 0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48

Bot: 请输入方法签名 (或选择常用方法):
     示例: totalSupply(), balanceOf(address), name()
     [totalSupply] [balanceOf] [name] [symbol] [decimals] [自定义]

用户: totalSupply

Bot: 自动获取 ABI...
     方法 ABI 已加载 ✓
     返回值类型: uint256

Bot: 请设置监控条件:
     [高于阈值] [低于阈值] [变化幅度] [等于] [不等于]

用户: 变化幅度

Bot: 请输入变化阈值 (单位: Wei):
     提示: 1,000,000 USDC = 1000000000000

用户: 1000000000000

Bot: 设置检查间隔 (秒，最小30秒):

用户: 300

Bot: ✅ 监控创建成功!

     监控名称: USDC Total Supply Monitor
     链: Ethereum
     合约: 0xA0b8...eb48 (USDC)
     方法: totalSupply()
     条件: 变化 >= 1,000,000 USDC
     检查间隔: 300秒

     监控已启动，当检测到变化时会立即通知您。
```

## 告警消息示例

```
🔔 合约状态告警

监控名称: USDC Total Supply Monitor
链: Ethereum
合约: 0xA0b8...eb48 (USDC)

方法: totalSupply()
返回值类型: uint256

变化:
  之前: 30,254,123,456,789
  现在: 30,255,678,901,234
  变化: +1,555,444,445 (+0.51%)

区块: #19234567
时间: 2026-03-02 14:35:22 UTC

🔗 [在 Etherscan 查看](https://etherscan.io/address/0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48)
```

## 获取方法 ABI

你可以通过以下方式获取方法的 ABI：

1. **从 Etherscan 复制**
   - 访问合约页面 → Contract → Read Contract
   - 找到目标方法，从源代码或验证的 ABI 中提取

2. **使用在线工具**
   - [Ethereum Signature Database](https://www.4byte.directory/)
   - [Etherscan API](https://etherscan.io/apis)

3. **手动编写**
```json
[{
  "constant": true,
  "inputs": [],
  "name": "methodName",
  "outputs": [{"name": "", "type": "uint256"}],
  "type": "function"
}]
```

## 注意事项

1. **方法必须是只读的** - 只能调用 `view` 或 `pure` 函数
2. **参数格式** - 必须使用 JSON 数组格式，如 `["0x123...", 42]`
3. **返回值类型** - 正确设置返回值类型以确保正确解析
4. **Gas 限制** - 避免调用计算量过大的方法
5. **检查间隔** - 根据实际需求设置合理的检查间隔

## 与传统余额监控的兼容性

为了向后兼容，传统的余额监控（使用 `token_address` 字段）仍然有效。

新的状态监控提供更强大和灵活的功能，建议使用新方式：

**传统方式**:
```json
{
  "monitor_type": "balance",
  "token_address": "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48",
  "balance_threshold": "1000000000000"
}
```

**新方式**:
```json
{
  "monitor_type": "state",
  "method_signature": "balanceOf(address)",
  "method_params": ["0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb"],
  "balance_threshold": "1000000000000"
}
```

新方式的优势：
- ✅ 支持更多方法（不限于 balanceOf）
- ✅ 更灵活的参数配置
- ✅ 更多的比较条件
- ✅ 更好的错误处理
