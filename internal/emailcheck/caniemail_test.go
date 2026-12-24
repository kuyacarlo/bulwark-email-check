package emailcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func analyzeFixtureWithTargets(t *testing.T, name string, targets ...string) Report {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", name)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return AnalyzeWithOptions(src, path, Options{Targets: targets})
}

func TestParseTargets(t *testing.T) {
	cases := []struct {
		in      string
		want    []string
		wantErr bool
	}{
		{in: "", want: []string{"bulwark"}},
		{in: "bulwark", want: []string{"bulwark"}},
		{in: "gmail", want: []string{"gmail"}},
		{in: "GMAIL, outlook", want: []string{"gmail", "outlook"}},
		{in: "icloud", want: []string{"apple-mail"}},
		{in: "office365", want: []string{"outlook"}},
		{in: "all", want: []string{
			"bulwark", "gmail", "outlook", "apple-mail", "yahoo",
			"samsung-email", "thunderbird", "protonmail", "fastmail",
		}},
		{in: "bulwark,gmail", want: []string{"bulwark", "gmail"}},
		{in: "gmx", want: []string{"gmx"}},
		{in: "bogus", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseTargets(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseTargets(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseTargets(%q) error: %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseTargets(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestVersionLessNaturalOrdering(t *testing.T) {
	pairs := [][2]string{
		{"9.0", "10.0"},
		{"2024-04", "2025-04"},
		{"16.50", "16.80"},
		{"14", "14.5"},
	}
	for _, p := range pairs {
		if !versionLess(p[0], p[1]) {
			t.Errorf("versionLess(%q, %q) = false, want true", p[0], p[1])
		}
		if versionLess(p[1], p[0]) {
			t.Errorf("versionLess(%q, %q) = true, want false", p[1], p[0])
		}
	}
}

func TestCleanMinimalPassesAllProviders(t *testing.T) {
	r := analyzeFixtureWithTargets(t, "clean-minimal.html", "all")
	if len(r.Findings) != 0 {
		t.Fatalf("clean fixture should pass all targets, got: %#v", r.Findings)
	}
	if !reflect.DeepEqual(r.Targets, []string{
		"bulwark", "gmail", "outlook", "apple-mail", "yahoo",
		"samsung-email", "thunderbird", "protonmail", "fastmail",
	}) {
		t.Fatalf("unexpected report targets: %v", r.Targets)
	}
}

func TestProviderTargetDefaultUnchanged(t *testing.T) {
	bulwark := analyzeFixture(t, "provider-issues.html")
	explicit := analyzeFixtureWithTargets(t, "provider-issues.html", "bulwark")
	if !reflect.DeepEqual(bulwark.Findings, explicit.Findings) {
		t.Fatalf("default Analyze differs from explicit bulwark target")
	}
	for _, f := range bulwark.Findings {
		if strings.HasPrefix(f.Rule, "C") || strings.HasPrefix(f.Rule, "G") || strings.HasPrefix(f.Rule, "O") {
			t.Fatalf("default target emitted provider finding: %#v", f)
		}
	}
}

func TestProviderFindingsFixture(t *testing.T) {
	r := analyzeFixtureWithTargets(t, "provider-issues.html", "gmail", "outlook", "apple-mail", "yahoo")

	byRule := map[string][]Finding{}
	for _, f := range r.Findings {
		byRule[f.Rule] = append(byRule[f.Rule], f)
	}
	findFeature := func(rule, feature string) *Finding {
		for i := range byRule[rule] {
			if byRule[rule][i].Feature == feature {
				return &byRule[rule][i]
			}
		}
		return nil
	}

	flex := findFeature(RuleCSSSupport, "css-display-flex")
	if flex == nil {
		t.Fatalf("expected C001 for css-display-flex, got %#v", byRule[RuleCSSSupport])
	}
	if !reflect.DeepEqual(flex.Targets, []string{"gmail", "outlook"}) {
		t.Errorf("display:flex targets = %v, want [gmail outlook]", flex.Targets)
	}
	if !strings.Contains(flex.Message, "Outlook (unsupported on Windows, Windows Mail)") {
		t.Errorf("display:flex message missing Outlook platforms: %s", flex.Message)
	}
	if !strings.Contains(flex.Message, "Gmail (partial on Android, iOS)") {
		t.Errorf("display:flex message missing Gmail platforms: %s", flex.Message)
	}
	if flex.Fixable {
		t.Error("provider finding should not be fixable")
	}

	pos := findFeature(RuleCSSSupport, "css-position")
	if pos == nil {
		t.Fatalf("expected C001 for css-position")
	}
	if len(pos.Targets) != 4 {
		t.Errorf("position targets = %v, want all four selected clients", pos.Targets)
	}

	if media := findFeature(RuleCSSSupport, "css-at-media"); media == nil {
		t.Error("expected C001 for @media in <style>")
	}
	if grid := findFeature(RuleCSSSupport, "css-display-grid"); grid == nil {
		t.Error("expected C001 for display:grid inside @media")
	}

	video := findFeature(RuleHTMLSupport, "html-video")
	if video == nil {
		t.Fatalf("expected C002 for <video>, got %#v", byRule[RuleHTMLSupport])
	}
	if !reflect.DeepEqual(video.Targets, []string{"gmail", "outlook", "apple-mail", "yahoo"}) {
		t.Errorf("video targets = %v", video.Targets)
	}
	if style := findFeature(RuleHTMLSupport, "html-style"); style == nil {
		t.Error("expected C002 for <style>")
	}

	outlookBG := findFeature(RuleOutlookBackground, "css-background-image")
	if outlookBG == nil {
		t.Fatalf("expected O001 background-image finding, got %#v", byRule[RuleOutlookBackground])
	}
	if !reflect.DeepEqual(outlookBG.Targets, []string{"outlook"}) {
		t.Errorf("O001 targets = %v", outlookBG.Targets)
	}
	if !strings.Contains(outlookBG.Message, "2 occurrence(s)") {
		t.Errorf("O001 should count body and td background images: %s", outlookBG.Message)
	}
	if g := findFeature(RuleGmailClipping, ""); g != nil {
		t.Error("small fixture should not trigger G001")
	}
}

func TestProviderSelectionExcludesUnselectedTargets(t *testing.T) {
	r := analyzeFixtureWithTargets(t, "provider-issues.html", "apple-mail")
	for _, f := range r.Findings {
		if f.Rule == RuleOutlookBackground || f.Rule == RuleGmailClipping {
			t.Errorf("unexpected %s finding with apple-mail only", f.Rule)
		}
		if f.Rule == RuleCSSSupport && f.Feature == "css-display-flex" {
			t.Errorf("Apple Mail fully supports flex; unexpected finding: %#v", f)
		}
	}
}

func TestOutlookBackgroundVMLFallback(t *testing.T) {
	src := []byte(`<!DOCTYPE html><html><body>
<!--[if mso]><v:rect xmlns:v="urn:schemas-microsoft-com:vml" fill="true" stroke="false"><v:fill type="tile" src="hero.png" /><![endif]-->
<table><tr><td style="background-image: url('hero.png')">hi</td></tr></table>
</body></html>`)
	r := AnalyzeWithOptions(src, "vml.html", Options{Targets: []string{"outlook"}})
	for _, f := range r.Findings {
		if f.Rule == RuleOutlookBackground {
			t.Fatalf("expected VML fallback to suppress O001: %#v", f)
		}
	}
}

func TestGmailClippingHeuristic(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("<!DOCTYPE html><html><body><p>hi</p><!--")
	b.Write(bytes.Repeat([]byte("a"), gmailClippingBytes))
	b.WriteString("--></body></html>")
	src := b.Bytes()

	r := AnalyzeWithOptions(src, "big.html", Options{Targets: []string{"gmail"}})
	found := false
	for _, f := range r.Findings {
		if f.Rule == RuleGmailClipping {
			found = true
			if !reflect.DeepEqual(f.Targets, []string{"gmail"}) {
				t.Errorf("G001 targets = %v", f.Targets)
			}
			if !strings.Contains(f.Message, "102 KB") {
				t.Errorf("G001 message: %s", f.Message)
			}
		}
	}
	if !found {
		t.Fatal("expected G001 for oversized HTML with gmail target")
	}

	r = AnalyzeWithOptions(src, "big.html", Options{Targets: []string{"outlook"}})
	for _, f := range r.Findings {
		if f.Rule == RuleGmailClipping {
			t.Fatal("G001 should only fire for the gmail target")
		}
	}
}

func TestHTMLSupportElementAndAttributes(t *testing.T) {
	src := []byte(`<!DOCTYPE html><html><body>
<table><tr><td><picture><source srcset="a.png 1x"><img src="a.png" srcset="a.png 1x, b.png 2x" alt="a"></picture></td></tr></table>
<input type="checkbox" name="x">
</body></html>`)
	r := AnalyzeWithOptions(src, "html.html", Options{Targets: []string{"gmail", "outlook"}})
	features := map[string]bool{}
	for _, f := range r.Findings {
		if f.Rule == RuleHTMLSupport {
			features[f.Feature] = true
		}
	}
	for _, want := range []string{"html-picture", "html-srcset", "html-input-checkbox"} {
		if !features[want] {
			t.Errorf("missing C002 for %s; got %v", want, features)
		}
	}
}

func TestFixWithOptionsReportsProviderFindings(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "provider-issues.html")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := FixWithOptions(src, Options{Targets: []string{"outlook"}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range res.Remaining {
		if f.Rule == RuleOutlookBackground {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected O001 among remaining findings after fix, got %#v", res.Remaining)
	}
}
