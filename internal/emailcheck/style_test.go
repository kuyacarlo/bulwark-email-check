package emailcheck

import (
	"strings"
	"testing"
)

func TestParseStyleAndSetRemove(t *testing.T) {
	style := "font-family: 'Red Hat Display', Arial; background-color: rgb(249, 202, 56); padding: 12px 22px"
	if v, ok := getStyleValue(style, "background-color"); !ok || v != "rgb(249, 202, 56)" {
		t.Fatalf("get background-color = %q, %v", v, ok)
	}
	if v, ok := getStyleValue(style, "font-family"); !ok || v != "'Red Hat Display', Arial" {
		t.Fatalf("get font-family = %q, %v", v, ok)
	}
	updated := setStyleValue(style, "padding", "10px")
	if v, _ := getStyleValue(updated, "padding"); v != "10px" {
		t.Fatalf("updated padding = %q", v)
	}
	if got := formatStyle(parseStyle(updated)); !strings.Contains(got, "font-family: 'Red Hat Display', Arial;") {
		t.Fatalf("formatStyle lost quotes/parentheses: %q", got)
	}
	removed := removeStyleValue(updated, "background-color")
	if _, ok := getStyleValue(removed, "background-color"); ok {
		t.Fatalf("background-color still present: %q", removed)
	}
}

func TestStyleHelpers(t *testing.T) {
	if !styleHasDisplayNone("color: red; display: none !important") {
		t.Fatal("expected display:none detection")
	}
	if styleHasDisplayNone("display: block") {
		t.Fatal("display:block misdetected as none")
	}
	if got := normalizeAlignValue("center !important"); got != "center" {
		t.Fatalf("normalizeAlignValue = %q", got)
	}
	if got := normalizeAlignValue("start"); got != "left" {
		t.Fatalf("start -> %q, want left", got)
	}
	if got := extractBackground("background-color: #F9CA38 !important"); got != "#F9CA38" {
		t.Fatalf("extractBackground = %q", got)
	}
	if got := extractBackground("background: url(x.png)"); got != "" {
		t.Fatalf("url background should not become bgcolor: %q", got)
	}
	hidden := parseHiddenClasses(`@media (max-width: 600px) { .preheader { display:none !important; } } .show { display: block; }`)
	if !hidden["preheader"] || hidden["show"] {
		t.Fatalf("hidden classes = %#v", hidden)
	}
}
