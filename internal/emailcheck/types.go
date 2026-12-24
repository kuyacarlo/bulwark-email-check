// Package emailcheck verifies and autofixes HTML emails for patterns that
// Bulwark's sanitizer / rich-text editor strips, flattens, or normalizes.
package emailcheck

// Severity is how strongly a finding should block CI.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Rule identifiers. Keep these stable; CI configs may gate on them.
const (
	RuleForbiddenElement = "B001"
	RuleHiddenElement    = "B002"
	RuleAlignment        = "B003"
	RuleTableLayout      = "B004"
	RuleDivInCell        = "B005"
	RuleButtonStyles     = "B006"
	RuleButtonSpacer     = "B007"
	RuleMalformedHTML    = "B008"
	RuleDuplicateLink    = "B009"

	// Email-client compatibility rules backed by caniemail data.
	RuleCSSSupport        = "C001"
	RuleHTMLSupport       = "C002"
	RuleGmailClipping     = "G001"
	RuleOutlookBackground = "O001"
)

// Options selects which target profiles to check. Empty Targets means Bulwark
// only.
type Options struct {
	Targets []string
}

// Finding is a single verification result.
type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Line     int      `json:"line,omitempty"`
	Message  string   `json:"message"`
	Fixable  bool     `json:"fixable"`
	// Targets lists the email-client targets affected by this finding.
	Targets []string `json:"targets,omitempty"`
	// Feature is the caniemail feature slug behind a compatibility finding.
	Feature string `json:"feature,omitempty"`
}

// Report is the result of checking one file.
type Report struct {
	Path     string    `json:"path"`
	Targets  []string  `json:"targets,omitempty"`
	Findings []Finding `json:"findings"`
}

// Counts returns the number of errors and warnings in the report.
func (r Report) Counts() (errors, warnings int) {
	for _, f := range r.Findings {
		switch f.Severity {
		case SeverityError:
			errors++
		case SeverityWarning:
			warnings++
		}
	}
	return errors, warnings
}

// RuleInfo describes a rule for the rules command and documentation.
type RuleInfo struct {
	ID       string
	Severity Severity
	Summary  string
	Fix      string
}

// Rules is the ordered rule catalog.
var Rules = []RuleInfo{
	{
		ID:       RuleForbiddenElement,
		Severity: SeverityError,
		Summary:  "Inline <svg>, MathML, scripts, forms, and <style> blocks are stripped or dropped by Bulwark.",
		Fix:      "Remove the element (replace inline SVG with a hosted <img> or HTML badge). <style> blocks are removed; inline critical CSS first.",
	},
	{
		ID:       RuleHiddenElement,
		Severity: SeverityWarning,
		Summary:  "display:none content (usually the hidden preheader) becomes visible in Bulwark's rich-text editor.",
		Fix:      "Remove the hidden element.",
	},
	{
		ID:       RuleAlignment,
		Severity: SeverityWarning,
		Summary:  "Table cells and text blocks need both the align attribute and CSS text-align, or Bulwark's editor can center them.",
		Fix:      "Add align=\"...\" on cells and text-align: ... on cells, paragraphs, and headings, inheriting the cell's alignment.",
	},
	{
		ID:       RuleTableLayout,
		Severity: SeverityWarning,
		Summary:  "Multi-column tables (3+ content cells in a row) need table-layout: fixed and explicit widths, or rich-text normalization can shrink columns.",
		Fix:      "Add table-layout: fixed to the table and equal percentage widths to cells that have none.",
	},
	{
		ID:       RuleDivInCell,
		Severity: SeverityWarning,
		Summary:  "<div> wrappers inside table cells lose their styles in Bulwark's rich-text schema; use <span> + <br>.",
		Fix:      "Convert <div> inside cells to <span style=\"display: block\">.",
	},
	{
		ID:       RuleButtonStyles,
		Severity: SeverityWarning,
		Summary:  "Button background/padding on <a> is dropped by Bulwark; put bgcolor/padding on a <td>.",
		Fix:      "Move background, padding, and border from the <a> to its button <td>, wrapping a button-only <p> in a table when needed.",
	},
	{
		ID:       RuleButtonSpacer,
		Severity: SeverityWarning,
		Summary:  "Adjacent button cells can glue together; use a dedicated spacer <td width=\"12\">&nbsp;</td>.",
		Fix:      "Insert <td width=\"12\"> spacer cells between adjacent button cells.",
	},
	{
		ID:       RuleMalformedHTML,
		Severity: SeverityError,
		Summary:  "Unclosed or misnested tags indicate pasted/merged markup or a corrupted paste.",
		Fix:      "Normalize the document through an HTML5 parser. This repairs nesting but cannot recover missing content.",
	},
	{
		ID:       RuleDuplicateLink,
		Severity: SeverityWarning,
		Summary:  "Exact duplicate links/buttons (same href and text) often mean old and new markup were merged during paste.",
		Fix:      "Not autofixable; review and remove the duplicated clipboard fragment.",
	},
	{
		ID:       RuleCSSSupport,
		Severity: SeverityWarning,
		Summary:  "CSS feature (flex/grid, position, transform, variables, gradients, etc.) is unsupported or partial in one or more selected email-client targets, per caniemail.",
		Fix:      "Not autofixable; provide table-based or inline fallbacks for the affected clients. Requires --targets with at least one provider.",
	},
	{
		ID:       RuleHTMLSupport,
		Severity: SeverityWarning,
		Summary:  "HTML element or attribute (<video>, <picture>, srcset, <style>, etc.) is unsupported or partial in one or more selected email-client targets, per caniemail.",
		Fix:      "Not autofixable; provide fallback markup or accept degradation. Requires --targets with at least one provider.",
	},
	{
		ID:       RuleGmailClipping,
		Severity: SeverityWarning,
		Summary:  "Message HTML exceeds Gmail's ~102 KB clipping threshold (102,400 bytes; heuristic).",
		Fix:      "Not autofixable; reduce HTML size or move content behind links. Requires the gmail target.",
	},
	{
		ID:       RuleOutlookBackground,
		Severity: SeverityWarning,
		Summary:  "CSS background-image is ignored by Outlook on Windows desktop and no VML fallback (<v:rect>/<v:fill>) was found.",
		Fix:      "Not autofixable; add a VML background fallback or accept a missing background. Requires the outlook target.",
	},
}
