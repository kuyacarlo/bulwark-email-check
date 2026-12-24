package emailcheck

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// optionalEndTags may legally be closed by a parent or sibling instead of an
// explicit end tag. We do not report these as malformed when they are popped
// implicitly.
var optionalEndTags = map[string]bool{
	"p": true, "li": true, "dt": true, "dd": true, "option": true,
	"optgroup": true, "td": true, "th": true, "tr": true, "thead": true,
	"tbody": true, "tfoot": true, "colgroup": true, "rt": true, "rp": true,
}

var closesParagraph = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"details": true, "div": true, "dl": true, "fieldset": true,
	"figcaption": true, "figure": true, "footer": true, "form": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hgroup": true, "hr": true, "main": true, "menu": true,
	"nav": true, "ol": true, "p": true, "pre": true, "section": true,
	"table": true, "ul": true,
}

func autoCloseOnStart(top, next string) bool {
	switch top {
	case "p":
		return closesParagraph[next]
	case "li":
		return next == "li"
	case "dt", "dd":
		return next == "dt" || next == "dd"
	case "option":
		return next == "option" || next == "optgroup"
	case "td", "th":
		return next == "td" || next == "th" || next == "tr" || next == "thead" || next == "tbody" || next == "tfoot"
	case "tr":
		return next == "tr" || next == "thead" || next == "tbody" || next == "tfoot"
	case "thead", "tbody", "tfoot":
		return next == "thead" || next == "tbody" || next == "tfoot"
	}
	return false
}

type openTag struct {
	tag  string
	line int
}

// checkStructure walks raw tokens and reports mismatched/unclosed tags. It is
// intentionally independent of the DOM parser because HTML5 parsers silently
// repair malformed markup.
func checkStructure(src []byte) []Finding {
	z := html.NewTokenizer(bytes.NewReader(src))
	line := 1
	var stack []openTag
	var findings []Finding
	pos := func() int { return line }

	report := func(msg string, at int) {
		findings = append(findings, Finding{
			Rule: RuleMalformedHTML, Severity: SeverityError, Line: at,
			Message: msg, Fixable: true,
		})
	}

	for {
		tt := z.Next()
		raw := z.Raw()
		tokenLine := line
		if tt == html.ErrorToken {
			break
		}
		line += bytes.Count(raw, []byte("\n"))

		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if tag == "" || voidElements[tag] || tt == html.SelfClosingTagToken {
				continue
			}
			for len(stack) > 0 && autoCloseOnStart(stack[len(stack)-1].tag, tag) {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, openTag{tag: tag, line: tokenLine})

		case html.EndTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if tag == "" || voidElements[tag] {
				continue
			}
			idx := -1
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].tag == tag {
					idx = i
					break
				}
			}
			if idx == -1 {
				if tag != "p" {
					report(fmt.Sprintf("unexpected closing </%s> with no matching open tag", tag), tokenLine)
				}
				continue
			}
			// Anything still open above the matching tag was implicitly closed.
			for i := len(stack) - 1; i > idx; i-- {
				open := stack[i]
				if !optionalEndTags[open.tag] {
					report(fmt.Sprintf("unclosed <%s> opened at line %d before closing </%s> at line %d", open.tag, open.line, tag, tokenLine), tokenLine)
				}
			}
			stack = stack[:idx]
		}
	}

	for _, open := range stack {
		if !optionalEndTags[open.tag] {
			report(fmt.Sprintf("unclosed <%s> opened at line %d reached end of file", open.tag, open.line), pos())
		}
	}
	return findings
}
