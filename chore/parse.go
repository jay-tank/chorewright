package chore

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// DetectFile picks a task file inside dir (or accepts a file path directly).
// Precedence when auto-detecting a directory: Makefile, then justfile, then
// package.json. Returns the resolved path and its format.
func DetectFile(path string) (string, Format, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", "", err
	}
	if !info.IsDir() {
		f, ok := formatFromName(filepath.Base(path))
		if !ok {
			return "", "", errors.New("cannot determine format from filename; pass --format make|just|npm")
		}
		return path, f, nil
	}
	candidates := []struct {
		names  []string
		format Format
	}{
		{[]string{"Makefile", "makefile", "GNUmakefile"}, FormatMake},
		{[]string{"justfile", "Justfile", ".justfile"}, FormatJust},
		{[]string{"package.json"}, FormatNPM},
	}
	for _, c := range candidates {
		for _, n := range c.names {
			p := filepath.Join(path, n)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, c.format, nil
			}
		}
	}
	return "", "", errors.New("no Makefile, justfile or package.json found in " + path)
}

func formatFromName(name string) (Format, bool) {
	lower := strings.ToLower(name)
	switch {
	case lower == "makefile" || lower == "gnumakefile" || strings.HasSuffix(lower, ".mk"):
		return FormatMake, true
	case lower == "justfile" || lower == ".justfile":
		return FormatJust, true
	case lower == "package.json":
		return FormatNPM, true
	}
	return "", false
}

// Parse reads path as the given format and builds the graph.
func Parse(path string, format Format) (*Graph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch format {
	case FormatMake:
		return parseMake(path, string(data)), nil
	case FormatJust:
		return parseJust(path, string(data)), nil
	case FormatNPM:
		return parseNPM(path, string(data))
	}
	return nil, errors.New("unknown format: " + string(format))
}

func newGraph(f Format, file string) *Graph {
	return &Graph{Format: f, File: file, Tasks: map[string]*Task{}}
}

func (g *Graph) add(t *Task) {
	if existing, ok := g.Tasks[t.Name]; ok {
		// Same target declared twice: merge prerequisites, keep the first
		// recipe (Make appends prereqs across declarations).
		existing.Deps = append(existing.Deps, t.Deps...)
		if existing.Recipe == "" {
			existing.Recipe = t.Recipe
		}
		return
	}
	g.Tasks[t.Name] = t
	g.Order = append(g.Order, t.Name)
}

// ---- Makefile ---------------------------------------------------------------

// makeTargetRe matches a rule line `targets: prereqs`. It rejects assignments
// (:=, ?=, +=, ::=, =) by requiring the char after the first colon not be '='.
var makeTargetRe = regexp.MustCompile(`^([^\t#][^:=]*?):(?:$|([^=].*)$)`)

func parseMake(path, content string) *Graph {
	g := newGraph(FormatMake, path)
	lines := splitContinuations(strings.Split(content, "\n"))

	var current []*Task // targets sharing the current recipe block
	flush := func() { current = nil }

	for _, ln := range lines {
		raw := ln.text
		// Recipe lines start with a tab.
		if strings.HasPrefix(raw, "\t") {
			if len(current) > 0 {
				body := strings.TrimSpace(stripHash(raw))
				if body != "" {
					for _, t := range current {
						if t.Recipe != "" {
							t.Recipe += "\n"
						}
						t.Recipe += body
					}
				}
			}
			continue
		}
		trimmed := strings.TrimRight(raw, " ")
		if strings.TrimSpace(trimmed) == "" {
			flush()
			continue
		}
		code := stripHash(trimmed)
		if strings.TrimSpace(code) == "" {
			continue // pure comment line, keep current block open
		}
		m := makeTargetRe.FindStringSubmatch(code)
		if m == nil {
			flush()
			continue
		}
		names := strings.Fields(m[1])
		prereqs := parseMakePrereqs(m[2])
		flush()
		for _, name := range names {
			if strings.ContainsAny(name, "%$") {
				continue // pattern rule or variable-computed name: skip (see Limitations)
			}
			t := &Task{Name: name, Line: ln.line, Deps: prereqs}
			// special targets like .PHONY carry target names as prereqs but
			// are not tasks themselves; record edges implicitly by not adding.
			if strings.HasPrefix(name, ".") {
				continue
			}
			g.add(t)
			current = append(current, g.Tasks[name])
		}
	}
	return g
}

func parseMakePrereqs(s string) []string {
	s = stripHash(s)
	var out []string
	for _, f := range strings.Fields(s) {
		if f == "|" { // order-only prerequisite marker
			continue
		}
		if strings.ContainsAny(f, "%$") {
			continue
		}
		out = append(out, f)
	}
	return out
}

// ---- justfile ---------------------------------------------------------------

// justRecipeRe matches a recipe header `name params: deps`. Name is the first
// token; everything after the colon are dependencies.
var justRecipeRe = regexp.MustCompile(`^@?([A-Za-z_][A-Za-z0-9_-]*)([^:=]*)?:(?:$|([^=].*)$)`)

func parseJust(path, content string) *Graph {
	g := newGraph(FormatJust, path)
	lines := strings.Split(content, "\n")

	var current *Task
	for i, raw := range lines {
		lineNo := i + 1
		// Recipe body lines are indented (space or tab).
		if current != nil && (strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")) {
			body := strings.TrimSpace(stripHash(raw))
			if body != "" {
				if current.Recipe != "" {
					current.Recipe += "\n"
				}
				current.Recipe += body
			}
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			current = nil
			continue
		}
		code := strings.TrimSpace(stripHash(raw))
		if code == "" {
			continue
		}
		// Skip assignments and settings: `x := ...`, `set shell := ...`,
		// `export FOO := ...`, aliases, imports.
		if strings.Contains(code, ":=") || strings.HasPrefix(code, "set ") ||
			strings.HasPrefix(code, "export ") || strings.HasPrefix(code, "alias ") ||
			strings.HasPrefix(code, "import ") || strings.HasPrefix(code, "mod ") {
			current = nil
			continue
		}
		m := justRecipeRe.FindStringSubmatch(code)
		if m == nil {
			current = nil
			continue
		}
		name := m[1]
		deps := parseJustDeps(m[3])
		t := &Task{Name: name, Line: lineNo, Deps: deps}
		g.add(t)
		current = g.Tasks[name]
	}
	return g
}

func parseJustDeps(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Dependencies may carry arguments in parentheses: `dep (other arg)`.
	// Take the first identifier of each group.
	var out []string
	for _, tok := range splitJustDeps(s) {
		tok = strings.TrimSpace(strings.TrimPrefix(tok, "("))
		if tok == "" {
			continue
		}
		name := strings.FieldsFunc(tok, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '(' || r == ')'
		})
		if len(name) > 0 && isIdent(name[0]) {
			out = append(out, name[0])
		}
	}
	return out
}

// splitJustDeps splits a dependency list on top-level whitespace while keeping
// `(dep arg)` groups intact.
func splitJustDeps(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ' ', '\t':
			if depth == 0 {
				if i > start {
					out = append(out, s[start:i])
				}
				start = i + 1
			}
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && !(r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')) {
			return false
		}
		if !(r == '_' || r == '-' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

// ---- shared helpers ---------------------------------------------------------

func stripHash(s string) string {
	if i := strings.Index(s, "#"); i >= 0 {
		return s[:i]
	}
	return s
}

type physLine struct {
	text string
	line int
}

// splitContinuations joins Make backslash-continuation lines into one logical
// line, keeping the 1-based line number of where it started.
func splitContinuations(raw []string) []physLine {
	var out []physLine
	for i := 0; i < len(raw); i++ {
		line := raw[i]
		start := i + 1
		for strings.HasSuffix(line, "\\") && i+1 < len(raw) {
			line = strings.TrimSuffix(line, "\\") + " " + strings.TrimLeft(raw[i+1], " \t")
			i++
		}
		out = append(out, physLine{text: line, line: start})
	}
	return out
}
