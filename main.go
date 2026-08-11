// Command chorewright — a zero-config task-runner graph & dead-target finder.
// It parses task definitions from a Makefile, justfile, or package.json
// "scripts", builds the dependency graph, and reports structural problems:
// cycles (CW001), references to undefined targets (CW002), duplicate recipes
// (CW003), and — under --dead — unreferenced targets (CW004). Single static
// binary, drops into CI.
package main

import (
	"fmt"
	"os"

	"github.com/jay-tank/chorewright/chore"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	path := "."
	format := "auto"
	dead := false
	dot := false
	asJSON := false
	strict := false
	color := true

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-h", "--help":
			printHelp()
			return 0
		case "--version":
			fmt.Println("chorewright " + version)
			return 0
		case "--dead":
			dead = true
		case "--dot":
			dot = true
		case "--json":
			asJSON = true
		case "--strict":
			strict = true
		case "--no-color":
			color = false
		case "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "error: --format needs a value (make|just|npm|auto)")
				return 2
			}
			i++
			format = args[i]
		default:
			if len(a) > 0 && a[0] == '-' {
				fmt.Fprintf(os.Stderr, "error: unknown flag %q\n", a)
				return 2
			}
			path = a
		}
	}

	switch format {
	case "auto", "make", "just", "npm":
	default:
		fmt.Fprintf(os.Stderr, "error: invalid --format %q (want make|just|npm|auto)\n", format)
		return 2
	}

	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(os.Stderr, "error: path not found: %s\n", path)
		return 2
	}

	var (
		file string
		f    chore.Format
		err  error
	)
	if format == "auto" {
		file, f, err = chore.DetectFile(path)
	} else {
		file, f, err = resolveExplicit(path, chore.Format(format))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 2
	}

	g, err := chore.Parse(file, f)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: parsing %s: %v\n", file, err)
		return 2
	}

	if dot {
		fmt.Print(g.ToDOT())
		return 0
	}

	findings := chore.Analyze(g, dead)

	if asJSON {
		fmt.Println(chore.ToJSON(g, findings))
	} else {
		fmt.Print(chore.RenderText(g, findings, color))
	}

	if chore.HasBlocker(findings) {
		return 1
	}
	if strict && len(findings) > 0 {
		return 1
	}
	return 0
}

// resolveExplicit resolves the file for an explicit --format: if path is a
// directory, it detects the matching file; if a file, it uses it directly.
func resolveExplicit(path string, f chore.Format) (string, chore.Format, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", "", err
	}
	if !fi.IsDir() {
		return path, f, nil
	}
	file, _, err := chore.DetectFile(path)
	if err != nil {
		return "", "", err
	}
	return file, f, nil
}

func printHelp() {
	fmt.Print(`chorewright — task-runner graph & dead-target finder (Make · just · npm)

USAGE:
  chorewright [path] [flags]

  path            file or directory to inspect (default: ".")
                  a directory auto-detects Makefile, then justfile, then package.json

FLAGS:
  --format V      force the dialect: make | just | npm | auto (default auto)
  --dead          also report unreferenced targets (CW004, info)
  --dot           emit a Graphviz DOT of the dependency graph to stdout
  --json          machine-readable output
  --strict        treat warnings (CW003) as failures too (exit 1)
  --no-color      disable colored output
  --version       print version
  -h, --help      show this help

RULES:
  CW001  blocker  a dependency cycle among targets
  CW002  blocker  a target/script references a target that does not exist
  CW003  warning  two or more targets share an identical recipe body
  CW004  info     a target never referenced by another (only with --dead)

EXIT CODES:
  0  clean
  1  a blocker (CW001/CW002), or any finding under --strict
  2  usage error
`)
}
