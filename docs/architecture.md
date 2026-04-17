# アーキテクチャ

## 概要

tool-checker は Claude Code の PreToolUse hook として動作するシングルバイナリ CLI。毎回のツール呼び出しでサブプロセスとして起動されるため、起動速度を最優先に設計している。

## データフロー

```mermaid
flowchart TD
    CC[Claude Code] -->|PreToolUse hook<br>subprocess| stdin["stdin<br>JSON"]
    stdin --> hook[hook<br>input]
    hook --> rules[rules<br>engine]
    rules --> action[action<br>executor]
    action --> stdout["stdout<br>JSON"]

    action -.->|command/ai| ai[ai<br>provider]
    stdout -.-> logger["logger<br>JSONL"]
```

1. Claude Code が stdin に hook input JSON を渡す
2. `hook` パッケージが JSON をパースして `Input` 構造体に変換
3. `rules` エンジンが YAML ルールを上から順に評価、最初にマッチしたルールを返す
4. `action` エグゼキュータがルールのアクションを実行 (allow/deny/ask/command/ai/pass)
5. 結果を hook output JSON として stdout に出力
6. `logger` が判定結果を JSONL で記録（オプション）

## パッケージ構成

```
main.go                      エントリーポイント、パイプライン統合
internal/
├── hook/                    Claude Code hook I/O
│   ├── input.go             stdin JSON → Input 構造体
│   └── output.go            Output 構造体 → stdout JSON
├── config/                  YAML 設定・バリデーション
│   └── config.go            Load() で regex コンパイル・Action 型変換まで完了
├── rules/                   ルールマッチング
│   └── engine.go            ValidatedRule ベースの評価エンジン
├── action/                  アクション実行
│   └── action.go            allow/deny/ask/command/ai の分岐
├── ai/                      AI 判定プロバイダー
│   ├── provider.go          Provider インターフェース、Registry、プロンプト構築
│   ├── anthropic.go         Anthropic API (公式 SDK)
│   ├── openai.go            OpenAI 互換 API (LM Studio, Groq 等)
│   └── claude_cli.go        claude CLI パイプ
├── logger/                  ログ記録
│   └── logger.go            JSONL ファイル出力
└── pathutil/                共通ユーティリティ
    └── pathutil.go          tilde 展開
```

## 設計判断

### 言語: Go

起動速度 (~0.4ms) と公式 Claude SDK の存在が決め手。毎回のツール呼び出しでプロセスが起動されるため、Python (~50-100ms) や Bun (~18ms) は不適。

### 設定とバリデーション

`config.Load()` が `ValidatedConfig` を返す。ロード時にすべての検証を完了:

- YAML パース → action 文字列を `Action` 型 (int enum) に変換
- 正規表現パターンをプリコンパイル（`ValidatedRule.ToolName`, `MatchField.Pattern`）
- provider 参照の存在チェック

> [!NOTE]
> 不正な regex や未定義の provider は `Load()` 時点でエラー。ランタイムでの検証遅延なし。

### ルールエンジン

- `rules.NewEngine()` はエラーを返さない（入力が検証済みのため）
- 評価時のアロケーションを最小化（構造体スライスでパターン管理）
- 先頭マッチ優先: ルール定義順序に意味がある

### ネストルール評価

親ルールの action 実行後、`rules` フィールドがあれば再帰的にネストルールを評価する:

1. 親ルールの action を実行 → `Result{Decision: "allow", ...}`
2. `FindNestedRule()` でネストルールを先頭から評価
   - `ActionMatch`: 親の decision に対する regex（nil = 任意）
   - `matchRule()`: tool_name + tool_input（`ToolName` nil = 任意）
3. マッチしたネストルールの action を実行 → 親の結果を上書き
4. ネストルール自身も `Rules` を持てるため、`evaluateNested()` が再帰

### AI プロバイダー

`Provider` インターフェースで抽象化し、`Registry` で管理。

```go
type Provider interface {
    Judge(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (*JudgmentResult, error)
    GenerateReason(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (string, error)
}
```

- `Judge`: ツール呼び出しの ALLOW/DENY を判定（`action: ai` 用）
- `GenerateReason`: 拒否理由テキストを生成（`reason_ai` 用）

各プロバイダは共通の `call` メソッドで API 呼び出しを共有し、プロンプトとレスポンス解析のみ異なる。

| type | 実装 | 用途 |
|------|------|------|
| `anthropic` | 公式 SDK | Anthropic API 直接呼び出し |
| `openai` | 公式 SDK + `base_url` | OpenAI / LM Studio / Groq 等互換 API |
| `claude_cli` | `claude -p` パイプ | API key 不要、既存認証利用 |

> [!NOTE]
> `Judge` は allow/deny のみ返す。レスポンス先頭行が `ALLOW` または `DENY` で始まるかを判定し、不明瞭な場合は deny にフォールバック。`GenerateReason` はレスポンス全体を理由テキストとして返す。

### Exit Code (Claude Code hook 仕様)

Claude Code は hook プロセスの exit code を以下のように解釈する:

| Code | Claude Code の動作 |
|------|-------------------|
| 0 | stdout JSON を解析し判定を適用 |
| 2 | ブロック。stderr を Claude に表示 |
| その他 | 非ブロック。続行 |

tool-checker の exit code:

- **exit 0**: 通常判定（allow/deny/ask の JSON を stdout に出力）
- **exit 1**: `action: pass` による委任、または初期化エラー（stderr にエラー出力）
  - `pass` の場合は stdout に何も出力しない → Claude Code の built-in 権限が適用される
