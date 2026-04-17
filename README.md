# tool-checker

Claude Code の [preToolUse hook](https://docs.anthropic.com/en/docs/claude-code/hooks) 向けの、YAMLルールベースのツール呼び出し検証CLI。

## インストール

```bash
go install github.com/kahunsyo-org/tool-checker@latest
```

またはソースからビルド:

```bash
task build
```

## 使い方

### 1. 設定ファイルを作成

```yaml
default_action: ask   # ルール未マッチ時のデフォルト (allow|deny|ask)
default_timeout: 10   # command/ai アクションのデフォルトタイムアウト（秒）

rules:
  - name: "allow safe reads"
    match:
      tool_name: "^(Read|Glob|Grep)$"
    action: allow

  - name: "block destructive bash"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "rm\\s+-rf|drop\\s+table|shutdown"
    action: deny
    reason: "Destructive command blocked"

  - name: "allow safe bash"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^(ls|pwd|echo|cat|head|tail|wc|date|whoami)"
    action: allow
```

### 2. Claude Code の settings.json に hook を登録

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "command",
            "command": "tool-checker --config ~/.tool-checker.yaml"
          }
        ]
      }
    ]
  }
}
```

### 3. 設定ファイルの探索順

`--config` を省略した場合、以下の順で探索:

1. `.tool-checker.yaml` (カレントディレクトリ)
2. `~/.tool-checker.yaml`
3. `~/.config/tool-checker/config.yaml`

## 設定リファレンス

### アクション

| アクション | 動作 |
|-----------|------|
| `allow` | ツール実行を許可 |
| `deny` | ツール実行を拒否 |
| `ask` | ユーザーに確認を求める |
| `command` | 外部コマンドで判定（exit 0 = allow） |
| `ai` | AIプロバイダーで判定 |
| `pass` | Claude Code の権限管理に委任（hook 介入なし） |

> [!NOTE]
> `pass` は tool-checker が exit 1 で終了し、Claude Code の built-in 権限システムがそのまま適用される。ユーザーが以前許可したコマンドは再度確認されない。

### ルールマッチング

- `tool_name`: ツール名に対する正規表現
- `tool_input.<field>`: tool_input の各フィールドに対する正規表現
- ルールは上から順に評価、**最初にマッチしたルールを適用**

### ネストルール

ルールに `rules` フィールドを追加すると、親ルールの action 実行後にサブルールで結果を上書きできる。

```yaml
rules:
  - name: "allow go"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^go\\s"
    action: allow
    rules:
      - name: "deny go install"
        match:
          tool_input:
            command: "^go\\s+install\\s"
          action: "^allow$"       # 親の decision が allow の場合のみマッチ
        action: deny              # このルールの action（親を上書き）
        reason: "go install is not allowed"
```

**フロー:**
1. 親ルールがマッチ → 親 action 実行（例: `allow`）
2. ネストルールを上から順に評価（first match wins）
3. マッチすれば結果を上書き、なければ親の結果をそのまま使用

**match フィールド（ネストルール内）:**

| フィールド | 説明 | 省略時 |
|-----------|------|--------|
| `tool_name` | ツール名の正規表現 | 常にマッチ |
| `tool_input.<field>` | tool_input フィールドの正規表現 | 常にマッチ |
| `action` | 親の decision に対する正規表現 | 常にマッチ |

> [!NOTE]
> ネストは再帰的に記述可能（深度無制限）。ログの `rule_name` は `"parent > child > grandchild"` 形式で記録される。

### 外部コマンド連携

```yaml
rules:
  - name: "validate writes"
    match:
      tool_name: "^(Write|Edit)$"
    action: command
    command: "/usr/local/bin/validate-write.sh"
    timeout: 10  # 秒（省略時は default_timeout → 10）
    retries: 2   # 失敗時のリトライ回数（省略時は ai.retries、デフォルト0）
```

コマンドには環境変数 `TOOL_NAME` と `TOOL_INPUT` (JSON) が渡される。

### AI生成 reason

`deny` ルールに `reason_ai` を追加すると、拒否理由を AI で動的生成できる。失敗時は `reason` にフォールバック。

```yaml
rules:
  - name: "block find"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^find\\s"
    action: deny
    reason: "Use Glob tool"          # AI失敗時のfallback
    reason_ai:
      prompt: "なぜこのコマンドが禁止か、代替手段を説明して"
      provider: lmstudio             # 省略時は default_provider
      model: ""                      # 省略時はプロバイダーのデフォルト
      max_tokens: 256                # 省略時は ai.max_tokens → 256
```

> [!NOTE]
> `reason_ai` は `deny` アクション専用。`allow` / `ask` では使用不可。
> timeout はルールの `timeout` を使用。リトライなし（deny 判定は確定済みのため）。

### AI判定

```yaml
rules:
  - name: "AI check for MCP tools"
    match:
      tool_name: "^mcp__.*"
    action: ai
    ai:
      provider: anthropic  # providers内のキー名
      prompt: "このMCPツール呼び出しは安全ですか？"
      model: "claude-haiku-4-5-20251001"  # 省略時はプロバイダーのデフォルト
      max_tokens: 1024     # 省略時は ai.max_tokens → 256
      retries: 3           # 省略時は ai.retries、デフォルト0
    timeout: 30            # 省略時は default_timeout → 10

ai:
  default_provider: anthropic
  max_tokens: 256          # AI判定のデフォルトトークン上限（省略時256）
  retries: 2               # command/ai のデフォルトリトライ回数（省略時0）
  providers:
    anthropic:
      type: anthropic
      api_key_env: ANTHROPIC_API_KEY
      model: "claude-haiku-4-5-20251001"
    lmstudio:
      type: openai
      base_url: "http://192.168.10.35:12345/v1"
      api_key_env: ""
      model: "GPT-OSS 20B"
    claude_cli:
      type: claude_cli
```

> [!NOTE]
> `type: openai` は OpenAI 互換 API (LM Studio, Groq 等) に対応。`base_url` でエンドポイントを指定。

> [!NOTE]
> `type: claude_cli` は `claude -p` にパイプする方式。API key 不要だが低速。

### ログ

```yaml
log:
  enabled: true
  path: "~/.tool-checker/logs/tool-checker.jsonl"
  format: jsonl
```

単一の JSONL ファイルに追記。各エントリのフィールド:

| フィールド | 内容 |
|-----------|------|
| `timestamp` | JST (RFC3339) |
| `session_id` | Claude Code セッション ID |
| `tool_name` | ツール名 |
| `tool_input` | ツール入力 |
| `decision` | 判定結果 (allow/deny/ask/pass) |
| `reason` | 判定理由 |
| `rule_name` | マッチしたルール名 |
| `duration_ms` | アクション実行時間 (ms) |
| `retries` | リトライ回数 |
| `command` | 実行コマンド (command アクション時) |
| `ai_model` | AI モデル名 (ai アクション時) |

## 開発

```bash
task test    # テスト実行
task vet     # 静的解析
task build   # ビルド
task all     # vet + test + build
```

### パイプテスト

hook 入力の JSON を直接パイプして動作確認できる。

```bash
task build

echo '{"tool_name":"Bash","tool_input":{"command":"ls -la"}}' \
  | ./tool-checker --config .tool-checker.yaml
```

AI 判定のテスト:

```bash
echo '{"tool_name":"Bash","tool_input":{"command":"curl example.com"}}' \
  | ./tool-checker --config .tool-checker.yaml
```

> [!NOTE]
> `tool_use_id` や `session_id` は省略可能。最小限の JSON でテストできる。

### Claude Code 実環境テスト (Tier 4)

Claude CLI を使った実環境スモークテスト。API コストが発生する。

```bash
TOOL_CHECKER_TIER4=1 go test -run TestTier4 -timeout 120s .
```

> [!NOTE]
> LLM 応答が非決定的なため CI には不向き。手動実行を想定。
