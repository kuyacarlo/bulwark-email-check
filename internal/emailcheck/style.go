package emailcheck

import (
	"regexp"
	"strings"
)

type styleDecl struct {
	Prop  string
	Value string
}

// splitStyleDecls splits a style attribute on top-level semicolons, respecting
// quotes and parentheses so url(data:...) and rgb(...) stay intact.
func splitStyleDecls(s string) []string {
	var parts []string
	var b strings.Builder
	depth := 0
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			b.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(r)
		case r == '(':
			depth++
			b.WriteRune(r)
		case r == ')':
			if depth > 0 {
				depth--
			}
			b.WriteRune(r)
		case r == ';' && depth == 0:
			parts = append(parts, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	if strings.TrimSpace(b.String()) != "" {
		parts = append(parts, b.String())
	}
	return parts
}

func parseStyle(s string) []styleDecl {
	var out []styleDecl
	for _, part := range splitStyleDecls(s) {
		i := strings.IndexByte(part, ':')
		if i <= 0 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(part[:i]))
		val := strings.TrimSpace(part[i+1:])
		if prop == "" || val == "" {
			continue
		}
		out = append(out, styleDecl{Prop: prop, Value: val})
	}
	return out
}

func formatStyle(decls []styleDecl) string {
	if len(decls) == 0 {
		return ""
	}
	parts := make([]string, 0, len(decls))
	for _, d := range decls {
		if d.Prop == "" || d.Value == "" {
			continue
		}
		parts = append(parts, d.Prop+": "+d.Value)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + ";"
}

func getStyleValue(style, prop string) (string, bool) {
	prop = strings.ToLower(prop)
	var val string
	found := false
	for _, d := range parseStyle(style) {
		if d.Prop == prop {
			val = d.Value
			found = true
		}
	}
	return val, found
}

func setStyleValue(style, prop, value string) string {
	prop = strings.ToLower(prop)
	decls := parseStyle(style)
	for i := range decls {
		if decls[i].Prop == prop {
			decls[i].Value = value
			return formatStyle(decls)
		}
	}
	decls = append(decls, styleDecl{Prop: prop, Value: value})
	return formatStyle(decls)
}

func removeStyleValue(style, prop string) string {
	prop = strings.ToLower(prop)
	decls := parseStyle(style)
	kept := decls[:0]
	for _, d := range decls {
		if d.Prop != prop {
			kept = append(kept, d)
		}
	}
	return formatStyle(kept)
}

func styleHasDisplayNone(style string) bool {
	v, ok := getStyleValue(style, "display")
	if !ok {
		return false
	}
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimSpace(strings.TrimSuffix(v, "!important"))
	return v == "none"
}

// normalizeAlignValue turns an align attribute or text-align value into one of
// left, center, right, justify (or "" when unrecognized).
func normalizeAlignValue(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if i := strings.Index(v, "!"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	fields := strings.Fields(v)
	if len(fields) == 0 {
		return ""
	}
	switch fields[0] {
	case "left", "center", "right", "justify":
		return fields[0]
	case "start":
		return "left"
	case "end":
		return "right"
	default:
		return ""
	}
}

func cssTextAlign(style string) string {
	v, ok := getStyleValue(style, "text-align")
	if !ok {
		return ""
	}
	return normalizeAlignValue(v)
}

func cleanColorValue(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.Index(strings.ToLower(v), "!important"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	low := strings.ToLower(v)
	if v == "" || low == "none" || low == "transparent" || strings.Contains(low, "url(") || strings.Contains(low, "gradient(") {
		return ""
	}
	return v
}

func extractBackground(style string) string {
	if v, ok := getStyleValue(style, "background-color"); ok {
		if c := cleanColorValue(v); c != "" {
			return c
		}
	}
	if v, ok := getStyleValue(style, "background"); ok {
		if c := cleanColorValue(v); c != "" {
			// A background shorthand with multiple tokens is not safe to copy
			// into bgcolor; only accept a single token or a function value.
			if !strings.ContainsAny(c, " \t") || strings.HasPrefix(strings.ToLower(c), "rgb") {
				return c
			}
		}
	}
	return ""
}

func hasBackground(style string) bool {
	if c := extractBackground(style); c != "" {
		return true
	}
	if v, ok := getStyleValue(style, "background"); ok {
		return cleanColorValue(v) != "" || strings.Contains(strings.ToLower(v), "url(") || strings.Contains(strings.ToLower(v), "gradient(")
	}
	return false
}

func hasPadding(style string) bool {
	for _, p := range []string{"padding", "padding-top", "padding-right", "padding-bottom", "padding-left"} {
		if _, ok := getStyleValue(style, p); ok {
			return true
		}
	}
	return false
}

func hasBorder(style string) bool {
	for _, p := range []string{"border", "border-top", "border-right", "border-bottom", "border-left"} {
		if v, ok := getStyleValue(style, p); ok {
			low := strings.ToLower(strings.TrimSpace(v))
			if low != "" && low != "0" && low != "none" && low != "0px" {
				return true
			}
		}
	}
	return false
}

var cssRuleBlockRe = regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
var cssClassTokenRe = regexp.MustCompile(`\.([A-Za-z_][A-Za-z0-9_-]*)`)

// parseHiddenClasses finds class names whose CSS rule sets display:none.
func parseHiddenClasses(css string) map[string]bool {
	hidden := map[string]bool{}
	for _, m := range cssRuleBlockRe.FindAllStringSubmatch(css, -1) {
		selector, body := m[1], m[2]
		if !styleHasDisplayNone(body) {
			continue
		}
		for _, cm := range cssClassTokenRe.FindAllStringSubmatch(selector, -1) {
			hidden[cm[1]] = true
		}
	}
	return hidden
}
