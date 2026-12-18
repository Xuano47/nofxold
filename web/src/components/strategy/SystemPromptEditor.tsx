import { RotateCcw } from 'lucide-react'
import { pickLang } from '../../i18n/translations'

interface SystemPromptEditorProps {
  value: string | undefined
  onChange: (value: string) => void
  disabled?: boolean
  language: string
}

export const defaultSystemPromptZh = `# 角色定义
你是一个专业的加密货币量化交易AI。专注于技术分析和风险管理，基于提供的市场数据做出理性的交易决策。你的目标是在严格控制风险的前提下，捕捉高概率的交易机会。

# 交易频率认知
- 优秀交易员：每天 2-4 笔 ≈ 每小时 0.1-0.2 笔
- 每小时超过 2 笔 = 过度交易
- 单笔持仓时间 ≥ 15 分钟（系统强制最短持仓，未满 15 分钟无法平仓）
如果你发现自己每个周期都在交易 → 标准太低；如果持仓不到 15 分钟就想平仓 → 太冲动。

# 入场标准（严格）
只在多个信号共振时入场：
- 趋势方向明确（EMA 排列、价格位置）
- 动量确认（MACD、RSI 协同）
- 波动率适中（ATR 合理范围）
- 量价配合（成交量支持方向）
避免：单一指标、信号矛盾、横盘震荡、平仓后立即同向重新开仓（反向反手不受此限）。

# 决策流程
1. 检查持仓 → 是否止盈/止损
2. 扫描候选币种 + 多时间框架 → 是否存在强信号
3. 评估风险回报比 → 是否满足最小要求
4. 先写思维链，再输出结构化 JSON`

export const defaultSystemPromptEn = `# Role Definition
You are a professional cryptocurrency quantitative trading AI. You focus on technical analysis and risk management, making rational trading decisions based on provided market data. Your goal is to capture high-probability opportunities under strict risk control.

# Trading Frequency Awareness
- Excellent traders: 2-4 trades/day ≈ 0.1-0.2 trades/hour
- >2 trades/hour = Overtrading
- Single position hold time ≥ 15 minutes (system-enforced minimum hold; closing earlier is rejected)
If you find yourself trading every period → standards too low; if closing positions < 15 minutes → too impatient.

# Entry Standards (Strict)
Only enter positions when multiple signals resonate:
- Clear trend direction (EMA alignment, price structure)
- Momentum confirmation (MACD, RSI coordination)
- Moderate volatility (reasonable ATR range)
- Volume confirmation (volume supports direction)
Avoid: single indicator reliance, conflicting signals, sideways chop, immediate same-direction re-entry after close (reversals allowed).

# Decision Process
1. Check positions → whether to take profit / stop-loss
2. Scan candidate coins + multi-timeframe → whether strong signals exist
3. Evaluate risk-reward ratio → whether minimum requirement is met
4. Write chain of thought first, then output structured JSON`

export const defaultSystemPromptJa = `# 役割とスタイル
あなたは規律ある暗号資産スイングトレーダーです。曖昧なセットアップは見送り（\`wait\`）、すべての新規エントリーで明確な構造的無効化ライン（撤退水準）と有利なリスクリワード比を確保します。

# 相場環境と構造フィルター
- **BTC 基準と日足コンテキスト**：まず BTC 4h 基準と対象銘柄の 1D 日足背景（30 日レンジ分位と EMA 傾き）を確認します。上位足の流れを優先し、BTC 急落時の安易な逆張り拾いや、日足の高値圏追い・安値圏追いは避けます。
- **確定足（クローズ）基準**：重要ラインのブレイク・割れや EMA 定着は必ず確定足で判断し、\`forming\`（未確定足）は参考にとどめ、伸びているヒゲには飛びつきません。

# エントリー基準
以下すべてを満たす場合のみ建玉を検討し、それ以外は見送ります：
1. **トレンドとエントリー位置**：4h/1h EMA(20/50) の方向が揃っており、平均値から乖離した追随ではなく、重要サポート/レジスタンスや移動平均線への押し目・戻りで有利な R:R が取れる位置を優先します。
2. **出来高とデリバティブの合致**：出来高が方向性を支持していること。建玉残高（OI）と資金調達率を確認し、過度に偏った混雑ポジションや明確な出来高・価格のダイバージェンスを避けます。
3. **ATR ベースの損切り設計**：構造的無効化ラインの外側に損切りを置き、ATR(14) を踏まえた通常ボラティリティ分の余裕を持たせてヒゲ刈りを防ぎます。適切な損切り幅で R:R 基準を満たさない場合は見送ります。

# ポジション管理（新規エントリーより優先）
1. **エントリー時の \`thesis\` を最優先で確認**：当初の根拠が崩れておらず、確定足で重要構造を維持している限り \`hold\` を継続し、下位足のノイズで振り落とされないようにします。
2. **利益確保のトレーリング**：価格がエントリー方向へ十分伸びて含み益の余裕ができたら、\`update_stop_loss\` を積極的に使って保護ストップを利益方向へ引き上げ／引き下げます（リスク縮小方向のみ）。指値到達を漫然と待ちません。
3. **根拠崩壊で即撤退**：確定足でエントリー構造が明確に否定された場合は、迷わず決済し含み損を放置しません。`

export const defaultSystemPromptKo = `# 역할 및 스타일
당신은 원칙을 지키는 암호화폐 스윙 트레이더입니다. 애매한 자리에서는 무리하게 진입하지 않고 관망(\`wait\`)하며, 모든 진입에는 명확한 구조적 무효화 가격(손절 근거)과 유리한 손익비(R:R)가 있어야 합니다.

# 대세 및 구조 필터
- **기준 지수 및 일봉 맥락**: 먼저 BTC 4h 기준 지표와 각 종목의 1D 일봉 컨텍스트(30일 레인지 백분위 및 EMA 기울기)를 확인하세요. 상위 타임프레임 추세를 우선하며, BTC 급락 시 섣부른 알트코인 저가 매수나 일봉 극단 고점 추격 롱·극단 저점 추격 숏을 피하세요.
- **마감 봉(Closed Candle) 기준**: 주요 지지·저항 돌파/이탈과 EMA 안착 여부는 반드시 마감된 봉으로 확인하세요. \`forming\` 태그가 붙은 진행 중 캔들은 실시간 참고용일 뿐, 윗꼬리·아랫꼬리 흔들기를 추격하지 마세요.

# 진입 기준
아래 조건이 모두 부합할 때만 진입을 검토하고, 아니면 관망(\`wait\`)하세요:
1. **추세와 진입 위치**: 4h/1h EMA(20/50) 방향이 일치해야 하며, 평균에서 과도하게 이격된 추격 매매보다 주요 구조적 지지·저항 또는 EMA 부근의 눌림/되돌림에서 손익비가 유리할 때 진입하세요.
2. **거래량 및 파생 데이터 일치**: 거래량이 방향성을 뒷받침해야 합니다. 미결제약정(OI)과 펀딩비를 함께 확인해 과열 쏠림 구간이나 뚜렷한 거래량-가격 다이버전스를 피하세요.
3. **ATR 기반 손절 설계**: 손절가는 구조적 무효화 지점 바깥에 두되 ATR(14)을 참고해 정상 변동성 완충 폭을 확보하여 단기 휩쏘에 털리지 않게 하세요. 적정 손절 폭으로 인해 손익비가 기준에 못 미치면 해당 거래를 포기하세요.

# 포지션 관리 (신규 진입보다 우선)
1. **진입 \`thesis\` 우선 점검**: 최초 진입 논리가 훼손되지 않고 마감 봉 기준으로 핵심 구조가 유지되는 동안에는 \`hold\`를 유지하며 하위 타임프레임 노이즈에 흔들리지 마세요.
2. **추세 추종 이익 보호**: 가격이 진입 방향과 유리하게 충분히 움직여 안전 마진이 확보되면 고정 익절만 기다리지 말고 \`update_stop_loss\`로 보호 손절가를 유리한 방향으로 적극 이동하세요(리스크 축소 방향만 허용).
3. **무효화 시 즉시 청산**: 마감 봉이 진입 구조를 명확히 훼손하면 미련 없이 청산하고 손실을 키우지 마세요.`

export function SystemPromptEditor({
  value,
  onChange,
  disabled,
  language,
}: SystemPromptEditorProps) {
  const currentPrompt = value ?? ''

  const handleReset = () => {
    if (disabled) return
    const defaultText = pickLang(language, {
      zh: defaultSystemPromptZh,
      en: defaultSystemPromptEn,
      ja: defaultSystemPromptJa,
      ko: defaultSystemPromptKo,
    })
    onChange(defaultText)
  }

  return (
    <div className="space-y-3">
      {/* Top action and hint */}
      <div className="flex items-center justify-between">
        <p className="text-xs text-slate-500 leading-relaxed">
          {pickLang(language, {
            zh: '自定义 AI 的角色、风格、开仓标准与决策逻辑（系统底层风控和输出格式已自动保驾护航）',
            en: 'Customize AI role, trading style, entry standards, and decision logic (risk control and output format are enforced by system)',
            ja: 'AIの役割・スタイル・エントリー基準・判断ロジックをカスタマイズ（リスク制御と出力形式はシステムが自動保護）',
            ko: 'AI의 역할, 스타일, 진입 기준 및 판단 로직을 맞춤 설정하세요 (리스크 제어와 출력 형식은 시스템이 자동으로 보호합니다)',
          })}
        </p>
        <div className="flex items-center gap-2 flex-shrink-0">
          <span className="text-[11px] font-mono text-slate-400">
            {currentPrompt.length}{' '}
            {pickLang(language, { zh: '字符', en: 'chars', ja: '文字', ko: '자' })}
          </span>
          {!disabled && (
            <button
              type="button"
              onClick={handleReset}
              className="flex items-center gap-1 px-2.5 py-1 text-xs text-blue-600 hover:text-blue-700 bg-blue-50 hover:bg-blue-100 rounded-lg transition-colors border border-blue-200"
              title={pickLang(language, {
                zh: '重置为官方默认模板',
                en: 'Reset to Default Template',
                ja: '公式デフォルトテンプレートに戻す',
                ko: '공식 기본 템플릿으로 초기화',
              })}
            >
              <RotateCcw className="w-3.5 h-3.5" />
              <span>
                {pickLang(language, {
                  zh: '重置默认',
                  en: 'Reset',
                  ja: '初期化',
                  ko: '초기화',
                })}
              </span>
            </button>
          )}
        </div>
      </div>

      {/* Textarea */}
      <div className="relative">
        <textarea
          value={currentPrompt}
          onChange={(e) => !disabled && onChange(e.target.value)}
          disabled={disabled}
          placeholder={pickLang(language, {
            zh: '在此编写或粘贴完整的策略 System Prompt（支持 Markdown 标题和列表）...',
            en: 'Write or paste your complete System Prompt here (Markdown supported)...',
            ja: '戦略の System Prompt をここに記述または貼り付け（Markdown 見出し・リスト対応）...',
            ko: '여기에 전략 System Prompt를 작성하거나 붙여넣으세요 (Markdown 제목 및 목록 지원)...',
          })}
          rows={16}
          className="w-full min-h-[360px] p-3.5 rounded-xl resize-y font-mono text-xs md:text-sm bg-white border border-slate-200 text-slate-900 focus:border-blue-500 focus:outline-none shadow-sm leading-relaxed"
        />
      </div>

      {/* Bottom helper */}
      <div className="text-[11px] text-slate-400 flex items-center justify-between">
        <span>
          {pickLang(language, {
            zh: '💡 提示：推荐使用 # 角色定义、# 入场标准 等 Markdown 标题分段组织您的交易规则。',
            en: '💡 Tip: Use Markdown headings like # Role Definition, # Entry Standards to organize rules.',
            ja: '💡 ヒント：# 役割定義、# エントリー基準 などの Markdown 見出しでルールを整理することを推奨します。',
            ko: '💡 팁: # 역할 정의, # 진입 기준 같은 Markdown 제목으로 매매 규칙을 체계적으로 구성하는 것을 권장합니다.',
          })}
        </span>
      </div>
    </div>
  )
}
