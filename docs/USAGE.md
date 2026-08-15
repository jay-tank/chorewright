# chorewright — usage

chorewright parses a task-runner file (Makefile, justfile, or `package.json`
scripts), builds the dependency graph, and reports structural problems. It runs
statically — nothing is executed, no network is touched, and there is nothing to
configure.

## Invocation

```
chorewright [path] [flags]
```

`path` is a file or a directory (default `.`). A directory auto-detects, in
order: `Makefile` / `makefile` / `GNUmakefile`, then `justfile`, then
`package.json`.

## Flags

| Flag | Effect |
| :--- | :--- |
| `--format make\|just\|npm\|auto` | Force the dialect. Default `auto`. |
| `--dead` | Also emit CW004 (unreferenced targets), as information. |
| `--dot` | Print a Graphviz DOT of the dependency graph to stdout and exit `0`. |
| `--json` | Machine-readable output (see below). |
| `--strict` | Treat warnings (CW003) as failures — exit `1` if any finding exists. |
| `--no-color` | Disable ANSI color. |
| `--version` | Print the version. |
| `-h`, `--help` | Show help. |

## Exit codes

| Code | Meaning |
| :--- | :--- |
| `0` | Clean (or only warnings/info without `--strict`). |
| `1` | A blocker (CW001 cycle or CW002 undefined reference), or any finding under `--strict`. |
| `2` | Usage error — bad flag, bad `--format`, missing path, or no task file found. |

## Rules

| Rule | Severity | Meaning |
| :--- | :--- | :--- |
| CW001 | blocker | Dependency cycle among targets. |
| CW002 | blocker | A dependency/prerequisite/`run` target that is not defined (Make: and not an existing file). |
| CW003 | warning | Two or more targets with identical recipe bodies. |
| CW004 | info | A target never referenced by another (only with `--dead`). |

## JSON output

`--json` prints an object with the graph summary and a `findings` array:

```json
{
  "format": "make",
  "file": "Makefile",
  "targets": 6,
  "edges": 5,
  "blockers": 2,
  "warnings": 1,
  "info": 0,
  "findings": [
    {
      "rule": "CW001",
      "severity": "blocker",
      "file": "Makefile",
      "line": 5,
      "message": "Dependency cycle: build → test → build",
      "hint": "Break the loop — one of these targets must not (transitively) depend on itself."
    }
  ]
}
```

## Graphing

`--dot` emits Graphviz DOT you can render:

```bash
chorewright --dot | dot -Tsvg > graph.svg
```

Nodes are targets; edges point from a target to each of its dependencies.

## Pre-commit hook

```bash
#!/bin/sh
exec chorewright .
```

## Notes

See the Limitations section of the README: Make variable/`include` expansion is
partial, the Make file-existence check is best-effort, npm `run` detection is
textual, and justfile parsing covers common syntax rather than the full grammar.
