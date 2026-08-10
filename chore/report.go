package chore

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RenderText produces the human-readable summary: the graph overview followed
// by findings grouped by severity, each with a file:line and a fix hint.
func RenderText(g *Graph, findings []Finding, color bool) string {
	paint := func(s, code string) string {
		if !color {
			return s
		}
		return fmt.Sprintf("\x1b[%sm%s\x1b[0m", code, s)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n%s  %s  ·  %d target(s), %d edge(s)\n",
		paint("chorewright", "1"), paint(string(g.Format), "36"), len(g.Order), edgeCount(g)))

	var blockers, warnings, infos []Finding
	for _, f := range findings {
		switch f.Sev {
		case Blocker:
			blockers = append(blockers, f)
		case Warning:
			warnings = append(warnings, f)
		default:
			infos = append(infos, f)
		}
	}

	if len(findings) == 0 {
		b.WriteString(fmt.Sprintf("\n%s no structural problems found.\n\n", paint("✓", "32")))
		return b.String()
	}

	writeGroup := func(title, col string, items []Finding) {
		if len(items) == 0 {
			return
		}
		b.WriteString(fmt.Sprintf("\n%s %d %s:\n", paint("●", col), len(items), title))
		for _, f := range items {
			b.WriteString(fmt.Sprintf(
				"  %s  %s\n      %s\n      %s\n",
				paint(fmt.Sprintf("%s:%d", f.File, f.Line), "1"),
				paint(f.Message, col),
				paint("↳ "+f.Hint, "90"),
				paint("["+f.RuleID+"]", "90"),
			))
		}
	}

	writeGroup("blocker(s)", "31", blockers)
	writeGroup("warning(s)", "33", warnings)
	writeGroup("info", "36", infos)

	b.WriteString(fmt.Sprintf(
		"\n%d blocker%s · %d warning%s · %d info\n\n",
		len(blockers), plural(len(blockers)), len(warnings), plural(len(warnings)), len(infos),
	))
	return b.String()
}

func edgeCount(g *Graph) int {
	n := 0
	for _, name := range g.Order {
		n += len(g.Tasks[name].Deps)
	}
	return n
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ToJSON produces machine-readable output.
func ToJSON(g *Graph, findings []Finding) string {
	type jf struct {
		Rule     string `json:"rule"`
		Severity string `json:"severity"`
		File     string `json:"file"`
		Line     int    `json:"line"`
		Message  string `json:"message"`
		Hint     string `json:"hint"`
	}
	items := make([]jf, 0, len(findings))
	blockers, warnings, infos := 0, 0, 0
	for _, f := range findings {
		switch f.Sev {
		case Blocker:
			blockers++
		case Warning:
			warnings++
		default:
			infos++
		}
		items = append(items, jf{f.RuleID, f.Sev.String(), f.File, f.Line, f.Message, f.Hint})
	}
	out, err := json.MarshalIndent(map[string]any{
		"format":   string(g.Format),
		"file":     g.File,
		"targets":  len(g.Order),
		"edges":    edgeCount(g),
		"blockers": blockers,
		"warnings": warnings,
		"info":     infos,
		"findings": items,
	}, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(out)
}
