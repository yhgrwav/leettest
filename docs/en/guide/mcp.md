# Connect an AI assistant: `leettest mcp`

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/mcp.md](../../ru/guide/mcp.md) at 96cb2c817bec30c3f7472b7c6b1221cacef155bf, 2027-01-02.

*(not released)*

`leettest mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server on your machine.
An AI tool (Claude Code, Cursor, VS Code and others) starts the command itself and talks to it over
stdin and stdout. No network port, no account.

Connect it in Claude Code (`.mcp.json` in the repository):

```json
{ "mcpServers": { "leettest": { "command": "leettest", "args": ["mcp", "-root", "."] } } }
```

## By default it sends nothing

| Tool | What it does |
| --- | --- |
| `check_config` | reads a config, says whether it is valid and shows the plan: target, calls, rates. Sends no request |
| `read_report` | a short summary of a saved JSON report (like `leettest summary`), with the names of the methods |
| `compare_reports` | compares two reports (like `leettest compare`), base first, then new |

Every path is inside the `-root` folder (the current one by default). Links are resolved before the
check, so a link out of the folder does not work. The same holds for files named inside a config:
`ca`, `cert`, `key`, `protoset`, `proto`, `dataset`. `${file:...}` in `metadata` is refused through MCP.

## Load: only when a person allowed it with flags

The `run_test` tool appears only when you wrote all three flags in the AI tool's settings:

```json
"args": ["mcp", "-root", ".", "-allow-target", "127.0.0.1:50051", "-max-rps", "100", "-max-duration", "60s"]
```

- `-allow-target host:port` — the only targets load may go to (repeat the flag for more);
- `-max-rps` — a ceiling on the total rate of all the config's calls; the steps of a scenario count as requests of their own;
- `-max-duration` — a ceiling on the time from start to end, ramp-up (`ramp`) and warm-up (`warmup`) included.

A config that asks for more is refused as a whole, and `run_test` has no argument that widens the
limits. Also refused: `app.mode: real` (it needs a person's yes on a terminal), `breakpoint` (the
search raises the rate by itself), `export` and `app.histograms_file`. One run at a time. Closing the
tool (end of stdin) stops a run softly. The report is saved in `-root` as `leettest-mcp-<number>.json`.

The measuring process checks the config it loaded itself (same file contents as the ones checked, the
limits, the paths), so a file swapped after the check does not run. `.proto` imports are confined to
`-root` too. A link in `-root` swapped in the instant between that check and the read of a data file is
not defended against.

What this does not protect: an AI with a terminal can run `leettest` itself without this server. The
rules above protect our tool, not the whole machine.
