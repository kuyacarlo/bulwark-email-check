# Testdata provenance

Snapshots copied from the original Downloads templates on 2026-12-24:

| File | Original name | Purpose |
| --- | --- | --- |
| `outreach-original.html` | `freestack-outreach-email-logo (1).html` | Original hackathon outreach email (inline SVG, hidden preheader, missing alignment, etc.) |
| `outreach-bulwark-safe.html` | `freestack_outreach_email_bulwark_safe.html` | Clean no-suffix edited hackathon email; still has warnings (style, divs, anchor button padding) |
| `outreach-merged-broken.html` | `freestack_outreach_email_bulwark_safe (2).html` | Malformed merged-paste variant with duplicate CTA buttons |
| `org-partnership-original.html` | `freestack-partnership-template.html` | Original org partnership template with unclosed header tags |
| `org-partnership-bulwark-safe.html` | `thefreestack_organization_partnership_bulwark_safe.html` | Cleaned org template; buttons remain inline `<a>` inside `<p>` |
| `clean-minimal.html` | — | Minimal hand-written fixture with zero findings |

The filenames cited by `bulwark_html_email_takeaways.md`
(`freestack-outreach-email-fixed.html`,
`freestack-partnership-bulwark-safe.html`) do not exist in the Downloads
directory.
