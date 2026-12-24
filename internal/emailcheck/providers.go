package emailcheck

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

const gmailClippingBytes = 102 * 1024 // ~102 KB; Gmail clips messages above this size

type featureRef struct {
	slug  string
	label string
}

type featureUse struct {
	label string
	line  int
	count int
}

var cssAtRuleRe = regexp.MustCompile(`(?i)@(?:-webkit-)?(font-face|import|media|supports|keyframes)\b`)

var cssAtRuleRefs = map[string]featureRef{
	"font-face": {slug: "css-at-font-face", label: "@font-face"},
	"import":    {slug: "css-at-import", label: "@import"},
	"media":     {slug: "css-at-media", label: "@media"},
	"supports":  {slug: "css-at-supports", label: "@supports"},
	"keyframes": {slug: "css-at-keyframes", label: "@keyframes"},
}

// cssPropertyRefs maps simple CSS properties to caniemail feature slugs.
var cssPropertyRefs = map[string]featureRef{
	"position":                   {slug: "css-position", label: "position"},
	"transform":                  {slug: "css-transform", label: "transform"},
	"transition":                 {slug: "css-transition", label: "transition"},
	"transition-property":        {slug: "css-transition", label: "transition"},
	"transition-duration":        {slug: "css-transition", label: "transition"},
	"animation":                  {slug: "css-animation", label: "animation"},
	"animation-name":             {slug: "css-animation", label: "animation"},
	"animation-duration":         {slug: "css-animation", label: "animation"},
	"opacity":                    {slug: "css-opacity", label: "opacity"},
	"box-shadow":                 {slug: "css-box-shadow", label: "box-shadow"},
	"text-shadow":                {slug: "css-text-shadow", label: "text-shadow"},
	"border-radius":              {slug: "css-border-radius", label: "border-radius"},
	"border-top-left-radius":     {slug: "css-border-radius", label: "border-radius"},
	"border-top-right-radius":    {slug: "css-border-radius", label: "border-radius"},
	"border-bottom-left-radius":  {slug: "css-border-radius", label: "border-radius"},
	"border-bottom-right-radius": {slug: "css-border-radius", label: "border-radius"},
	"border-start-start-radius":  {slug: "css-border-radius-logical", label: "logical border-radius"},
	"border-start-end-radius":    {slug: "css-border-radius-logical", label: "logical border-radius"},
	"border-end-start-radius":    {slug: "css-border-radius-logical", label: "logical border-radius"},
	"border-end-end-radius":      {slug: "css-border-radius-logical", label: "logical border-radius"},
	"filter":                     {slug: "css-filter", label: "filter"},
	"backdrop-filter":            {slug: "css-backdrop-filter", label: "backdrop-filter"},
	"clip-path":                  {slug: "css-clip-path", label: "clip-path"},
	"mask-image":                 {slug: "css-mask-image", label: "mask-image"},
	"mix-blend-mode":             {slug: "css-mix-blend-mode", label: "mix-blend-mode"},
	"background-blend-mode":      {slug: "css-background-blend-mode", label: "background-blend-mode"},
	"z-index":                    {slug: "css-z-index", label: "z-index"},
	"aspect-ratio":               {slug: "css-aspect-ratio", label: "aspect-ratio"},
	"object-fit":                 {slug: "css-object-fit", label: "object-fit"},
	"object-position":            {slug: "css-object-position", label: "object-position"},
	"text-overflow":              {slug: "css-text-overflow", label: "text-overflow"},
	"word-break":                 {slug: "css-word-break", label: "word-break"},
	"overflow-wrap":              {slug: "css-overflow-wrap", label: "overflow-wrap"},
	"word-wrap":                  {slug: "css-word-wrap", label: "word-wrap"},
	"hyphens":                    {slug: "css-hyphens", label: "hyphens"},
	"gap":                        {slug: "css-gap", label: "gap"},
	"row-gap":                    {slug: "css-gap", label: "gap"},
	"column-gap":                 {slug: "css-gap", label: "gap"},
	"flex-direction":             {slug: "css-flex-direction", label: "flex-direction"},
	"flex-wrap":                  {slug: "css-flex-wrap", label: "flex-wrap"},
	"justify-content":            {slug: "css-justify-content", label: "justify-content"},
	"align-items":                {slug: "css-align-items", label: "align-items"},
	"flex":                       {slug: "css-display-flex", label: "flexbox (flex)"},
	"flex-flow":                  {slug: "css-display-flex", label: "flexbox (flex-flow)"},
	"flex-grow":                  {slug: "css-display-flex", label: "flexbox (flex-grow)"},
	"flex-shrink":                {slug: "css-display-flex", label: "flexbox (flex-shrink)"},
	"flex-basis":                 {slug: "css-display-flex", label: "flexbox (flex-basis)"},
	"grid-template":              {slug: "css-grid-template", label: "grid-template"},
	"grid-template-columns":      {slug: "css-grid-template", label: "grid-template-columns"},
	"grid-template-rows":         {slug: "css-grid-template", label: "grid-template-rows"},
	"grid-template-areas":        {slug: "css-grid-template", label: "grid-template-areas"},
	"visibility":                 {slug: "css-visibility", label: "visibility"},
	"outline":                    {slug: "css-outline", label: "outline"},
	"writing-mode":               {slug: "css-writing-mode", label: "writing-mode"},
	"user-select":                {slug: "css-user-select", label: "user-select"},
	"text-align-last":            {slug: "css-text-align-last", label: "text-align-last"},
	"text-decoration":            {slug: "css-text-decoration", label: "text-decoration"},
	"text-underline-offset":      {slug: "css-text-underline-offset", label: "text-underline-offset"},
	"font-stretch":               {slug: "css-font-stretch", label: "font-stretch"},
	"font-feature-settings":      {slug: "css-font", label: "font-feature-settings"},
	"font-variation-settings":    {slug: "css-font", label: "font-variation-settings"},
	"shape-outside":              {slug: "css-shape-outside", label: "shape-outside"},
}

var cssGradientRefs = []featureRef{
	{slug: "css-linear-gradient", label: "linear-gradient()"},
	{slug: "css-radial-gradient", label: "radial-gradient()"},
	{slug: "css-conic-gradient", label: "conic-gradient()"},
}

// cssFeaturesForDecl maps one CSS declaration to zero or more caniemail
// features. Value-based matchers (flex/grid displays, gradients, vars) are
// checked alongside the property map.
func cssFeaturesForDecl(prop, value string) []featureRef {
	prop = strings.ToLower(strings.TrimSpace(prop))
	val := strings.ToLower(strings.TrimSpace(value))
	norm := strings.TrimSpace(strings.ReplaceAll(val, "!important", ""))

	var out []featureRef
	seen := map[string]bool{}
	add := func(ref featureRef) {
		if ref.slug == "" || seen[ref.slug] {
			return
		}
		seen[ref.slug] = true
		out = append(out, ref)
	}

	if strings.HasPrefix(prop, "--") || strings.Contains(norm, "var(") {
		add(featureRef{slug: "css-variables", label: "CSS variables (var())"})
	}
	for _, g := range cssGradientRefs {
		name := strings.TrimSuffix(g.label, "()") + "("
		if strings.Contains(norm, name) {
			add(g)
		}
	}
	switch prop {
	case "display":
		fields := strings.Fields(norm)
		switch {
		case len(fields) > 0 && (fields[0] == "flex" || fields[0] == "inline-flex"):
			add(featureRef{slug: "css-display-flex", label: "display: flex"})
		case len(fields) > 0 && (fields[0] == "grid" || fields[0] == "inline-grid"):
			add(featureRef{slug: "css-display-grid", label: "display: grid"})
		}
	default:
		if ref, ok := cssPropertyRefs[prop]; ok {
			add(ref)
		}
	}
	return out
}

func addFeatureUse(uses map[string]*featureUse, order *[]string, slug, label string, line int) {
	if u, ok := uses[slug]; ok {
		u.count++
		return
	}
	uses[slug] = &featureUse{label: label, line: line, count: 1}
	*order = append(*order, slug)
}

// collectCSSUses finds inline style declarations and <style> block content.
func collectCSSUses(root *html.Node, lines map[*html.Node]int) (map[string]*featureUse, []string) {
	uses := map[string]*featureUse{}
	var order []string
	addDecls := func(style string, line int) {
		for _, d := range parseStyle(style) {
			for _, ref := range cssFeaturesForDecl(d.Prop, d.Value) {
				addFeatureUse(uses, &order, ref.slug, ref.label, line)
			}
		}
	}
	for _, n := range elementNodes(root) {
		line := lines[n]
		if style := getAttr(n, "style"); style != "" {
			addDecls(style, line)
		}
		if n.Data == "style" {
			raw := textContent(n)
			for _, m := range cssAtRuleRe.FindAllStringSubmatch(raw, -1) {
				key := strings.ToLower(m[1])
				if ref, ok := cssAtRuleRefs[key]; ok {
					addFeatureUse(uses, &order, ref.slug, ref.label, line)
				}
			}
			for _, m := range cssRuleBlockRe.FindAllStringSubmatch(raw, -1) {
				addDecls(m[2], line)
			}
		}
	}
	return uses, order
}

var htmlTagFeatures = map[string]string{
	"video":    "html-video",
	"audio":    "html-audio",
	"picture":  "html-picture",
	"svg":      "html-svg",
	"object":   "html-object",
	"form":     "html-form",
	"select":   "html-select",
	"textarea": "html-textarea",
	"dialog":   "html-dialog",
	"marquee":  "html-marquee",
	"meter":    "html-meter",
	"progress": "html-progress",
	"ruby":     "html-ruby",
	"base":     "html-base",
	"link":     "html-link",
	"style":    "html-style",
}

var htmlInputTypeFeatures = map[string]string{
	"checkbox": "html-input-checkbox",
	"radio":    "html-input-radio",
	"hidden":   "html-input-hidden",
	"reset":    "html-input-reset",
	"submit":   "html-input-submit",
	"text":     "html-input-text",
}

func htmlFeatureRefsForNode(n *html.Node) []featureRef {
	var out []featureRef
	if slug, ok := htmlTagFeatures[n.Data]; ok {
		out = append(out, featureRef{slug: slug, label: "<" + n.Data + ">"})
	}
	if n.Data == "input" {
		typ := strings.ToLower(strings.TrimSpace(getAttr(n, "type")))
		slug, ok := htmlInputTypeFeatures[typ]
		if !ok {
			slug = "html-input-text"
		}
		label := "<input>"
		if typ != "" {
			label = "<input type=\"" + typ + "\">"
		}
		out = append(out, featureRef{slug: slug, label: label})
	}
	if n.Data == "img" || n.Data == "source" {
		if strings.TrimSpace(getAttr(n, "srcset")) != "" {
			out = append(out, featureRef{slug: "html-srcset", label: "srcset attribute"})
		}
	}
	if hasAttr(n, "popover") {
		out = append(out, featureRef{slug: "html-popover", label: "popover attribute"})
	}
	if hasAttr(n, "loading") {
		out = append(out, featureRef{slug: "html-loading-attribute", label: "loading attribute"})
	}
	return out
}

func collectHTMLUses(root *html.Node, lines map[*html.Node]int) (map[string]*featureUse, []string) {
	uses := map[string]*featureUse{}
	var order []string
	for _, n := range elementNodes(root) {
		for _, ref := range htmlFeatureRefsForNode(n) {
			addFeatureUse(uses, &order, ref.slug, ref.label, lines[n])
		}
	}
	return uses, order
}

// analyzeProviders runs email-client compatibility checks for the selected
// caniemail clients.
func analyzeProviders(src []byte, root *html.Node, lines map[*html.Node]int, clients []string) []Finding {
	var findings []Finding

	cssUses, cssOrder := collectCSSUses(root, lines)
	for _, slug := range cssOrder {
		f := caniEmailFeatureFor(slug)
		if f == nil {
			continue
		}
		problems := describeSupportProblems(f, clients)
		if problems == "" {
			continue
		}
		use := cssUses[slug]
		label := use.label
		if use.count > 1 {
			label = fmt.Sprintf("%s (used %d times)", label, use.count)
		}
		findings = append(findings, Finding{
			Rule:     RuleCSSSupport,
			Severity: SeverityWarning,
			Line:     use.line,
			Message:  fmt.Sprintf("%s has limited email-client support: %s [caniemail: %s]", label, problems, slug),
			Fixable:  false,
			Targets:  affectedClients(f, clients),
			Feature:  slug,
		})
	}

	htmlUses, htmlOrder := collectHTMLUses(root, lines)
	for _, slug := range htmlOrder {
		f := caniEmailFeatureFor(slug)
		if f == nil {
			continue
		}
		problems := describeSupportProblems(f, clients)
		if problems == "" {
			continue
		}
		use := htmlUses[slug]
		label := use.label
		if use.count > 1 {
			label = fmt.Sprintf("%s (used %d times)", label, use.count)
		}
		findings = append(findings, Finding{
			Rule:     RuleHTMLSupport,
			Severity: SeverityWarning,
			Line:     use.line,
			Message:  fmt.Sprintf("%s has limited email-client support: %s [caniemail: %s]", label, problems, slug),
			Fixable:  false,
			Targets:  affectedClients(f, clients),
			Feature:  slug,
		})
	}

	if containsString(clients, "gmail") && len(src) > gmailClippingBytes {
		findings = append(findings, Finding{
			Rule:     RuleGmailClipping,
			Severity: SeverityWarning,
			Message: fmt.Sprintf(
				"HTML source is %.1f KB (%d bytes), above Gmail's ~102 KB clipping threshold; Gmail may clip the message with a \"View entire message\" link (heuristic based on HTML size)",
				float64(len(src))/1024, len(src)),
			Fixable: false,
			Targets: []string{"gmail"},
		})
	}

	if containsString(clients, "outlook") {
		if finder, ok := outlookBackgroundFinding(string(src), root, lines); ok {
			findings = append(findings, finder)
		}
	}

	return findings
}

var vmlBackgroundRe = regexp.MustCompile(`(?i)<v:(?:rect|fill|background)\b`)

func usesBackgroundImageURL(prop, value string) bool {
	prop = strings.ToLower(strings.TrimSpace(prop))
	val := strings.ToLower(strings.TrimSpace(value))
	if !strings.Contains(val, "url(") {
		return false
	}
	return prop == "background-image" || prop == "background"
}

func outlookBackgroundFinding(src string, root *html.Node, lines map[*html.Node]int) (Finding, bool) {
	// A VML fallback anywhere in the document satisfies the heuristic; precise
	// per-element matching is left to a real rendering test.
	if vmlBackgroundRe.MatchString(src) {
		return Finding{}, false
	}
	count := 0
	firstLine := 0
	note := func(style string, line int) {
		for _, d := range parseStyle(style) {
			if usesBackgroundImageURL(d.Prop, d.Value) {
				count++
				if firstLine == 0 {
					firstLine = line
				}
			}
		}
	}
	for _, n := range elementNodes(root) {
		if style := getAttr(n, "style"); style != "" {
			note(style, lines[n])
		}
		if n.Data == "style" {
			for _, m := range cssRuleBlockRe.FindAllStringSubmatch(textContent(n), -1) {
				note(m[2], lines[n])
			}
		}
	}
	if count == 0 {
		return Finding{}, false
	}
	return Finding{
		Rule:     RuleOutlookBackground,
		Severity: SeverityWarning,
		Line:     firstLine,
		Message: fmt.Sprintf(
			"CSS background-image (%d occurrence(s)) is ignored by Outlook on Windows desktop; add a VML <v:rect>/<v:fill> fallback or accept a missing background [caniemail: css-background-image]",
			count),
		Fixable: false,
		Targets: []string{"outlook"},
		Feature: "css-background-image",
	}, true
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
