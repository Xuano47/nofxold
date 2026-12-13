---
name: crypto-trade
description: 加密货币合约交易执行助手（带硬风控底线，支持 Binance / OKX / Gate）。当用户要求查询合约持仓/账户余额、开多/开空、平仓或移动止损止盈时触发；任何真实下单前强制执行 dry-run 预演并等待用户明确确认。
---

# crypto-trade — 带代码级硬风控的合约执行助手

本 Skill 封装了从 Bunny-Trade 提取的静态可执行文件 `bin/bunny-trade-*`，直接复用官方认证的 Binance / OKX / Gate 合约执行器，并在 Go 二进制层焊死了以下**不可绕过的安全机制**：

1. **强制用户确认风控文件 (`risk.json`)**：没有经过用户确认的 `risk.json`，二进制直接拒绝执行任何下单；
2. **开仓强制必带止损 (`--sl`)**：无止损或止损方向反了直接拒单；
3. **挂止损失败自动应急市价平仓**：开仓成交后若止损挂单重试 3 次仍失败，代码层自动触发全平 + 撤单，绝不让仓位裸奔；
4. **移动止损只紧不松**：默认禁止把长单止损往下挪、短单止损往上挪；
5. **默认 Dry-Run，必须显式 `--confirm`**：不传 `--confirm` 绝不触发任何写操作。

---

## 1. 按当前系统选择二进制

`bin/` 目录下已预编译好三大平台静态二进制：

| 操作系统 / 架构 | 可执行文件路径 |
|---|---|
| **Windows (x64)** | `<SKILL_DIR>\bin\bunny-trade-windows-amd64.exe` |
| **macOS (Apple Silicon)** | `<SKILL_DIR>/bin/bunny-trade-darwin-arm64` |
| **Linux (ARM64 / 当前服务器)** | `<SKILL_DIR>/bin/bunny-trade-linux-arm64` |

> macOS / Linux 若从压缩包解压后报无执行权限，先执行一次 `chmod +x <BIN>`。

### API Key 配置（强烈建议绑定 IP 白名单 + 严禁勾选提币权限）

二进制自动从**当前交易工作目录 `./.env`** 读取密钥（加载优先级：进程环境变量 > `--env` / `BUNNY_ENV_FILE` > `./.env`）。可直接复制本 Skill 目录下的 `.env.example` 到交易文件夹并重命名为 `.env` 填写（切勿把真实密钥留在 Skill 目录内）：

```env
# 按实际使用的交易所选填其一
BINANCE_API_KEY=
BINANCE_SECRET_KEY=

# OKX_API_KEY=
# OKX_SECRET_KEY=
# OKX_PASSPHRASE=

# GATE_API_KEY=
# GATE_SECRET_KEY=
```

> **安全铁律：`.env` 仅由用户手动创建和维护，严禁 AI 读取、修改或打印 `.env` 文件内容。** 若报错提示缺少 Key，只提示用户自行检查 `.env`。

---

## 2. 首次使用铁律：先问用户拍板风控参数，再生成 `risk.json`

默认风控文件路径为当前工作目录 `./risk.json`（可用环境变量 `BUNNY_RISK_FILE` 或 `--risk` 覆盖；支持配合 `--env` 指定 `.env` 路径）。

如果发现用户尚未配置 `risk.json`（执行 `account` 时会提示 missing），**AI 绝对不能替用户擅自填默认值！必须先问清楚以下每一项并等用户拍板**：

1. **交易所**：`binance` / `okx` / `gate`
2. **保证金模式**：全仓（`cross`）还是逐仓（`isolated`）
3. **最大允许杠杆 (`--max-leverage`)**：例如 `5`
4. **单笔名义仓位上限 (`--max-usd`)**：例如 `500` USDT
5. **单笔止损最大亏损 (`--max-risk-usd`)**：例如 `20` USDT
6. **最大同时持仓数 (`--max-positions`)**：例如 `3`
7. **币种白名单 (`--allowed-symbols`)**：是否限制只做指定币种（如 `BTCUSDT,ETHUSDT,SOLUSDT`），或留空不限

用户确认后，执行 `init-risk` 落地配置，并提醒用户可将文件设为只读防止意外篡改：

```bash
<BIN> init-risk \
  --exchange binance \
  --cross=true \
  --max-leverage 5 \
  --min-usd 12 \
  --max-usd 500 \
  --max-risk-usd 20 \
  --max-positions 3
```

---

## 3. 交易执行两步铁律（严禁跳过）

**任何会改变账户状态的操作（`open` / `close` / `update-sl`），AI 必须严格执行以下两步：**

1. **第一步：先跑不带 `--confirm` 的 Dry-Run 预演**，用真实市价、真实持仓和 `risk.json` 校验通过，向用户展示完整的确认卡片（标的、方向、名义金额、数量、保证金、杠杆、止损价、止盈价、最大亏损 USDT、盈亏比）；
2. **第二步：等待用户明确回复“确认 / 下单 / 执行”后，再原样带上 `--confirm` 实盘提交**；若用户未明确同意，严禁自带 `--confirm`。

### 常用命令

```bash
# 查看余额、当前持仓与止损止盈挂单状态（纯只读）
<BIN> account

# 开仓预演（按亏损额度自动以损定仓，推荐）
<BIN> open --symbol BTCUSDT --side short --risk-usd 15 --leverage 5 --sl 48750 --tp 46200

# 或按固定名义金额开仓预演
<BIN> open --symbol ETHUSDT --side long --usd 300 --leverage 3 --sl 2980 --tp 3180

# 用户确认后实盘执行
<BIN> open --symbol BTCUSDT --side short --risk-usd 15 --leverage 5 --sl 48750 --tp 46200 --confirm

# 移动止损 / 止盈（默认只紧不松；先预演，确认后再加 --confirm）
# 注意：严禁 AI 擅自传 --allow-widen，仅在用户明确要求放宽止损时才允许使用
<BIN> update-sl --symbol BTCUSDT --sl 47900 --tp 45500
<BIN> update-sl --symbol BTCUSDT --sl 47900 --tp 45500 --confirm

# 平仓（--qty 单位为标的代币枚数，不是 USDT；不传 --qty 默认全平；先预演，确认后再加 --confirm）
<BIN> close --symbol BTCUSDT
<BIN> close --symbol BTCUSDT --confirm
```

> 建议与只读行情 Skill **`crypto-market`** 配合：先用 `crypto-market` 看盘给建议 → 用户决定出手后用 `crypto-trade` 跑 Dry-Run 校验 → 用户拍板再 `--confirm`。
