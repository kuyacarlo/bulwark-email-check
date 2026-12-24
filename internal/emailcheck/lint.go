package emailcheck

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

var forbiddenBodyElements = map[string]bool{
	"svg": true, "math": true, "script": true, "iframe": true, "object": true,
	"embed": true, "form": true, "input": true, "button": true,
	"meta": true, "link": true, "base": true,
}

// Analyze verifies src for Bulwark-safety and returns all findings for path.
func Analyze(src []byte, path string) Report {
	return AnalyzeWithOptions(src, path, Options{})
}

// AnalyzeWithOptions verifies src against the requested target profiles.
// With no targets it behaves like Analyze (Bulwark only).
func AnalyzeWithOptions(src []byte, path string, opts Options) Report {
	bulwark, clients := resolveTargets(opts.Targets)
	report := Report{Path: path, Findings: []Finding{}}
	if len(opts.Targets) > 0 {
		report.Targets = resolvedTargetIDs(bulwark, clients)
	}

	// Structural validity matters for every target.
	report.Findings = append(report.Findings, checkStructure(src)...)

	root, lines, err := parseDocument(src)
	if err != nil {
		report.Findings = append(report.Findings, Finding{
			Rule: RuleMalformedHTML, Severity: SeverityError,
			Message: "could not parse HTML: " + err.Error(), Fixable: false,
		})
		sortFindings(report.Findings)
		return report
	}

	if bulwark {
		report.Findings = append(report.Findings, analyzeBulwark(root, lines)...)
	}
	if len(clients) > 0 {
		report.Findings = append(report.Findings, analyzeProviders(src, root, lines, clients)...)
	}
	sortFindings(report.Findings)
	return report
}

func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		li, lj := findings[i].Line, findings[j].Line
		if li == 0 {
			li = 1 << 30
		}
		if lj == 0 {
			lj = 1 << 30
		}
		return li < lj
	})
}

func resolvedTargetIDs(bulwark bool, clients []string) []string {
	var out []string
	if bulwark {
		out = append(out, "bulwark")
	}
	return append(out, clients...)
}

func analyzeBulwark(root *html.Node, lines map[*html.Node]int) []Finding {
	findings := []Finding{}
	// Collect hidden classes from all <style> blocks before we reason about
	// hidden elements.
	hiddenClasses := map[string]bool{}
	for _, n := range elementNodes(root) {
		if n.Data == "style" {
			for k := range parseHiddenClasses(textContent(n)) {
				hiddenClasses[k] = true
			}
		}
	}

	add := func(rule string, sev Severity, line int, fixable bool, format string, args ...any) {
		findings = append(findings, Finding{
			Rule: rule, Severity: sev, Line: line, Fixable: fixable,
			Message: fmt.Sprintf(format, args...),
		})
	}

	nodes := elementNodes(root)
	for _, n := range nodes {
		inBody := hasAncestorTag(n, "body")
		inHead := hasAncestorTag(n, "head")
		line := lines[n]

		// B001: forbidden / stripped elements.
		if n.Data == "style" {
			add(RuleForbiddenElement, SeverityWarning, line, true,
				"<style> block is stripped by Bulwark's sanitizer/editor; inline critical CSS or accept the loss of responsive rules")
		} else if inBody && forbiddenBodyElements[n.Data] {
			if n.Data == "svg" {
				add(RuleForbiddenElement, SeverityError, line, true,
					"inline <svg> is stripped by Bulwark's sanitizer; replace it with a hosted <img> URL or an HTML badge")
			} else {
				add(RuleForbiddenElement, SeverityError, line, true,
					"<%s> is stripped by Bulwark's sanitizer; remove it from the email body", n.Data)
			}
		}
		if inHead {
			continue
		}

		// B002: hidden elements (preheader).
		if inBody && n.Data != "style" && n.Data != "script" &&
			!hasHiddenAncestor(n, hiddenClasses) && isHiddenElement(n, hiddenClasses) {
			text := snippet(meaningfulText(n), 50)
			if text == "" {
				text = "(empty)"
			}
			add(RuleHiddenElement, SeverityWarning, line, true,
				"hidden element (display:none) becomes visible in Bulwark's rich editor: %q; remove the hidden preheader/content", text)
		}

		// B005: <div> inside table cells.
		if inBody && n.Data == "div" && hasAncestorTag(n, "td", "th") {
			add(RuleDivInCell, SeverityWarning, line, true,
				"<div> inside a table cell loses wrapper styles in Bulwark's rich-text schema; use <span style=\"display: block\"> + <br>")
		}

		// B003: alignment on cells and text blocks.
		if inBody {
			switch n.Data {
			case "td", "th":
				if isSpacerCell(n) || meaningfulText(n) == "" {
					break
				}
				attrAlign := normalizeAlignValue(getAttr(n, "align"))
				cssAlign := cssTextAlign(nodeStyle(n))
				switch {
				case attrAlign == "" && cssAlign == "":
					add(RuleAlignment, SeverityWarning, line, true,
						"<%s> has no explicit align/text-align and can be centered by Bulwark's editor; set align=\"left\" and text-align: left", n.Data)
				case attrAlign == "":
					add(RuleAlignment, SeverityWarning, line, true,
						"<%s> has text-align: %s but no align attribute; add align=\"%s\"", n.Data, cssAlign, cssAlign)
				case cssAlign == "":
					add(RuleAlignment, SeverityWarning, line, true,
						"<%s> has align=\"%s\" but no CSS text-align; add text-align: %s", n.Data, attrAlign, attrAlign)
				case attrAlign != cssAlign:
					add(RuleAlignment, SeverityWarning, line, true,
						"<%s> align=\"%s\" disagrees with CSS text-align: %s; make them match", n.Data, attrAlign, cssAlign)
				}
			case "p", "h1", "h2", "h3", "h4", "h5", "h6":
				if cssTextAlign(nodeStyle(n)) == "" {
					add(RuleAlignment, SeverityWarning, line, true,
						"<%s> has no explicit text-align; Bulwark's editor can re-center inherited text — add text-align explicitly", n.Data)
				}
			}
		}

		// B006: button styles on <a>.
		if inBody && isStyledButtonAnchor(n) {
			checkButtonAnchor(n, lines, add)
		}
	}

	// B007: adjacent button cells.
	for _, n := range nodes {
		if n.Data != "tr" || !hasAncestorTag(n, "body") {
			continue
		}
		var cells []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isTag(c, "td", "th") {
				cells = append(cells, c)
			}
		}
		for i := 0; i+1 < len(cells); i++ {
			if isButtonCell(cells[i]) && isButtonCell(cells[i+1]) {
				add(RuleButtonSpacer, SeverityWarning, lines[cells[i+1]], true,
					"adjacent button cells have no spacer between them; insert <td width=\"12\">&nbsp;</td> so the buttons do not glue together")
			}
		}
	}

	// B004: multi-column table layout.
	for _, n := range nodes {
		if n.Data != "table" || !hasAncestorTag(n, "body") {
			continue
		}
		maxCols, missingFixed, missingWidths := tableLayoutStatus(n)
		if maxCols < 3 || (!missingFixed && missingWidths == 0) {
			continue
		}
		var parts []string
		if missingFixed {
			parts = append(parts, "lacks table-layout: fixed")
		}
		if missingWidths > 0 {
			parts = append(parts, fmt.Sprintf("%d cell(s) lack an explicit width", missingWidths))
		}
		add(RuleTableLayout, SeverityWarning, lines[n], true,
			"multi-column table (%d columns) %s; add table-layout: fixed and explicit widths so rich-text normalization cannot shrink columns",
			maxCols, strings.Join(parts, " and "))
	}

	// B009: duplicate CTA buttons / links (symptom of merged paste).
	dupes := map[string][]*html.Node{}
	var order []string
	for _, n := range nodes {
		if n.Data != "a" || !hasAncestorTag(n, "body") || !isCTAButtonAnchor(n) {
			continue
		}
		href := strings.TrimSpace(getAttr(n, "href"))
		text := strings.Join(strings.Fields(textContent(n)), " ")
		if href == "" || text == "" {
			continue
		}
		key := href + "\x00" + text
		if _, ok := dupes[key]; !ok {
			order = append(order, key)
		}
		dupes[key] = append(dupes[key], n)
	}
	for _, key := range order {
		group := dupes[key]
		if len(group) < 2 {
			continue
		}
		parts := strings.SplitN(key, "\x00", 2)
		add(RuleDuplicateLink, SeverityWarning, lines[group[0]], false,
			"duplicate button/link appears %d times (same href and text: %q -> %s); possible merged paste — review and remove the extra copy",
			len(group), snippet(parts[1], 40), snippet(parts[0], 80))
	}

	return findings
}

func isHiddenElement(n *html.Node, hiddenClasses map[string]bool) bool {
	if styleHasDisplayNone(nodeStyle(n)) {
		return true
	}
	for _, class := range strings.Fields(getAttr(n, "class")) {
		if hiddenClasses[class] {
			return true
		}
	}
	return false
}

func hasHiddenAncestor(n *html.Node, hiddenClasses map[string]bool) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && isHiddenElement(p, hiddenClasses) {
			return true
		}
	}
	return false
}

func isStyledButtonAnchor(n *html.Node) bool {
	if !isTag(n, "a") || getAttr(n, "href") == "" {
		return false
	}
	style := nodeStyle(n)
	return hasBackground(style) || hasPadding(style)
}

func isButtonOnlyCell(cell *html.Node) bool {
	if !isTag(cell, "td", "th") {
		return false
	}
	children := elementChildren(cell)
	if len(children) != 1 {
		return false
	}
	return isTag(children[0], "a")
}

func cellHasBackground(cell *html.Node) bool {
	return strings.TrimSpace(getAttr(cell, "bgcolor")) != "" || hasBackground(nodeStyle(cell))
}

func cellHasPadding(cell *html.Node) bool {
	return hasPadding(nodeStyle(cell))
}

// paddingCoverageMissing reports whether the cell lacks padding declarations
// that the anchor relies on. A cell with only padding-left does not cover an
// anchor's padding shorthand: Bulwark drops the anchor's padding and the button
// would lose its top, right, and bottom spacing.
func paddingCoverageMissing(anchorStyle, cellStyle string) bool {
	if ap, ok := getStyleValue(anchorStyle, "padding"); ok && strings.TrimSpace(ap) != "" {
		if cp, ok := getStyleValue(cellStyle, "padding"); ok && strings.TrimSpace(cp) != "" {
			return false
		}
		for _, side := range []string{"padding-top", "padding-right", "padding-bottom", "padding-left"} {
			if v, ok := getStyleValue(cellStyle, side); !ok || strings.TrimSpace(v) == "" {
				return true
			}
		}
		return false
	}
	for _, side := range []string{"padding-top", "padding-right", "padding-bottom", "padding-left"} {
		if _, ok := getStyleValue(anchorStyle, side); !ok {
			continue
		}
		if cp, ok := getStyleValue(cellStyle, "padding"); ok && strings.TrimSpace(cp) != "" {
			continue
		}
		if v, ok := getStyleValue(cellStyle, side); !ok || strings.TrimSpace(v) == "" {
			return true
		}
	}
	return false
}

func cellHasBorder(cell *html.Node) bool {
	return hasBorder(nodeStyle(cell))
}

// isButtonCell reports whether cell looks like a dedicated CTA cell.
func isButtonCell(cell *html.Node) bool {
	if !isTag(cell, "td", "th") {
		return false
	}
	if len(descendantsByTag(cell, "table")) > 0 {
		return false
	}
	anchors := descendantsByTag(cell, "a")
	if len(anchors) != 1 {
		return false
	}
	children := elementChildren(cell)
	if len(children) != 1 {
		return false
	}
	child := children[0]
	if isTag(child, "p") {
		if !pOnlyButtons(child) {
			return false
		}
	} else if !isTag(child, "a") {
		return false
	}
	if isStyledButtonAnchor(anchors[0]) {
		return true
	}
	return cellHasPadding(cell) && (cellHasBackground(cell) || cellHasBorder(cell))
}

func pOnlyButtons(p *html.Node) bool {
	if !isTag(p, "p") {
		return false
	}
	children := elementChildren(p)
	if len(children) == 0 {
		return false
	}
	for _, c := range children {
		if !isStyledButtonAnchor(c) {
			return false
		}
	}
	for c := p.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" {
			return false
		}
	}
	return true
}

func isCTAButtonAnchor(a *html.Node) bool {
	if isStyledButtonAnchor(a) {
		return true
	}
	if !isTag(a.Parent, "td", "th") {
		return false
	}
	cell := a.Parent
	if !isButtonCell(cell) {
		return false
	}
	// Plain anchors in centered, padded/colored cells are CTA buttons.
	if normalizeAlignValue(getAttr(cell, "align")) != "center" && cssTextAlign(nodeStyle(cell)) != "center" {
		return false
	}
	return cellHasPadding(cell) || cellHasBackground(cell) || cellHasBorder(cell)
}

func checkButtonAnchor(a *html.Node, lines map[*html.Node]int, add func(string, Severity, int, bool, string, ...any)) {
	line := lines[a]
	style := nodeStyle(a)
	parent := a.Parent

	if isTag(parent, "p") && pOnlyButtons(parent) {
		add(RuleButtonStyles, SeverityWarning, line, true,
			"button background/padding is on <a> inside a <p>; Bulwark drops anchor styles — wrap the button(s) in a <table> with bgcolor and padding on <td>")
		return
	}

	if isTag(parent, "td", "th") {
		if !isButtonOnlyCell(parent) {
			add(RuleButtonStyles, SeverityWarning, line, false,
				"button <a> shares a content <td> with other content; move it into its own table cell with bgcolor and padding on the <td>")
			return
		}
		var missing []string
		if hasBackground(style) && !cellHasBackground(parent) {
			missing = append(missing, "background/bgcolor")
		}
		if hasPadding(style) && paddingCoverageMissing(style, nodeStyle(parent)) {
			missing = append(missing, "padding")
		}
		if hasBorder(style) && !cellHasBorder(parent) {
			missing = append(missing, "border")
		}
		if len(missing) > 0 {
			add(RuleButtonStyles, SeverityWarning, line, true,
				"button styles (%s) are on <a> and will be dropped by Bulwark; put them on the button <td>", strings.Join(missing, ", "))
		}
		return
	}

	add(RuleButtonStyles, SeverityWarning, line, false,
		"button styles on <a> are dropped by Bulwark; put bgcolor and padding on a <td> in a table-based button")
}

// tableLayoutStatus inspects the widest row of table. It returns the max
// content-cell count and how many cells in qualifying rows lack explicit
// widths.
func tableLayoutStatus(table *html.Node) (maxCols int, missingFixed bool, missingWidths int) {
	fixed := false
	if v, ok := getStyleProp(table, "table-layout"); ok {
		fixed = strings.EqualFold(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important")), "fixed")
	}
	if !fixed {
		missingFixed = true
	}
	for _, r := range ownedTableRows(table) {
		var content []*html.Node
		for _, cell := range r.cells {
			if !isSpacerCell(cell) {
				content = append(content, cell)
			}
		}
		if len(content) > maxCols {
			maxCols = len(content)
		}
		if len(content) >= 3 {
			for _, cell := range content {
				if !cellHasWidth(cell) {
					missingWidths++
				}
			}
		}
	}
	// missingFixed only matters when the widest row qualifies; callers check
	// maxCols >= 3, so recomputing here based on any qualifying row is fine.
	qualifies := false
	for _, r := range ownedTableRows(table) {
		count := 0
		for _, cell := range r.cells {
			if !isSpacerCell(cell) {
				count++
			}
		}
		if count >= 3 {
			qualifies = true
			break
		}
	}
	if !qualifies {
		missingFixed = false
	}
	return maxCols, missingFixed, missingWidths
}

func cellHasWidth(cell *html.Node) bool {
	if strings.TrimSpace(getAttr(cell, "width")) != "" {
		return true
	}
	_, ok := getStyleProp(cell, "width")
	return ok
}
