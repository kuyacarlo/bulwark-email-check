package emailcheck

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// FixResult is the outcome of autofixing one file.
type FixResult struct {
	Output    []byte
	Applied   []Finding
	Remaining []Finding
}

// Fix normalizes src into Bulwark-safe HTML where a deterministic transform
// exists. It returns the rewritten document plus the fixes applied and any
// findings that remain.
func Fix(src []byte) (FixResult, error) {
	return FixWithOptions(src, Options{})
}

// FixWithOptions is Fix with target selection for the remaining-findings
// report. Bulwark autofixes always run; --targets does not change what fix
// rewrites.
func FixWithOptions(src []byte, opts Options) (FixResult, error) {
	root, lines, err := parseDocument(src)
	if err != nil {
		return FixResult{}, err
	}
	res := FixResult{Output: src, Applied: []Finding{}}

	// Capture hidden classes before removing <style> blocks.
	hiddenClasses := map[string]bool{}
	for _, n := range elementNodes(root) {
		if n.Data == "style" {
			for k := range parseHiddenClasses(textContent(n)) {
				hiddenClasses[k] = true
			}
		}
	}

	record := func(rule string, n *html.Node, format string, args ...any) {
		line := 0
		if n != nil {
			line = lines[n]
		}
		res.Applied = append(res.Applied, Finding{
			Rule: rule, Severity: SeverityWarning, Line: line,
			Message: fmt.Sprintf(format, args...), Fixable: true,
		})
	}

	nodes := elementNodes(root)

	// 1. Remove <style> blocks (Bulwark strips them).
	for _, n := range nodes {
		if n.Data == "style" && isAttached(root, n) {
			record(RuleForbiddenElement, n, "removed <style> block (%d bytes) because Bulwark strips style blocks", len(textContent(n)))
			removeNode(n)
		}
	}

	// 2. Remove forbidden elements from the body.
	for _, n := range nodes {
		if !isAttached(root, n) || !hasAncestorTag(n, "body") || n.Data == "style" {
			continue
		}
		if forbiddenBodyElements[n.Data] {
			record(RuleForbiddenElement, n, "removed <%s> (stripped by Bulwark's sanitizer)", n.Data)
			removeNode(n)
		}
	}

	// 3. Remove hidden elements (preheader etc.); outer nodes are visited first.
	for _, n := range nodes {
		if !isAttached(root, n) || !hasAncestorTag(n, "body") || n.Data == "style" || n.Data == "script" {
			continue
		}
		if isHiddenElement(n, hiddenClasses) {
			text := snippet(meaningfulText(n), 50)
			if text == "" {
				text = "(empty)"
			}
			record(RuleHiddenElement, n, "removed hidden element (display:none): %q", text)
			removeNode(n)
		}
	}

	// 4. Convert <div> inside table cells to block <span>.
	for _, n := range nodes {
		if !isAttached(root, n) || n.Data != "div" || !hasAncestorTag(n, "body") {
			continue
		}
		if !hasAncestorTag(n, "td", "th") {
			continue
		}
		n.Data = "span"
		n.DataAtom = atom.Span
		if _, ok := getStyleProp(n, "display"); !ok {
			setStyleProp(n, "display", "block")
		}
		record(RuleDivInCell, n, "converted <div> in table cell to <span style=\"display: block\">")
	}

	// 5. Button styles: wrap button-only <p> in a table, and move
	// background/padding/border from <a> to its button <td>.
	var buttonAnchors []*html.Node
	for _, n := range nodes {
		if isStyledButtonAnchor(n) {
			buttonAnchors = append(buttonAnchors, n)
		}
	}
	for _, a := range buttonAnchors {
		if !isAttached(root, a) || !hasAncestorTag(a, "body") {
			continue
		}
		p := a.Parent
		if isTag(p, "p") && pOnlyButtons(p) {
			count := len(elementChildren(p))
			record(RuleButtonStyles, p, "wrapped %d button(s) in a table and moved background/padding/border from <a> to <td>", count)
			wrapButtonParagraph(p)
		}
	}
	for _, a := range buttonAnchors {
		if !isAttached(root, a) || !hasAncestorTag(a, "body") {
			continue
		}
		cell := a.Parent
		if isTag(cell, "td", "th") && isButtonOnlyCell(cell) {
			if moved := moveButtonStylesToCell(a, cell); len(moved) > 0 {
				record(RuleButtonStyles, a, "moved button %s from <a> to its <td>", strings.Join(moved, ", "))
			}
		}
	}

	// 6. Insert spacer cells between adjacent button cells.
	for _, tr := range elementNodes(root) {
		if tr.Data != "tr" || !isAttached(root, tr) || !hasAncestorTag(tr, "body") {
			continue
		}
		var cells []*html.Node
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if isTag(c, "td", "th") {
				cells = append(cells, c)
			}
		}
		for i := 0; i+1 < len(cells); i++ {
			if isButtonCell(cells[i]) && isButtonCell(cells[i+1]) {
				spacer := makeSpacerCell()
				tr.InsertBefore(spacer, cells[i+1])
				record(RuleButtonSpacer, cells[i+1], "inserted spacer <td width=\"12\">&nbsp;</td> between adjacent button cells")
			}
		}
	}

	// 7. Multi-column table layout.
	for _, table := range elementNodes(root) {
		if table.Data != "table" || !isAttached(root, table) || !hasAncestorTag(table, "body") {
			continue
		}
		maxCols, missingFixed, missingWidths := tableLayoutStatus(table)
		if maxCols < 3 || (!missingFixed && missingWidths == 0) {
			continue
		}
		var parts []string
		if missingFixed {
			setStyleProp(table, "table-layout", "fixed")
			parts = append(parts, "table-layout: fixed")
		}
		fixedWidths := 0
		for _, r := range ownedTableRows(table) {
			var content []*html.Node
			for _, cell := range r.cells {
				if !isSpacerCell(cell) {
					content = append(content, cell)
				}
			}
			if len(content) < 3 {
				continue
			}
			stylePct := formatPercent(100 / float64(len(content)))
			attrPct := fmt.Sprintf("%d%%", int(math.Floor(100/float64(len(content)))))
			for _, cell := range content {
				if cellHasWidth(cell) {
					continue
				}
				if strings.TrimSpace(getAttr(cell, "width")) == "" {
					setAttr(cell, "width", attrPct)
				}
				if _, ok := getStyleProp(cell, "width"); !ok {
					setStyleProp(cell, "width", stylePct)
				}
				fixedWidths++
			}
		}
		if fixedWidths > 0 {
			parts = append(parts, fmt.Sprintf("width on %d cell(s)", fixedWidths))
		}
		if len(parts) > 0 {
			record(RuleTableLayout, table, "multi-column table (%d columns): set %s", maxCols, strings.Join(parts, " and "))
		}
	}

	// 8. Alignment: make align attribute and text-align CSS explicit.
	for _, n := range elementNodes(root) {
		if !isAttached(root, n) || !hasAncestorTag(n, "body") {
			continue
		}
		if isTag(n, "td", "th") {
			if isSpacerCell(n) || meaningfulText(n) == "" {
				continue
			}
			attrAlign := normalizeAlignValue(getAttr(n, "align"))
			cssAlign := cssTextAlign(nodeStyle(n))
			switch {
			case attrAlign == "" && cssAlign == "":
				setAttr(n, "align", "left")
				setStyleProp(n, "text-align", "left")
				record(RuleAlignment, n, "added align=\"left\" and text-align: left to <%s>", n.Data)
			case attrAlign == "":
				setAttr(n, "align", cssAlign)
				record(RuleAlignment, n, "added align=\"%s\" to <%s> to match text-align", cssAlign, n.Data)
			case cssAlign == "":
				setStyleProp(n, "text-align", attrAlign)
				record(RuleAlignment, n, "added text-align: %s to <%s> to match align attribute", attrAlign, n.Data)
			case attrAlign != cssAlign:
				setAttr(n, "align", cssAlign)
				record(RuleAlignment, n, "synced align attribute to text-align: %s on <%s>", cssAlign, n.Data)
			}
		}
	}
	for _, n := range elementNodes(root) {
		if !isAttached(root, n) || !hasAncestorTag(n, "body") {
			continue
		}
		if isTag(n, "p", "h1", "h2", "h3", "h4", "h5", "h6") {
			if cssTextAlign(nodeStyle(n)) != "" {
				continue
			}
			align := normalizeAlignValue(getAttr(n, "align"))
			if align == "" {
				align = inheritedAlignment(n)
			}
			if align == "" {
				align = "left"
			}
			setStyleProp(n, "text-align", align)
			record(RuleAlignment, n, "added text-align: %s to <%s>", align, n.Data)
		}
	}

	var buf bytes.Buffer
	if err := html.Render(&buf, root); err != nil {
		return FixResult{}, err
	}
	out := buf.Bytes()
	res.Output = out
	res.Remaining = AnalyzeWithOptions(out, "", opts).Findings
	return res, nil
}

func inheritedAlignment(n *html.Node) string {
	for p := n.Parent; p != nil; p = p.Parent {
		if isTag(p, "td", "th") {
			if css := cssTextAlign(nodeStyle(p)); css != "" {
				return css
			}
			if attr := normalizeAlignValue(getAttr(p, "align")); attr != "" {
				return attr
			}
		}
	}
	return ""
}

func makeSpacerCell() *html.Node {
	td := newElement("td",
		attr("width", "12"),
		attr("style", "width: 12px; font-size: 1px; line-height: 1px;"))
	td.AppendChild(newText("\u00a0"))
	return td
}

func formatPercent(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s + "%"
}

func stripProps(style string, props ...string) string {
	for _, p := range props {
		style = removeStyleValue(style, p)
	}
	return style
}

var paddingProps = []string{"padding", "padding-top", "padding-right", "padding-bottom", "padding-left"}
var borderProps = []string{"border", "border-top", "border-right", "border-bottom", "border-left"}
var marginProps = []string{"margin", "margin-top", "margin-right", "margin-bottom", "margin-left"}

// moveButtonStylesToCell moves background, padding, and border declarations
// from the anchor style to the td style and removes them from the anchor.
func moveButtonStylesToCell(a, cell *html.Node) []string {
	astyle := nodeStyle(a)
	cstyle := nodeStyle(cell)
	var moved []string

	if hasBackground(astyle) && !cellHasBackground(cell) {
		if bg := extractBackground(astyle); bg != "" {
			setAttr(cell, "bgcolor", bg)
			cstyle = setStyleValue(cstyle, "background-color", bg)
			astyle = stripProps(astyle, "background-color", "background")
			moved = append(moved, "background")
		} else if v, ok := getStyleValue(astyle, "background"); ok && cleanColorValue(v) != "" {
			cstyle = setStyleValue(cstyle, "background", v)
			astyle = removeStyleValue(astyle, "background")
			moved = append(moved, "background")
		}
	}
	if hasPadding(astyle) && paddingCoverageMissing(astyle, cstyle) {
		if v, ok := getStyleValue(astyle, "padding"); ok && strings.TrimSpace(v) != "" {
			cstyle = stripProps(cstyle, paddingProps...)
			cstyle = setStyleValue(cstyle, "padding", v)
			astyle = stripProps(astyle, paddingProps...)
		} else {
			for _, p := range paddingProps[1:] {
				v, ok := getStyleValue(astyle, p)
				if !ok || strings.TrimSpace(v) == "" {
					continue
				}
				if cp, has := getStyleValue(cstyle, "padding"); has && strings.TrimSpace(cp) != "" {
					continue
				}
				if cv, has := getStyleValue(cstyle, p); has && strings.TrimSpace(cv) != "" {
					continue
				}
				cstyle = setStyleValue(cstyle, p, v)
				astyle = removeStyleValue(astyle, p)
			}
		}
		moved = append(moved, "padding")
	}
	if hasBorder(astyle) && !cellHasBorder(cell) {
		for _, p := range borderProps {
			if v, ok := getStyleValue(astyle, p); ok {
				low := strings.ToLower(strings.TrimSpace(v))
				if low == "" || low == "0" || low == "none" || low == "0px" {
					continue
				}
				cstyle = setStyleValue(cstyle, p, v)
				astyle = removeStyleValue(astyle, p)
			}
		}
		moved = append(moved, "border")
	}

	if len(moved) > 0 {
		if _, ok := getStyleValue(astyle, "display"); !ok {
			astyle = setStyleValue(astyle, "display", "inline-block")
		}
		setNodeStyle(a, astyle)
		setNodeStyle(cell, cstyle)
	}
	return moved
}

func wrapButtonParagraph(p *html.Node) {
	anchors := elementChildren(p)
	table := newElement("table",
		attr("role", "presentation"),
		attr("border", "0"),
		attr("cellpadding", "0"),
		attr("cellspacing", "0"))
	tr := newElement("tr")
	for i, a := range anchors {
		if i > 0 {
			tr.AppendChild(makeSpacerCell())
		}
		td := newElement("td", attr("align", "center"), attr("valign", "middle"))
		// Remove horizontal/bottom spacing that belonged to inline anchors;
		// the table cells and spacer now control spacing.
		setNodeStyle(a, stripProps(nodeStyle(a), marginProps...))
		moveButtonStylesToCell(a, td)
		if _, ok := getStyleProp(td, "text-align"); !ok {
			setStyleProp(td, "text-align", "center")
		}
		p.RemoveChild(a)
		td.AppendChild(a)
		tr.AppendChild(td)
	}
	tbody := newElement("tbody")
	tbody.AppendChild(tr)
	table.AppendChild(tbody)
	replaceNode(p, table)
}
