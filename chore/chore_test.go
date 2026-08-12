package chore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rules(fs []Finding) map[string]bool {
	m := map[string]bool{}
	for _, f := range fs {
		m[f.RuleID] = true
	}
	return m
}

func parseString(t *testing.T, name, body string, f Format) *Graph {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := Parse(p, f)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return g
}

func TestMakeCycleIsCW001(t *testing.T) {
	mk := "a: b\n\techo a\nb: a\n\techo b\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	fs := Analyze(g, false)
	if !rules(fs)["CW001"] {
		t.Fatalf("expected CW001 for a<->b cycle, got %+v", fs)
	}
	if !HasBlocker(fs) {
		t.Fatalf("CW001 must be a blocker")
	}
}

func TestMakeUndefinedPrereqIsCW002(t *testing.T) {
	mk := "build: compil\n\tgo build\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	fs := Analyze(g, false)
	if !rules(fs)["CW002"] {
		t.Fatalf("expected CW002 for typo'd prereq 'compil', got %+v", fs)
	}
}

func TestMakeExistingFilePrereqIsNotCW002(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mk := "build: main.go\n\tgo build\n"
	p := filepath.Join(dir, "Makefile")
	os.WriteFile(p, []byte(mk), 0o644)
	g, _ := Parse(p, FormatMake)
	fs := Analyze(g, false)
	if rules(fs)["CW002"] {
		t.Fatalf("an existing file prerequisite must not be CW002, got %+v", fs)
	}
}

func TestMakeDuplicateRecipeIsCW003(t *testing.T) {
	mk := "a:\n\techo hi\nb:\n\techo hi\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	fs := Analyze(g, false)
	if !rules(fs)["CW003"] {
		t.Fatalf("expected CW003 for identical recipes, got %+v", fs)
	}
	for _, f := range fs {
		if f.RuleID == "CW003" && f.Sev != Warning {
			t.Fatalf("CW003 must be a warning")
		}
	}
}

func TestMakeAssignmentsAreNotTargets(t *testing.T) {
	mk := "CC := gcc\nFLAGS ?= -O2\nall: build\n\t$(CC) x\nbuild:\n\ttrue\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	if _, ok := g.Tasks["CC"]; ok {
		t.Fatalf("assignment 'CC :=' must not be a target")
	}
	if _, ok := g.Tasks["all"]; !ok {
		t.Fatalf("'all' should be a target")
	}
}

func TestDeadTargetOnlyUnderDead(t *testing.T) {
	mk := "all: build\n\ttrue\nbuild:\n\ttrue\nlint:\n\ttrue\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	if rules(Analyze(g, false))["CW004"] {
		t.Fatalf("CW004 must not appear without --dead")
	}
	fs := Analyze(g, true)
	if !rules(fs)["CW004"] {
		t.Fatalf("expected CW004 for unreferenced targets under --dead, got %+v", fs)
	}
	// 'all' and 'lint' are unreferenced; 'build' is referenced by 'all'.
	for _, f := range fs {
		if f.RuleID == "CW004" && strings.Contains(f.Message, "'build'") {
			t.Fatalf("'build' is referenced and must not be CW004")
		}
	}
}

func TestJustDependency(t *testing.T) {
	jf := "build: fetch\n    cargo build\nfetch:\n    echo fetch\n"
	g := parseString(t, "justfile", jf, FormatJust)
	if g.Tasks["build"] == nil || len(g.Tasks["build"].Deps) != 1 || g.Tasks["build"].Deps[0] != "fetch" {
		t.Fatalf("expected build -> fetch dependency, got %+v", g.Tasks["build"])
	}
	if rules(Analyze(g, false))["CW002"] {
		t.Fatalf("a defined just dependency must not be CW002")
	}
}

func TestJustUndefinedDependencyIsCW002(t *testing.T) {
	jf := "build: fetsh\n    cargo build\nfetch:\n    echo fetch\n"
	g := parseString(t, "justfile", jf, FormatJust)
	fs := Analyze(g, false)
	if !rules(fs)["CW002"] {
		t.Fatalf("expected CW002 for undefined just dependency 'fetsh', got %+v", fs)
	}
}

func TestNPMUndefinedRunIsCW002(t *testing.T) {
	pj := `{
  "scripts": {
    "build": "tsc",
    "ci": "npm run buld && npm run test",
    "test": "jest"
  }
}`
	g := parseString(t, "package.json", pj, FormatNPM)
	fs := Analyze(g, false)
	if !rules(fs)["CW002"] {
		t.Fatalf("expected CW002 for 'npm run buld' (undefined), got %+v", fs)
	}
	// 'build' and 'test' are real invocations and must not be CW002.
	for _, f := range fs {
		if f.RuleID == "CW002" && (strings.Contains(f.Message, "'build'") || strings.Contains(f.Message, "'test'")) {
			t.Fatalf("defined scripts must not be CW002, got %+v", f)
		}
	}
}

func TestNPMEdgeForDefinedRun(t *testing.T) {
	pj := `{"scripts":{"a":"npm run b","b":"echo b"}}`
	g := parseString(t, "package.json", pj, FormatNPM)
	if g.Tasks["a"] == nil || len(g.Tasks["a"].Deps) != 1 || g.Tasks["a"].Deps[0] != "b" {
		t.Fatalf("expected a -> b edge, got %+v", g.Tasks["a"])
	}
}

func TestNPMBareYarnInstallIsNotEdge(t *testing.T) {
	pj := `{"scripts":{"setup":"yarn install && yarn build","build":"tsc"}}`
	g := parseString(t, "package.json", pj, FormatNPM)
	deps := g.Tasks["setup"].Deps
	for _, d := range deps {
		if d == "install" {
			t.Fatalf("bare 'yarn install' must not be an edge, got %+v", deps)
		}
	}
	if len(deps) != 1 || deps[0] != "build" {
		t.Fatalf("expected setup -> build only, got %+v", deps)
	}
}

func TestNPMCycleIsCW001(t *testing.T) {
	pj := `{"scripts":{"a":"npm run b","b":"npm run a"}}`
	g := parseString(t, "package.json", pj, FormatNPM)
	if !rules(Analyze(g, false))["CW001"] {
		t.Fatalf("expected CW001 for npm a<->b cycle")
	}
}

func TestDOTOutput(t *testing.T) {
	g := parseString(t, "Makefile", "a: b\n\ttrue\nb:\n\ttrue\n", FormatMake)
	dot := g.ToDOT()
	if !strings.Contains(dot, "digraph chores") || !strings.Contains(dot, `"a" -> "b"`) {
		t.Fatalf("DOT output missing graph/edge, got:\n%s", dot)
	}
}

func TestDetectPrecedence(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Makefile"), []byte("a:\n\ttrue\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{}}`), 0o644)
	_, f, err := DetectFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f != FormatMake {
		t.Fatalf("Makefile should win detection precedence, got %s", f)
	}
}

func TestJSONCarriesRuleAndFormat(t *testing.T) {
	g := parseString(t, "Makefile", "a: b\n\ttrue\nb: a\n\ttrue\n", FormatMake)
	out := ToJSON(g, Analyze(g, false))
	if !strings.Contains(out, "CW001") || !strings.Contains(out, `"format": "make"`) {
		t.Fatalf("JSON missing rule/format, got %s", out)
	}
}

func TestThreeNodeCycle(t *testing.T) {
	mk := "a: b\n\ttrue\nb: c\n\ttrue\nc: a\n\ttrue\n"
	g := parseString(t, "Makefile", mk, FormatMake)
	fs := Analyze(g, false)
	n := 0
	for _, f := range fs {
		if f.RuleID == "CW001" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("a 3-node cycle should report exactly one CW001, got %d (%+v)", n, fs)
	}
}
