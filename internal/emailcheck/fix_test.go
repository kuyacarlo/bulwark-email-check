package emailcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func fixFixture(t *testing.T, name string) FixResult {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", name)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	res, err := Fix(src)
	if err != nil {
		t.Fatalf("fix fixture %s: %v", name, err)
	}
	return res
}

func TestFixFixtures(t *testing.T) {
	cases := []struct {
		name         string
		remaining    int
		remainingRul string
	}{
		{"outreach-original.html", 0, ""},
		{"outreach-bulwark-safe.html", 0, ""},
		{"org-partnership-original.html", 0, ""},
		{"org-partnership-bulwark-safe.html", 0, ""},
		{"outreach-merged-broken.html", 2, RuleDuplicateLink},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := fixFixture(t, tc.name)
			if len(res.Remaining) != tc.remaining {
				t.Fatalf("remaining = %d, want %d: %#v", len(res.Remaining), tc.remaining, res.Remaining)
			}
			for _, f := range res.Remaining {
				if tc.remainingRul != "" && f.Rule != tc.remainingRul {
					t.Fatalf("unexpected remaining rule %s: %#v", f.Rule, res.Remaining)
				}
			}
			root := parse(t, res.Output)
			for _, n := range elementNodes(root) {
				switch n.Data {
				case "style", "svg", "math", "script", "iframe", "form", "div":
					t.Errorf("fixed output still contains <%s>", n.Data)
				}
				if styleHasDisplayNone(nodeStyle(n)) {
					t.Errorf("fixed output still has display:none on <%s>", n.Data)
				}
			}
			// Re-checking the output must agree with Remaining.
			if got := Analyze(res.Output, "").Findings; len(got) != len(res.Remaining) {
				t.Fatalf("Analyze(fixed) has %d findings, Remaining has %d", len(got), len(res.Remaining))
			}
		})
	}
}

func TestFixIdempotent(t *testing.T) {
	for _, name := range []string{
		"outreach-original.html", "outreach-bulwark-safe.html",
		"org-partnership-original.html", "org-partnership-bulwark-safe.html",
		"outreach-merged-broken.html",
	} {
		t.Run(name, func(t *testing.T) {
			first := fixFixture(t, name)
			second, err := Fix(first.Output)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(first.Output, second.Output) {
				t.Fatal("second fix changed the document (not idempotent)")
			}
			if len(second.Applied) != 0 {
				t.Fatalf("second fix applied changes: %#v", second.Applied)
			}
		})
	}
}

func parse(t *testing.T, src []byte) *html.Node {
	t.Helper()
	root, _, err := parseDocument(src)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFixCleanOutreachButtonsAndMetrics(t *testing.T) {
	res := fixFixture(t, "outreach-bulwark-safe.html")
	root := parse(t, res.Output)

	var buttonCell *html.Node
	for _, n := range elementNodes(root) {
		if isTag(n, "td") && getAttr(n, "bgcolor") == "#F9CA38" {
			buttonCell = n
			break
		}
	}
	if buttonCell == nil {
		t.Fatal("expected a td with bgcolor=#F9CA38 after fix")
	}
	if !hasPadding(nodeStyle(buttonCell)) {
		t.Fatalf("button td lacks padding after fix: %q", nodeStyle(buttonCell))
	}
	anchors := descendantsByTag(buttonCell, "a")
	if len(anchors) != 1 || hasPadding(nodeStyle(anchors[0])) {
		t.Fatalf("anchor should not carry padding after fix: %#v", anchors)
	}

	// Metrics divs became block spans, and the metrics table keeps fixed layout
	// with explicit widths.
	spanCount := 0
	for _, n := range elementNodes(root) {
		if n.Data == "span" && strings.Contains(nodeStyle(n), "display: block") {
			spanCount++
		}
	}
	if spanCount == 0 {
		t.Fatal("expected converted block spans in metrics cells")
	}
	fixedTables := 0
	for _, n := range elementNodes(root) {
		if n.Data == "table" {
			if v, ok := getStyleProp(n, "table-layout"); ok && v == "fixed" {
				fixedTables++
			}
		}
	}
	if fixedTables == 0 {
		t.Fatal("expected at least one fixed-layout table")
	}
}

func TestFixOrgWrapsInlineButtons(t *testing.T) {
	res := fixFixture(t, "org-partnership-bulwark-safe.html")
	root := parse(t, res.Output)

	for _, n := range elementNodes(root) {
		if !isTag(n, "a") {
			continue
		}
		href := getAttr(n, "href")
		text := textContent(n)
		if !strings.Contains(href, "Org%20Partnership") && !strings.Contains(text, "Explore thefreestack.dev") {
			continue
		}
		if !isTag(n.Parent, "td") {
			t.Fatalf("CTA anchor %q not wrapped in td after fix (parent=%s)", href, n.Parent.Data)
		}
		cell := n.Parent
		if !hasPadding(nodeStyle(cell)) {
			t.Fatalf("wrapped button td lacks padding: %q", nodeStyle(cell))
		}
		if !cellHasBackground(cell) && !cellHasBorder(cell) {
			t.Fatalf("wrapped button td lacks background/border: %q", nodeStyle(cell))
		}
		if hasPadding(nodeStyle(n)) {
			t.Fatalf("wrapped anchor still carries padding: %q", nodeStyle(n))
		}
	}
	// Spacer cells were inserted between the wrapped buttons.
	spacers := 0
	for _, n := range elementNodes(root) {
		if isTag(n, "td") && getAttr(n, "width") == "12" {
			spacers++
		}
	}
	if spacers < 1 {
		t.Fatalf("expected spacer cell in wrapped CTA row, got %d", spacers)
	}
}

func TestFixSmallTableLayoutAndAlignment(t *testing.T) {
	src := []byte(`<!DOCTYPE html><html><body>
<table><tr>
<td><div>1,231</div></td>
<td><div>203</div></td>
<td><div>$0.00</div></td>
</tr></table>
</body></html>`)
	before := Analyze(src, "")
	rules := map[string]int{}
	for _, f := range before.Findings {
		rules[f.Rule]++
	}
	for _, rule := range []string{RuleTableLayout, RuleDivInCell, RuleAlignment} {
		if rules[rule] == 0 {
			t.Fatalf("expected %s before fix, got %#v", rule, before.Findings)
		}
	}
	res, err := Fix(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Remaining) != 0 {
		t.Fatalf("remaining after fix: %#v", res.Remaining)
	}
	out := string(res.Output)
	for _, want := range []string{"table-layout: fixed", "width:", "<span", "text-align: left"} {
		if !strings.Contains(out, want) {
			t.Errorf("fixed output missing %q:\n%s", want, out)
		}
	}
}

func TestFixAdjacentButtonSpacer(t *testing.T) {
	src := []byte(`<!DOCTYPE html><html><body>
<table width="600"><tr>
<td align="center" style="background-color: #F9CA38; padding: 12px 22px; text-align: center;"><a href="https://a.example/">A</a></td>
<td align="center" style="background-color: #1A2138; padding: 12px 22px; text-align: center;"><a href="https://b.example/">B</a></td>
</tr></table>
</body></html>`)
	before := Analyze(src, "")
	foundSpacer := false
	for _, f := range before.Findings {
		if f.Rule == RuleButtonSpacer {
			foundSpacer = true
		}
	}
	if !foundSpacer {
		t.Fatalf("expected B007 before fix: %#v", before.Findings)
	}
	res, err := Fix(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Remaining) != 0 {
		t.Fatalf("remaining after fix: %#v", res.Remaining)
	}
	if !strings.Contains(string(res.Output), `width="12"`) {
		t.Fatalf("spacer cell not inserted:\n%s", res.Output)
	}
}

func TestFixMalformedNormalizes(t *testing.T) {
	src := []byte(`<!DOCTYPE html><html><body><table><tr><td>Hi`)
	before := Analyze(src, "")
	if len(before.Findings) == 0 {
		t.Fatal("expected malformed HTML findings")
	}
	res, err := Fix(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Remaining) != 0 {
		t.Fatalf("remaining after fix: %#v", res.Remaining)
	}
	if !strings.Contains(string(res.Output), "</table>") {
		t.Fatalf("expected repaired closing table:\n%s", res.Output)
	}
}
