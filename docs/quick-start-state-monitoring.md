# 快速开始：合约状态监控

## 什么是合约状态监控？

合约状态监控允许你调用任意只读合约方法并监控其返回值的变化，远超传统余额监控的能力。

### 传统方式 vs 新方式

**传统余额监控**（仅限 balanceOf）:
```json
{
  "monitor_type": "balance",
  "token_address": "0xUSDC...",
  "balance_threshold": "1000000000000"
}
```

**新的状态监控**（支持任意方法）:
```json
{
  "monitor_type": "state",
  "method_signature": "totalSupply()",
  "method_abi": "[...]",
  "method_params": [],
  "return_type": "uint256",
  "threshold_condition": "change",
  "balance_threshold": "1000000000000"
}
```

## 5 分钟快速上手

### 示例 1: 监控 USDC 总供应量

**需求**: 当 USDC 总供应量变化超过 100 万时收到告警。

```bash
# 通过 Telegram Bot
/newmonitor
→ 状态监控
→ Ethereum
→ 合约地址: 0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48
→ 方法: totalSupply()
→ 条件: 变化 >= 1000000 USDC
→ 间隔: 300秒
```

**告警效果**:
```
🔔 USDC 总供应量变化

变化: +2,500,000 USDC (+0.008%)
之前: 30,254,123,456
现在: 30,256,623,456

区块: #19234567
时间: 2026-03-02 14:35:22 UTC
```

### 示例 2: 监控 DAO 提案状态

**需求**: 监控提案 #42，当状态变为"已执行"时通知。

```json
{
  "monitor_type": "state",
  "name": "Proposal #42 执行监控",
  "target_address": "0xc0Da02939E1441F497fd74F78cE7Decb17B66529",
  "method_signature": "state(uint256)",
  "method_params": [42],
  "return_type": "uint8",
  "threshold_condition": "equals",
  "expected_value": "4",
  "check_interval": 120
}
```

**状态值参考**:
- 0 = Pending
- 1 = Active
- 2 = Canceled
- 3 = Defeated
- 4 = Succeeded
- 5 = Queued
- 6 = Expired
- 7 = Executed

### 示例 3: 监控合约暂停状态

**需求**: 当合约暂停状态改变时立即通知。

```json
{
  "monitor_type": "state",
  "method_signature": "paused()",
  "return_type": "bool",
  "threshold_condition": "not_equals"
}
```

### 示例 4: 监控 NFT 所有权

**需求**: 监控 CryptoPunk #1234 的所有权转移。

```json
{
  "monitor_type": "state",
  "target_address": "0xb47e3cd837dDF8e4c57F05d70Ab865de6e193BBB",
  "method_signature": "ownerOf(uint256)",
  "method_params": [1234],
  "return_type": "address",
  "threshold_condition": "not_equals"
}
```

## 支持的方法类型

### ✅ 可以监控
- `view` 函数 - 只读，不修改状态
- `pure` 函数 - 纯计算，不读取状态
- 任何返回值的 external/public constant 函数

### ❌ 不可监控
- 修改状态的函数 (`payable`, 普通函数)
- 需要 gas 的操作
- 私有或内部函数

## 常用方法签名

### ERC20 代币
```
totalSupply() → uint256
balanceOf(address) → uint256
name() → string
symbol() → string
decimals() → uint8
allowance(address,address) → uint256
```

### DAO/治理
```
state(uint256) → uint8
getVotes(address) → uint256
proposalDeadline(uint256) → uint256
quorum(uint256) → uint256
```

### NFT (ERC721)
```
ownerOf(uint256) → address
balanceOf(address) → uint256
tokenURI(uint256) → string
getApproved(uint256) → address
```

### Uniswap V3 Pool
```
slot0() → (uint160,int24,uint16,uint16,uint16,uint8,bool)
liquidity() → uint128
token0() → address
token1() → address
fee() → uint24
```

### 常见管理函数
```
owner() → address
paused() → bool
implementation() → address  (代理合约)
admin() → address
```

## 获取方法 ABI

### 方法 1: 从 Etherscan 获取

1. 访问合约页面
2. 点击 "Contract" → "Code"
3. 向下滚动到 "Contract ABI"
4. 搜索你需要的方法名
5. 复制该方法的 ABI JSON

### 方法 2: 手动构建

最小 ABI 格式:
```json
[{
  "constant": true,
  "inputs": [
    {"name": "paramName", "type": "paramType"}
  ],
  "name": "methodName",
  "outputs": [
    {"name": "", "type": "returnType"}
  ],
  "type": "function"
}]
```

示例 - `balanceOf(address)`:
```json
[{
  "constant": true,
  "inputs": [{"name": "account", "type": "address"}],
  "name": "balanceOf",
  "outputs": [{"name": "", "type": "uint256"}],
  "type": "function"
}]
```

### 方法 3: 使用 Bot 自动获取（推荐）

Bot 可以自动从 Etherscan 获取 ABI:
```
/newmonitor
→ 输入合约地址
→ Bot: 正在从 Etherscan 获取 ABI...
→ Bot: 请选择方法: [totalSupply] [balanceOf] [name] ...
```

## 比较条件详解

| 条件 | 说明 | 适用类型 | 示例 |
|------|------|----------|------|
| `above` | 当前值 > 阈值 | 数值 | 余额 > 100 ETH |
| `below` | 当前值 < 阈值 | 数值 | 投票数 < 门槛 |
| `change` | 变化量 >= 阈值 | 数值 | 供应量变化 >= 100万 |
| `equals` | 当前值 == 期望值 | 所有 | 状态 == 已执行 |
| `not_equals` | 当前值 != 上次值 | 所有 | 所有者改变 |
| `contains` | 字符串包含子串 | 字符串 | 名称包含"Hack" |

## 最佳实践

### 1. 合理设置检查间隔
```
实时监控 (重要事件):  30-60 秒
常规监控:            300-600 秒
低频监控:            3600 秒 (1小时)
```

### 2. 使用描述性名称
```
❌ "Monitor 1"
✅ "USDC Total Supply - Alert on 1M change"
```

### 3. 设置合理的阈值
```
# 对于代币供应量，考虑正常波动
threshold = daily_volume * 0.1  # 日成交量的 10%

# 对于治理投票，考虑提案规模
threshold = total_supply * 0.01  # 总供应量的 1%
```

### 4. 组合使用多个监控
```
# 全面监控一个 DAO
1. 提案状态监控 (state)
2. 投票权变化监控 (getVotes)
3. 金库余额监控 (balanceOf)
4. 合约所有权监控 (owner)
```

## 故障排查

### 问题: "方法调用失败"
```
原因:
- 方法签名错误
- 参数类型不匹配
- 合约不存在该方法

解决:
1. 检查方法签名格式: "methodName(type1,type2)"
2. 确认 ABI 正确
3. 在 Etherscan 上验证方法存在
```

### 问题: "返回值解析错误"
```
原因:
- return_type 设置错误
- ABI 与实际不符

解决:
1. 检查 return_type 是否正确
2. 多返回值使用 "tuple"
3. 从 Etherscan 重新获取 ABI
```

### 问题: "未收到告警"
```
原因:
- 阈值设置过高
- 检查间隔过长
- 条件选择不当

解决:
1. 降低阈值或改变条件
2. 缩短检查间隔
3. 使用 "not_equals" 检测任何变化
```

## 进阶用法

### 监控复杂返回值 (Tuple)

Uniswap V3 的 `slot0()` 返回多个值:
```json
{
  "method_signature": "slot0()",
  "return_type": "tuple",
  "threshold_condition": "not_equals"
}
```

返回值会被格式化为:
```
{
  sqrtPriceX96: 123456789,
  tick: -12345,
  observationIndex: 42,
  ...
}
```

### 链式监控策略

设置多级告警:
```
1. 变化 >= 100万 → 普通告警
2. 变化 >= 1000万 → 紧急告警
3. 变化 >= 1亿 → 严重告警
```

### 时间敏感监控

对于时间相关的方法:
```json
{
  "method_signature": "proposalDeadline(uint256)",
  "method_params": [42],
  "return_type": "uint256",
  "threshold_condition": "below",
  "balance_threshold": "1710000000"  // Unix timestamp
}
```

## 更多资源

- [完整示例列表](./state-monitoring-examples.md)
- [方法 ABI 参考](./method-abi-reference.md)
- [Telegram Bot 命令](../README.md#telegram-bot-命令)
- [故障排查指南](./troubleshooting.md)

---

**提示**: 从简单开始！先监控 `totalSupply()` 或 `paused()`，熟悉后再尝试复杂方法。
