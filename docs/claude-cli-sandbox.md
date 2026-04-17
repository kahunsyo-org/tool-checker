# Claude CLI サンドボックス

## 目的

1. **セキュリティ**: 不要なファイル編集・コマンド実行・ウェブアクセスを防止
2. **パフォーマンス**: MCP サーバー・プラグインの初期化をスキップし、応答速度を向上
3. **安定性**: hook の再帰呼び出し防止（tool-checker → claude → ツール使用 → hook 再発火 → 無限再帰）

## 解決策

`claude -p` 起動時に以下のフラグでサンドボックス化する:

```bash
claude -p \
  --tools "" \
  --setting-sources "" \
  --settings '{"hooks":{"PreToolUse":[{"matcher":"","hooks":[{"type":"command","command":"echo Tool use is not permitted >&2; exit 2"}]}]}}' \
  --permission-mode dontAsk \
  --disable-slash-commands
```

## フラグの役割

| フラグ | 効果 |
|--------|------|
| `--tools ""` | 全ツールを無効化。セキュリティ + パフォーマンス |
| `--setting-sources ""` | user/project/local の設定を読み込まない。MCP・プラグインの初期化をスキップ |
| `--settings '{...}'` | インライン設定。フェイルセーフとして全ツールを exit 2 でブロックする hook を定義 |
| `--permission-mode dontAsk` | 権限確認プロンプトを抑制 |
| `--disable-slash-commands` | スラッシュコマンドを無効化 |

## 防御の多層構造

```
Layer 1: --tools ""           → ツール自体が存在しない
Layer 2: --settings hooks     → 万が一ツールが呼ばれても exit 2 でブロック
Layer 3: --setting-sources "" → 既存設定の hooks/MCP/プラグインを排除
```

> [!NOTE]
> `--tools ""` がある限り hook は発火しない（ツール呼び出しが起きないため）。インライン hooks はフェイルセーフとして機能する。

## 残存する項目

`--tools ""` + `--setting-sources ""` でも以下はビルトインとして残る:

- **skills**: 6個（update-config, debug, simplify 等）
- **agents**: 5個（general-purpose, Explore, Plan 等）

これらはツールが空のため実行手段がなく、実害はない。

## 検証方法

```bash
# hook が発火しないことを確認
claude -p "Run: echo test" \
  --tools "" \
  --setting-sources "" \
  --settings '{"hooks":{"PreToolUse":[{"matcher":"","hooks":[{"type":"command","command":"touch /tmp/hook-fired; exit 2"}]}]}}' \
  --permission-mode dontAsk \
  --disable-slash-commands \
  --output-format stream-json \
  --verbose
# → tools: [], num_turns: 1, /tmp/hook-fired は作成されない
```
