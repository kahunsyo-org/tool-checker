# command アクションの作業ディレクトリ

## 概要

`action: command` で実行されるシェルコマンドの作業ディレクトリ (cwd) は、**Claude Code の現在の cwd と一致する**。

## 挙動

| Claude Code の cwd | command の cwd |
|---|---|
| `/path/to/project` (プロジェクトルート) | `/path/to/project` |
| `/path/to/project/docs` (`cd docs` 後) | `/path/to/project/docs` |

## 注意点

PreToolUse hook はツール実行**前**に発火する。そのため、Bash ツールの引数に `cd /somewhere && ...` が含まれていても、command アクションの cwd には反映されない（移動前の cwd で実行される）。

### 例

Claude Code の cwd が `/path/to/project` の状態で以下を実行した場合:

```bash
cd /Users/someone && echo pwd test
```

- Bash ツールの引数: `cd /Users/someone && echo pwd test`
- **command アクションの cwd**: `/path/to/project` (移動前)
