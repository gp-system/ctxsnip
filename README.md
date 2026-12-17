# CtxSnip

Local context optimization for coding agents. CtxSnip combines CodeGraph searches, output filtering and SQLite notes without an additional model.

## Install

```sh
gh repo clone gp-system/ctxsnip
cd ctxsnip
sh install.sh
```

Requires Linux x86-64 with Go 1.24+, GCC, SQLite development headers, Git and Python 3.12+. Add ~/.local/bin to PATH. Installation downloads CodeGraph 1.6.7 from npm if absent and uses Go's module cache. Restart Codex to load the MCP server and global instructions. No additional model is required. Claude Code users can optionally run `claude mcp add --scope user codegraph -- codegraph serve --mcp` and reuse the CLI.

## Usage

From a trusted Git repository run `ctxsnip init` once. Run `ctxsnip status` or `ctxsnip doctor` for index health. Commands use the Git root for indexing and the caller's directory for wrapped commands.

- `ctxsnip context ValidateRequest` syncs the graph and Go history. Optional flags before the query are `--debug`, `--feature`, `--architecture`. Approximate budgets of 800/2000/4000/8000 tokens use three characters per token plus matching notes. Prefer symbol names.
- `ctxsnip memory add 'service.go#ValidateRequest' 'decision or test'` records a note. Use file paths relative to root, with optional #Function or #*Receiver.Method. `ctxsnip memory search ValidateRequest` refreshes hashes and shows recent notes. Only changes between snapshots are observed. Deleted or modified sources invalidate old notes.
- `ctxsnip run go test ./...` combines stdout and stderr in memory, removes repeated and successful lines and limits output to head and tail. Use only for finite, noninteractive, non-sensitive text output. The most recent filtered command or context overwrites .codegraph/ctxsnip/last.log. Inspect it before another call if needed. Run commands directly for exact output or pipelines.
- `ctxsnip stats` shows cumulative filter byte counts and separate Codex session totals for this working root. Cached tokens are included in input. Compare before/after deltas for equivalent tasks in fresh sessions. Byte reductions do not measure quota savings.

Data is local under .codegraph/ctxsnip. Content returned to Codex enters the existing Codex conversation. To disable, run `codex mcp remove codegraph` and remove the CtxSnip section from ~/.codex/AGENTS.md. Existing modified settings are backed up with .bak timestamps.
