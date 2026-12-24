# Verification basis

This tool was built from a claim-by-claim verification of
`bulwark_html_email_takeaways.md` against:

1. **Bulwark webmail source** (`github.com/bulwarkmail/webmail`, local checkout
   at v1.25.1, commit `3840ff8`, dated 2026-12-23) — especially
   `lib/email-sanitization.ts`, `components/email/rich-text-editor.tsx`,
   `components/email/table-paste.ts`, `components/templates/template-form.tsx`,
   and `components/email/composer.css`.
2. **caniemail.com feature data** (data updated 2026-09-16) for client support
   of embedded SVG, `display:none`, `align`, `text-align`, `table-layout`,
   `padding`, and `background-color`.
3. **The actual template files** in the original `Downloads` directory.

## Claim → rule mapping

| Takeaway claim | Source evidence | Rule |
| --- | --- | --- |
| Inline `<svg>` gets stripped | `EMAIL_SANITIZE_CONFIG.FORBID_TAGS` in Bulwark explicitly includes `'svg'`, `'math'`, and `'style'`. caniemail `/features/html-svg/`: embedded SVG unsupported in Gmail, Outlook Windows/Outlook.com, Yahoo; ~40.5% support overall. | B001 |
| Hidden preheader `<div>` becomes visible | Bulwark's composer/template body is a TipTap/ProseMirror rich-text editor (paragraphs/headings/tables/spans, not arbitrary `<div>` + `display:none`); wrapper `<div>` styles are dropped when cell blocks are parsed (`table-paste.ts`). caniemail `/features/css-display-none/` shows `display:none` works in real inboxes, so this is a Bulwark-editor normalization issue. | B002 |
| Editor centers text unless `align` + `text-align` are explicit | TipTap `TextAlign` is configured for headings/paragraphs; table-cell alignment is carried by cell `style` and inherited into nested content. caniemail: `html-align` widely supported, CSS `text-align` has partial support (Outlook Windows, Yahoo, Gmail Android), so setting both is the robust fix. | B003 |
| Multi-column metrics need `table-layout: fixed` + explicit widths + `<span>`/`<br>` not `<div>` | Bulwark's `composer.css` sets `.tiptap table { table-layout: fixed; width: 100%; }`; `table-paste.ts` pins pasted tables to inline `table-layout: fixed`, preserves widths/colgroups, and notes wrapper `<div>` styles inside cells are dropped while `<span>` styles are parsed. caniemail: `table-layout` unsupported in Outlook Windows/Windows Mail, so explicit width attributes/styles matter. | B004, B005 |
| Button `bgcolor`/`padding` must be on `<td>`, not just `<a>` | Bulwark's cell nodes preserve `style` (`background-color`, `padding*` included) and legacy `bgcolor` is mapped to `background-color`; stock TipTap `Link` marks do not parse anchor styles, and `table-paste.ts` notes the text-style mark parses `<span>` styles. | B006 |
| Dedicated spacer `<td width="12">&nbsp;</td>` between buttons | Standard table-email layout practice; Bulwark preserves spacer cells and widths. Source did not show `padding-left` being stripped from `<td>` (it is in the allowed-properties list), so the spacer rule is a robustness check rather than a confirmed stripping bug. | B007 |
| Malformed markup from merged paste | The `(2)` file has unclosed `<p>`/`<td>`/`<tr>`/`<table>` and duplicate CTA anchors from two paste fragments. Bulwark's table-paste handling and rich-text normalization make merged fragments easy to create while editing. | B008, B009 |

## Important caveats

- **`<style>` blocks are stripped too.** `FORBID_TAGS` includes `'style'`, and
  Bulwark's sanitizer allows `<style>` only in the sandboxed iframe config. The
  takeaways did not mention this. B001 warns and `fix` removes the block;
  `@media` responsiveness will need another strategy if it must survive
  Bulwark editing.
- **Grey cell borders are not just editor guides.** Bulwark's
  `StyledTableCell`/`StyledTableHeader` defaults include
  `padding:6px 8px;border:1px solid #ccc;...`, and `table-paste.ts` strips pasted
  cell borders during normalization. Issue #2008 reported those defaults in sent
  HTML. The verifier does not attempt to predict every editor default; test
  emails remain necessary.
- **B009 is heuristic.** It only examines CTA-like buttons (styled `<a>` or
  single-anchor centered styled cells), not ordinary navigation/footer links, to
  avoid flagging intentional repeated URLs.
- **Autofix is deterministic, not magic.** It cannot recover missing copy or
  rewrite arbitrary CSS. It re-renders through an HTML5 parser, so diff noise
  from serialization is expected.
