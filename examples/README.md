# Examples

Sample task files for trying chorewright.

| File | What it shows |
| :--- | :--- |
| `Makefile.broken` | Every rule at once: a cycle (CW001), an undefined prerequisite (CW002), duplicate recipes (CW003), and an unreferenced target (CW004, under `--dead`). |
| `Makefile.clean` | A well-formed graph — chorewright exits `0`. |
| `package.json` | An npm `scripts` block whose `ci` script runs `npm run tst` — a typo'd, undefined script (CW002). |

```bash
# See every finding, including the informational CW004
chorewright --dead --format make examples/Makefile.broken

# Clean — exit 0
chorewright --format make examples/Makefile.clean

# npm scripts: the typo'd `npm run tst` is CW002
chorewright --format npm examples/package.json

# Emit a Graphviz graph you can pipe to dot
chorewright --dot --format make examples/Makefile.clean | dot -Tsvg > graph.svg
```
