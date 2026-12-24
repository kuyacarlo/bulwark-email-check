package emailcheck

import (
	"os"
	"path/filepath"
	"testing"
)

func analyzeFixture(t *testing.T, name string) Report {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", name)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return Analyze(src, path)
}

func rulesOf(r Report) map[string]int {
	out := map[string]int{}
	for _, f := range r.Findings {
		out[f.Rule]++
	}
	return out
}

func TestCleanMinimalPasses(t *testing.T) {
	r := analyzeFixture(t, "clean-minimal.html")
	if len(r.Findings) != 0 {
		t.Fatalf("clean fixture has findings: %#v", r.Findings)
	}
}

func TestOutreachOriginalFindings(t *testing.T) {
	r := analyzeFixture(t, "outreach-original.html")
	rules := rulesOf(r)
	if rules[RuleForbiddenElement] == 0 {
		t.Fatal("expected forbidden element finding (<style>/<svg>)")
	}
	foundSVG := false
	for _, f := range r.Findings {
		if f.Rule == RuleForbiddenElement && f.Severity == SeverityError && f.Line == 59 && contains(f.Message, "inline <svg>") {
			foundSVG = true
		}
	}
	if !foundSVG {
		t.Fatalf("expected inline <svg> error at line 59, got %#v", r.Findings)
	}
	for _, rule := range []string{RuleHiddenElement, RuleAlignment, RuleTableLayout, RuleDivInCell} {
		if rules[rule] == 0 {
			t.Errorf("expected %s finding in original outreach template; rules=%v", rule, rules)
		}
	}
	if rules[RuleMalformedHTML] != 0 {
		t.Errorf("original outreach template should be well-formed, got %v", rules)
	}
}

func TestOutreachBulwarkSafeStillHasWarnings(t *testing.T) {
	r := analyzeFixture(t, "outreach-bulwark-safe.html")
	errs, _ := r.Counts()
	rules := rulesOf(r)
	if errs != 0 {
		t.Fatalf("expected no errors in clean outreach file, got %v", r.Findings)
	}
	if rules[RuleMalformedHTML] != 0 {
		t.Fatalf("expected well-formed HTML, got %v", rules)
	}
	// Even the "Bulwark-safe" no-suffix file still contains a <style> block,
	// <div> metrics, and padding on button <a>s.
	for _, rule := range []string{RuleForbiddenElement, RuleDivInCell, RuleButtonStyles, RuleAlignment} {
		if rules[rule] == 0 {
			t.Errorf("expected %s warning in clean outreach file; rules=%v", rule, rules)
		}
	}
}

func TestOutreachMergedBrokenFindings(t *testing.T) {
	r := analyzeFixture(t, "outreach-merged-broken.html")
	errs, _ := r.Counts()
	rules := rulesOf(r)
	if errs == 0 || rules[RuleMalformedHTML] == 0 {
		t.Fatalf("expected B008 structural error in merged file, got %#v", r.Findings)
	}
	if rules[RuleDuplicateLink] != 2 {
		t.Fatalf("expected 2 duplicate CTA links, got %v (%#v)", rules[RuleDuplicateLink], r.Findings)
	}
}

func TestOrgPartnershipFindings(t *testing.T) {
	orig := analyzeFixture(t, "org-partnership-original.html")
	rules := rulesOf(orig)
	if rules[RuleMalformedHTML] == 0 {
		t.Fatal("expected unclosed header tags in org original template")
	}
	for _, rule := range []string{RuleHiddenElement, RuleAlignment, RuleTableLayout, RuleDivInCell, RuleButtonStyles} {
		if rules[rule] == 0 {
			t.Errorf("expected %s finding in org original template; rules=%v", rule, rules)
		}
	}

	clean := analyzeFixture(t, "org-partnership-bulwark-safe.html")
	cleanRules := rulesOf(clean)
	errs, _ := clean.Counts()
	if errs != 0 || cleanRules[RuleMalformedHTML] != 0 {
		t.Fatalf("org bulwark-safe file should have no errors/structural findings: %#v", clean.Findings)
	}
	if cleanRules[RuleButtonStyles] == 0 {
		t.Error("org bulwark-safe file still has buttons styled on <a> inside <p>")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
