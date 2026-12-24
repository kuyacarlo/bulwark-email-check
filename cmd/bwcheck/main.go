package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kuyacarlo/bulwark-email-check/internal/emailcheck"
)

var version = "dev"

const usageText = `bwcheck — verify and autofix Bulwark-safe HTML emails

Usage:
  bwcheck check [flags] <file-or-dir>...
  bwcheck fix   [flags] <file-or-dir>...
  bwcheck rules
  bwcheck targets
  bwcheck version

Commands:
  check    Report findings. Exits 1 when findings meet --fail-on (default: warning).
  fix      Apply deterministic Bulwark autofixes. Dry-run by default; use --write or --out DIR.
  rules    List rule IDs, severities, and what they check/fix.
  targets  List compatibility target profiles (--targets).
  version  Print version.

Check flags:
  --format text|json     Output format (default text).
  --fail-on warning|error|none   Exit 1 at this severity or above (default warning).
  --targets LIST         Comma-separated profiles: bulwark (default), all, or
                         gmail, outlook, apple-mail, yahoo, samsung-email,
                         thunderbird, protonmail, fastmail.

Fix flags:
  --write                Overwrite input files in place (atomic rename).
  --out DIR              Write fixed copies under DIR instead of overwriting.
  --format text|json     Output format (default text).
  --fail-on none|warning|error   Exit 1 if remaining findings meet threshold (default none).
  --verbose              List every applied fix even when writing.
  --targets LIST         Profiles for the remaining-findings report (default bulwark).
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "fix":
		return runFix(args[1:], stdout, stderr)
	case "rules":
		for _, r := range emailcheck.Rules {
			fmt.Fprintf(stdout, "%s  %-7s  %s\n", r.ID, r.Severity, r.Summary)
			fmt.Fprintf(stdout, "               fix: %s\n", r.Fix)
		}
		return 0
	case "targets":
		fmt.Fprintln(stdout, "bulwark  Bulwark webmail sanitizer/editor safety (default)")
		for _, t := range emailcheck.ProviderTargets {
			fmt.Fprintf(stdout, "%-15s  %s inbox compatibility (caniemail)\n", t.ID, t.Name)
		}
		fmt.Fprintln(stdout, "all      bulwark plus all provider targets above")
		return 0
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "bwcheck %s\n", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usageText)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usageText)
		return 2
	}
}

type inputFile struct {
	path string
	rel  string
}

func collectInputs(args []string) ([]inputFile, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("no input files or directories given")
	}
	seen := map[string]bool{}
	var out []inputFile
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			abs, _ := filepath.Abs(arg)
			if !seen[abs] {
				seen[abs] = true
				out = append(out, inputFile{path: arg, rel: filepath.Base(arg)})
			}
			continue
		}
		err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".html" && ext != ".htm" {
				return nil
			}
			abs, _ := filepath.Abs(path)
			if seen[abs] {
				return nil
			}
			seen[abs] = true
			rel, err := filepath.Rel(arg, path)
			if err != nil {
				rel = filepath.Base(path)
			}
			out = append(out, inputFile{path: path, rel: rel})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no .html/.htm files found")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}

func parseFailOn(s string) (emailcheck.Severity, bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none", "off":
		return "", false, nil
	case "warning", "warn":
		return emailcheck.SeverityWarning, true, nil
	case "error", "err":
		return emailcheck.SeverityError, true, nil
	default:
		return "", false, fmt.Errorf("invalid --fail-on %q (want warning, error, or none)", s)
	}
}

func meetsFailOn(f emailcheck.Finding, threshold emailcheck.Severity) bool {
	if threshold == "" {
		return false
	}
	if threshold == emailcheck.SeverityWarning {
		return true
	}
	return f.Severity == emailcheck.SeverityError
}

type jsonSummary struct {
	Files    int `json:"files"`
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Fixable  int `json:"fixable"`
}

type jsonCheckOutput struct {
	Files   []emailcheck.Report `json:"files"`
	Summary jsonSummary         `json:"summary"`
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "text or json")
	failOnFlag := fs.String("fail-on", "warning", "warning, error, or none")
	targetsFlag := fs.String("targets", "bulwark", "comma-separated target profiles")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	targets, err := emailcheck.ParseTargets(*targetsFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	failOn, failEnabled, err := parseFailOn(*failOnFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "invalid --format %q (want text or json)\n", *format)
		return 2
	}
	inputs, err := collectInputs(fs.Args())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	var reports []emailcheck.Report
	summary := jsonSummary{}
	ioFailed := false
	for _, in := range inputs {
		src, err := os.ReadFile(in.path)
		if err != nil {
			fmt.Fprintf(stderr, "read %s: %v\n", in.path, err)
			ioFailed = true
			continue
		}
		report := emailcheck.AnalyzeWithOptions(src, in.path, emailcheck.Options{Targets: targets})
		reports = append(reports, report)
		errs, warns := report.Counts()
		summary.Files++
		summary.Errors += errs
		summary.Warnings += warns
		for _, f := range report.Findings {
			if f.Fixable {
				summary.Fixable++
			}
		}
	}

	failed := false
	for _, r := range reports {
		for _, f := range r.Findings {
			if meetsFailOn(f, failOn) {
				failed = true
			}
		}
	}
	if !failEnabled {
		failed = false
	}

	if *format == "json" {
		out := jsonCheckOutput{Files: reports, Summary: summary}
		if reports == nil {
			out.Files = []emailcheck.Report{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(out)
	} else {
		for _, r := range reports {
			errs, warns := r.Counts()
			if len(r.Findings) == 0 {
				fmt.Fprintf(stdout, "OK   %s\n", r.Path)
				continue
			}
			fmt.Fprintf(stdout, "%s  (%d error(s), %d warning(s))\n", r.Path, errs, warns)
			for _, f := range r.Findings {
				line := ""
				if f.Line > 0 {
					line = fmt.Sprintf(":%d", f.Line)
				}
				fixable := ""
				if f.Fixable {
					fixable = " [fixable]"
				}
				fmt.Fprintf(stdout, "  %s%s: %s %s %s%s\n", r.Path, line, f.Severity, f.Rule, f.Message, fixable)
			}
		}
		fmt.Fprintf(stdout, "\n%d file(s): %d error(s), %d warning(s), %d fixable\n",
			summary.Files, summary.Errors, summary.Warnings, summary.Fixable)
	}

	if ioFailed {
		return 2
	}
	if failed {
		return 1
	}
	return 0
}

type jsonFixFile struct {
	Path        string               `json:"path"`
	Destination string               `json:"destination,omitempty"`
	Applied     []emailcheck.Finding `json:"applied"`
	Remaining   []emailcheck.Finding `json:"remaining"`
	Written     bool                 `json:"written"`
}
type jsonFixOutput struct {
	Files []jsonFixFile `json:"files"`
}

func runFix(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fix", flag.ContinueOnError)
	flags.SetOutput(stderr)
	write := flags.Bool("write", false, "overwrite input files in place")
	outDir := flags.String("out", "", "write fixed copies under this directory")
	format := flags.String("format", "text", "text or json")
	failOnFlag := flags.String("fail-on", "none", "none, warning, or error")
	verbose := flags.Bool("verbose", false, "list every applied fix")
	targetsFlag := flags.String("targets", "bulwark", "comma-separated target profiles")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	targets, err := emailcheck.ParseTargets(*targetsFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *write && *outDir != "" {
		fmt.Fprintln(stderr, "--write and --out are mutually exclusive")
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "invalid --format %q (want text or json)\n", *format)
		return 2
	}
	failOn, failEnabled, err := parseFailOn(*failOnFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	inputs, err := collectInputs(flags.Args())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	var jsonFiles []jsonFixFile
	failed := false
	ioFailed := false
	for _, in := range inputs {
		src, err := os.ReadFile(in.path)
		if err != nil {
			fmt.Fprintf(stderr, "read %s: %v\n", in.path, err)
			ioFailed = true
			continue
		}
		res, err := emailcheck.FixWithOptions(src, emailcheck.Options{Targets: targets})
		if err != nil {
			fmt.Fprintf(stderr, "fix %s: %v\n", in.path, err)
			ioFailed = true
			continue
		}
		changed := !bytes.Equal(src, res.Output)
		dest := ""
		written := false
		switch {
		case *outDir != "":
			dest = filepath.Join(*outDir, in.rel)
			if err := writeFileAtomic(dest, res.Output, 0o644); err != nil {
				fmt.Fprintf(stderr, "write %s: %v\n", dest, err)
				ioFailed = true
				continue
			}
			written = true
		case *write:
			dest = in.path
			if changed {
				mode := fs.FileMode(0o644)
				if info, statErr := os.Stat(in.path); statErr == nil {
					mode = info.Mode().Perm()
				}
				if err := writeFileAtomic(in.path, res.Output, mode); err != nil {
					fmt.Fprintf(stderr, "write %s: %v\n", in.path, err)
					ioFailed = true
					continue
				}
				written = true
			}
		}

		for _, f := range res.Remaining {
			if meetsFailOn(f, failOn) {
				failed = true
			}
		}

		jsonFiles = append(jsonFiles, jsonFixFile{
			Path: in.path, Destination: dest, Applied: res.Applied,
			Remaining: res.Remaining, Written: written,
		})

		if *format == "text" {
			mode := "dry-run"
			if *write && changed {
				mode = "fixed"
			} else if *write {
				mode = "unchanged"
			} else if *outDir != "" {
				mode = "wrote copy"
			}
			fmt.Fprintf(stdout, "%s: %s — %d applied, %d remaining\n",
				in.path, mode, len(res.Applied), len(res.Remaining))
			if *verbose || (!*write && *outDir == "") {
				for _, f := range res.Applied {
					line := ""
					if f.Line > 0 {
						line = fmt.Sprintf(":%d", f.Line)
					}
					fmt.Fprintf(stdout, "  %s%s: %s %s\n", in.path, line, f.Rule, f.Message)
				}
			}
			for _, f := range res.Remaining {
				line := ""
				if f.Line > 0 {
					line = fmt.Sprintf(":%d", f.Line)
				}
				fixable := ""
				if f.Fixable {
					fixable = " [fixable]"
				}
				fmt.Fprintf(stdout, "  remaining %s%s: %s %s %s%s\n",
					in.path, line, f.Severity, f.Rule, f.Message, fixable)
			}
		}
	}

	if *format == "json" {
		if jsonFiles == nil {
			jsonFiles = []jsonFixFile{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(jsonFixOutput{Files: jsonFiles})
	}

	if ioFailed {
		return 2
	}
	if failEnabled && failed {
		return 1
	}
	return 0
}

func writeFileAtomic(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".bwcheck-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
