package main

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRunCleanExitsZero(t *testing.T) {
	dir := write(t, "Makefile", "all: build\n\ttrue\nbuild:\n\tgo build\n")
	if code := run([]string{dir, "--no-color"}); code != 0 {
		t.Fatalf("clean graph should exit 0, got %d", code)
	}
}

func TestRunCycleExitsOne(t *testing.T) {
	dir := write(t, "Makefile", "a: b\n\ttrue\nb: a\n\ttrue\n")
	if code := run([]string{dir, "--no-color"}); code != 1 {
		t.Fatalf("cycle (CW001) should exit 1, got %d", code)
	}
}

func TestRunUndefinedExitsOne(t *testing.T) {
	dir := write(t, "Makefile", "build: compil\n\ttrue\n")
	if code := run([]string{dir, "--no-color"}); code != 1 {
		t.Fatalf("undefined prereq (CW002) should exit 1, got %d", code)
	}
}

func TestRunDuplicateIsWarnUnlessStrict(t *testing.T) {
	dir := write(t, "Makefile", "a:\n\techo hi\nb:\n\techo hi\nc: a b\n\ttrue\n")
	if code := run([]string{dir, "--no-color"}); code != 0 {
		t.Fatalf("CW003 alone should not fail without --strict, got %d", code)
	}
	if code := run([]string{dir, "--no-color", "--strict"}); code != 1 {
		t.Fatalf("CW003 under --strict should exit 1, got %d", code)
	}
}

func TestRunDotExitsZero(t *testing.T) {
	dir := write(t, "Makefile", "a: b\n\ttrue\nb:\n\ttrue\n")
	if code := run([]string{dir, "--dot"}); code != 0 {
		t.Fatalf("--dot should exit 0, got %d", code)
	}
}

func TestRunJSON(t *testing.T) {
	dir := write(t, "package.json", `{"scripts":{"a":"npm run b","b":"npm run a"}}`)
	if code := run([]string{dir, "--json"}); code != 1 {
		t.Fatalf("npm cycle --json should exit 1, got %d", code)
	}
}

func TestRunUnknownFlagExitsTwo(t *testing.T) {
	if code := run([]string{"--nope"}); code != 2 {
		t.Fatalf("unknown flag should exit 2, got %d", code)
	}
}

func TestRunBadFormatExitsTwo(t *testing.T) {
	dir := write(t, "Makefile", "a:\n\ttrue\n")
	if code := run([]string{dir, "--format", "bogus"}); code != 2 {
		t.Fatalf("invalid --format should exit 2, got %d", code)
	}
}

func TestRunMissingPathExitsTwo(t *testing.T) {
	if code := run([]string{"/no/such/path/xyz"}); code != 2 {
		t.Fatalf("missing path should exit 2, got %d", code)
	}
}

func TestRunNoTaskFileExitsTwo(t *testing.T) {
	dir := t.TempDir() // empty: no Makefile/justfile/package.json
	if code := run([]string{dir}); code != 2 {
		t.Fatalf("no task file should be a usage error (exit 2), got %d", code)
	}
}

func TestVersionAndHelp(t *testing.T) {
	if code := run([]string{"--version"}); code != 0 {
		t.Fatalf("--version should exit 0, got %d", code)
	}
	if code := run([]string{"--help"}); code != 0 {
		t.Fatalf("--help should exit 0, got %d", code)
	}
}

func TestDeadFlagInfoDoesNotFail(t *testing.T) {
	dir := write(t, "Makefile", "all: build\n\ttrue\nbuild:\n\ttrue\nlint:\n\ttrue\n")
	if code := run([]string{dir, "--dead", "--no-color"}); code != 0 {
		t.Fatalf("CW004 info under --dead must not fail the gate, got %d", code)
	}
}
