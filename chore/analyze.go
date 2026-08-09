package chore

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Analyze runs the structural rules over a parsed graph. When dead is true,
// CW004 (unreferenced targets, info) is included.
func Analyze(g *Graph, dead bool) []Finding {
	var findings []Finding
	findings = append(findings, findCycles(g)...)
	findings = append(findings, findUndefined(g)...)
	findings = append(findings, findDuplicates(g)...)
	if dead {
		findings = append(findings, findDead(g)...)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		return findings[i].RuleID < findings[j].RuleID
	})
	return findings
}

// CW001 — dependency cycles. DFS with a recursion stack; each distinct cycle
// (by its set of members) is reported once, at the earliest-defined member.
func findCycles(g *Graph) []Finding {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string
	reported := map[string]bool{}
	var out []Finding

	var dfs func(name string)
	dfs = func(name string) {
		color[name] = gray
		stack = append(stack, name)
		t := g.Tasks[name]
		if t != nil {
			for _, dep := range t.Deps {
				if _, ok := g.Tasks[dep]; !ok {
					continue // undefined dep is CW002's job, not a cycle
				}
				switch color[dep] {
				case gray:
					cycle := extractCycle(stack, dep)
					key := cycleKey(cycle)
					if !reported[key] {
						reported[key] = true
						out = append(out, cycleFinding(g, cycle))
					}
				case white:
					dfs(dep)
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[name] = black
	}

	for _, name := range g.Order {
		if color[name] == white {
			dfs(name)
		}
	}
	return out
}

func extractCycle(stack []string, back string) []string {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == back {
			c := append([]string{}, stack[i:]...)
			return c
		}
	}
	return []string{back}
}

func cycleKey(cycle []string) string {
	s := append([]string{}, cycle...)
	sort.Strings(s)
	return strings.Join(s, "\x00")
}

func cycleFinding(g *Graph, cycle []string) Finding {
	line := 1
	if t := g.Tasks[cycle[0]]; t != nil {
		line = t.Line
	}
	// Choose the earliest-defined member for the report location.
	for _, n := range cycle {
		if t := g.Tasks[n]; t != nil && t.Line < line {
			line = t.Line
		}
	}
	path := strings.Join(append(cycle, cycle[0]), " → ")
	return Finding{
		RuleID:  "CW001",
		Sev:     Blocker,
		File:    g.File,
		Line:    line,
		Message: "Dependency cycle: " + path,
		Hint:    "Break the loop — one of these targets must not (transitively) depend on itself.",
	}
}

// CW002 — a dependency that names no defined target. For Make, a prerequisite
// that is also an existing file on disk is fine (it's a file dependency).
func findUndefined(g *Graph) []Finding {
	var out []Finding
	dir := filepath.Dir(g.File)
	for _, name := range g.Order {
		t := g.Tasks[name]
		seen := map[string]bool{}
		for _, dep := range t.Deps {
			if _, ok := g.Tasks[dep]; ok {
				continue
			}
			if seen[dep] {
				continue
			}
			seen[dep] = true
			if g.Format == FormatMake && fileExists(dir, dep) {
				continue // a real file prerequisite, not a missing target
			}
			out = append(out, Finding{
				RuleID:  "CW002",
				Sev:     Blocker,
				File:    g.File,
				Line:    t.Line,
				Message: "Target " + q(name) + " depends on " + q(dep) + ", which is not defined.",
				Hint:    undefinedHint(g.Format, dep),
			})
		}
	}
	return out
}

func undefinedHint(f Format, dep string) string {
	switch f {
	case FormatNPM:
		return "Define a " + q(dep) + " script, or fix the `run` name in the script body."
	case FormatJust:
		return "Define recipe " + q(dep) + ", or remove it from the dependency list."
	default:
		return "Define target " + q(dep) + ", or remove the stale prerequisite (if it was a file, it is missing)."
	}
}

// CW003 — two or more tasks with identical non-empty recipe bodies.
func findDuplicates(g *Graph) []Finding {
	byBody := map[string][]string{}
	for _, name := range g.Order {
		t := g.Tasks[name]
		body := strings.TrimSpace(t.Recipe)
		if body == "" {
			continue
		}
		byBody[body] = append(byBody[body], name)
	}
	var out []Finding
	for _, name := range g.Order {
		t := g.Tasks[name]
		body := strings.TrimSpace(t.Recipe)
		if body == "" {
			continue
		}
		group := byBody[body]
		if len(group) < 2 {
			continue
		}
		// Report once per duplicate group, at its first-defined member.
		if group[0] != name {
			continue
		}
		others := append([]string{}, group[1:]...)
		out = append(out, Finding{
			RuleID:  "CW003",
			Sev:     Warning,
			File:    g.File,
			Line:    t.Line,
			Message: "Targets " + strings.Join(quoteAll(group), ", ") + " share an identical recipe.",
			Hint:    "Deduplicate — have " + strings.Join(quoteAll(others), ", ") + " depend on " + q(group[0]) + " instead of repeating it.",
		})
	}
	return out
}

// CW004 — a target never listed as a dependency of any other target. Often an
// intentional entrypoint; reported only under --dead, as information.
func findDead(g *Graph) []Finding {
	referenced := map[string]bool{}
	for _, name := range g.Order {
		for _, dep := range g.Tasks[name].Deps {
			referenced[dep] = true
		}
	}
	var out []Finding
	for _, name := range g.Order {
		if referenced[name] {
			continue
		}
		out = append(out, Finding{
			RuleID:  "CW004",
			Sev:     Info,
			File:    g.File,
			Line:    g.Tasks[name].Line,
			Message: "Target " + q(name) + " is never referenced by another target.",
			Hint:    "Likely an intentional entrypoint — but if nothing runs it, it may be dead.",
		})
	}
	return out
}

// ToDOT emits a Graphviz DOT of the dependency graph.
func (g *Graph) ToDOT() string {
	var b strings.Builder
	b.WriteString("digraph chores {\n")
	b.WriteString("  rankdir=LR;\n")
	b.WriteString("  node [shape=box];\n")
	for _, name := range g.Order {
		b.WriteString("  " + dotQuote(name) + ";\n")
	}
	for _, name := range g.Order {
		for _, dep := range g.Tasks[name].Deps {
			b.WriteString("  " + dotQuote(name) + " -> " + dotQuote(dep) + ";\n")
		}
	}
	b.WriteString("}\n")
	return b.String()
}

func dotQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func fileExists(dir, name string) bool {
	if name == "" {
		return false
	}
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, name)
	}
	_, err := os.Stat(p)
	return err == nil
}

func q(s string) string { return "'" + s + "'" }

func quoteAll(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = q(n)
	}
	return out
}
