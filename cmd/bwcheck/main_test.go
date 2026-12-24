package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testdata(name string) string {
	return filepath.Join("..", "..", "testdata", name)
}

func TestCheckExitCodesAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "--format", "json", testdata("clean-minimal.html")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("clean exit = %d, stderr=%s", code, stderr.String())
	}
	var parsed jsonCheckOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if parsed.Summary.Files != 1 || parsed.Summary.Errors != 0 || parsed.Summary.Warnings != 0 {
		t.Fatalf("unexpected summary: %#v", parsed.Summary)
	}

	// Clean no-suffix outreach has warnings only: fails by default (warning),
	// passes with --fail-on error.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", testdata("outreach-bulwark-safe.html")}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 on warnings, got %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", "--fail-on", "error", testdata("outreach-bulwark-safe.html")}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0 with --fail-on error, got %d", code)
	}

	// Original template has an error-level <svg>; --fail-on none must pass.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", "--fail-on", "none", testdata("outreach-original.html")}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0 with --fail-on none, got %d", code)
	}
	if !strings.Contains(stdout.String(), "B001") || !strings.Contains(stdout.String(), "<svg>") {
		t.Fatalf("expected svg finding in output:\n%s", stdout.String())
	}
}

func TestFixCommands(t *testing.T) {
	dir := t.TempDir()
	srcPath := testdata("outreach-bulwark-safe.html")
	orig, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}

	// Dry run leaves the file untouched.
	var stdout, stderr bytes.Buffer
	code := run([]string{"fix", srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run exit = %d, stderr=%s", code, stderr.String())
	}
	after, _ := os.ReadFile(srcPath)
	if !bytes.Equal(orig, after) {
		t.Fatal("dry-run modified input file")
	}
	if !strings.Contains(stdout.String(), "dry-run") || !strings.Contains(stdout.String(), "B001") {
		t.Fatalf("dry-run output missing details:\n%s", stdout.String())
	}

	// --out writes a fixed copy that passes strict check.
	outDir := filepath.Join(dir, "fixed")
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"fix", "--out", outDir, srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("fix --out exit = %d, stderr=%s", code, stderr.String())
	}
	fixedPath := filepath.Join(outDir, filepath.Base(srcPath))
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", fixedPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("fixed copy failed check (%d):\n%s%s", code, stdout.String(), stderr.String())
	}

	// --write rewrites in place and passes strict check.
	copyPath := filepath.Join(dir, "copy.html")
	if err := os.WriteFile(copyPath, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"fix", "--write", "--fail-on", "warning", copyPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("fix --write exit = %d, stderr=%s\n%s", code, stderr.String(), stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", copyPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("in-place fixed file failed check (%d):\n%s", code, stdout.String())
	}

	// Invalid combinations / unknown commands.
	if code := run([]string{"fix", "--write", "--out", dir, srcPath}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for --write --out, got %d", code)
	}
	if code := run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for unknown command, got %d", code)
	}
}

func TestTargetsFlagAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"check", "--targets", "gmail,outlook", testdata("provider-issues.html")}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 on provider warnings, got %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "C001") || !strings.Contains(stdout.String(), "O001") {
		t.Fatalf("expected C001 and O001 in text output:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code := run([]string{"check", "--format", "json", "--fail-on", "none", "--targets", "gmail,outlook", testdata("provider-issues.html")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("json check exit = %d, stderr=%s", code, stderr.String())
	}
	var parsed jsonCheckOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if len(parsed.Files) != 1 {
		t.Fatalf("expected one file, got %d", len(parsed.Files))
	}
	report := parsed.Files[0]
	if strings.Join(report.Targets, ",") != "gmail,outlook" {
		t.Fatalf("report targets = %v", report.Targets)
	}
	foundC001 := false
	for _, f := range report.Findings {
		if f.Rule == "C001" {
			foundC001 = true
			if f.Feature == "" || len(f.Targets) == 0 {
				t.Fatalf("C001 finding missing feature/targets metadata: %#v", f)
			}
		}
	}
	if !foundC001 {
		t.Fatalf("expected C001 in JSON findings: %#v", report.Findings)
	}

	// Default target remains Bulwark only: no provider rules in output.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", "--format", "json", "--fail-on", "none", testdata("provider-issues.html")}, &stdout, &stderr); code != 0 {
		t.Fatalf("default check exit = %d", code)
	}
	parsed = jsonCheckOutput{}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	for _, f := range parsed.Files[0].Findings {
		if f.Rule == "C001" || f.Rule == "O001" || f.Rule == "C002" || f.Rule == "G001" {
			t.Fatalf("provider rule emitted under default target: %#v", f)
		}
	}
}

func TestTargetsValidationAndCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"check", "--targets", "bogus", testdata("clean-minimal.html")}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid target exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "unknown target") {
		t.Fatalf("expected unknown target error, stderr=%s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"targets"}, &stdout, &stderr); code != 0 {
		t.Fatalf("targets command exit = %d", code)
	}
	for _, want := range []string{"bulwark", "gmail", "outlook", "apple-mail", "yahoo", "all"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("targets output missing %q:\n%s", want, stdout.String())
		}
	}

	// fix accepts --targets and reports provider findings as remaining.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"fix", "--targets", "outlook", testdata("provider-issues.html")}, &stdout, &stderr); code != 0 {
		t.Fatalf("fix dry-run exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "O001") {
		t.Fatalf("fix remaining output missing O001:\n%s", stdout.String())
	}
}

func TestPreCommitHooksManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".pre-commit-hooks.yaml"))
	if err != nil {
		t.Fatalf("read .pre-commit-hooks.yaml: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"- id: bwcheck\n",
		"- id: bwcheck-fix\n",
		"entry: bwcheck check",
		"entry: bwcheck fix --write --verbose",
		"language: golang",
		"types: [html]",
		"stages: [manual]",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("pre-commit hooks manifest missing %q", want)
		}
	}
}
