package emailcheck

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// parseDocument parses src into a DOM and attaches best-effort source line
// numbers to element nodes by aligning token positions per tag name.
func parseDocument(src []byte) (*html.Node, map[*html.Node]int, error) {
	root, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, nil, err
	}

	positions := map[string][]int{}
	z := html.NewTokenizer(bytes.NewReader(src))
	line := 1
	for {
		tt := z.Next()
		raw := z.Raw()
		if tt == html.ErrorToken {
			break
		}
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			name, _ := z.TagName()
			tag := strings.ToLower(string(name))
			positions[tag] = append(positions[tag], line)
		}
		line += bytes.Count(raw, []byte("\n"))
	}

	lineMap := map[*html.Node]int{}
	used := map[string]int{}
	var assign func(*html.Node)
	assign = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if list := positions[n.Data]; used[n.Data] < len(list) {
				lineMap[n] = list[used[n.Data]]
				used[n.Data]++
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			assign(c)
		}
	}
	assign(root)
	return root, lineMap, nil
}

func elementNodes(root *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func setAttr(n *html.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

func removeAttr(n *html.Node, key string) {
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		if a.Key != key {
			kept = append(kept, a)
		}
	}
	n.Attr = kept
}

func nodeStyle(n *html.Node) string {
	return getAttr(n, "style")
}

func setNodeStyle(n *html.Node, style string) {
	if style == "" {
		removeAttr(n, "style")
		return
	}
	setAttr(n, "style", style)
}

func setStyleProp(n *html.Node, prop, val string) {
	setNodeStyle(n, setStyleValue(nodeStyle(n), prop, val))
}

func removeStyleProp(n *html.Node, prop string) {
	setNodeStyle(n, removeStyleValue(nodeStyle(n), prop))
}

func getStyleProp(n *html.Node, prop string) (string, bool) {
	return getStyleValue(nodeStyle(n), prop)
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.Data == "style" || c.Data == "script") {
				continue
			}
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func meaningfulText(n *html.Node) string {
	s := textContent(n)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\u200b", "")
	s = strings.ReplaceAll(s, "\ufeff", "")
	return strings.TrimSpace(s)
}

func hasAncestorTag(n *html.Node, tags ...string) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode {
			for _, t := range tags {
				if p.Data == t {
					return true
				}
			}
		}
	}
	return false
}

func nearestAncestor(n *html.Node, tags ...string) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode {
			for _, t := range tags {
				if p.Data == t {
					return p
				}
			}
		}
	}
	return nil
}

func isTag(n *html.Node, tags ...string) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, t := range tags {
		if n.Data == t {
			return true
		}
	}
	return false
}

func elementChildren(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			out = append(out, c)
		}
	}
	return out
}

func appendChild(parent, child *html.Node) {
	parent.AppendChild(child)
}

func removeNode(n *html.Node) {
	if n.Parent != nil {
		n.Parent.RemoveChild(n)
	}
}

func replaceNode(old, newNode *html.Node) {
	parent := old.Parent
	if parent == nil {
		return
	}
	parent.InsertBefore(newNode, old)
	parent.RemoveChild(old)
}

func newElement(tag string, attrs ...html.Attribute) *html.Node {
	return &html.Node{
		Type:     html.ElementNode,
		Data:     tag,
		DataAtom: atom.Lookup([]byte(tag)),
		Attr:     attrs,
	}
}

func newText(text string) *html.Node {
	return &html.Node{Type: html.TextNode, Data: text}
}

func attr(k, v string) html.Attribute {
	return html.Attribute{Key: k, Val: v}
}

// isAttached reports whether n is still reachable from root.
func isAttached(root, n *html.Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p == root {
			return true
		}
	}
	return false
}

func isSpacerCell(cell *html.Node) bool {
	if !isTag(cell, "td", "th") {
		return false
	}
	for c := cell.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data != "br" {
			return false
		}
	}
	return meaningfulText(cell) == ""
}

func descendantsByTag(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				if c.Data == tag {
					out = append(out, c)
				}
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

// tableRows returns rows owned by table (not rows of nested tables) and the
// direct cells of each row.
type tableRow struct {
	row   *html.Node
	cells []*html.Node
}

func ownedTableRows(table *html.Node) []tableRow {
	var rows []tableRow
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "table":
				continue
			case "tr":
				var cells []*html.Node
				for cc := c.FirstChild; cc != nil; cc = cc.NextSibling {
					if isTag(cc, "td", "th") {
						cells = append(cells, cc)
					}
				}
				rows = append(rows, tableRow{row: c, cells: cells})
			case "thead", "tbody", "tfoot":
				walk(c)
			}
		}
	}
	walk(table)
	return rows
}

func snippet(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
