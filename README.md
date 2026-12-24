# bwcheck — Bulwark-safe HTML email verifier & autofixer

`bwcheck` is a Go CLI that checks HTML emails for patterns Bulwark's sanitizer
and rich-text editor strip, flatten, or re-normalize, and applies deterministic
autofixes where a safe transform exists.

It encodes the findings from checking the "Making HTML Emails Bulwark-Safe"
takeaways against Bulwark webmail's source and caniemail data. See
[`docs/VERIFICATION.md`](docs/VERIFICATION.md) for the source evidence behind
each rule.

## Install on Fedora (COPR)

```sh
sudo dnf copr enable kuya-carlo/bwcheck
sudo dnf install bwcheck
```

The project builds for Fedora 44, 45, and Rawhide (x86_64 chroots). See
[`packaging/README.md`](packaging/README.md) for building an SRPM and
submitting builds.

## Quick start

```sh
# Build
make build            # -> bin/bwcheck
# or
go install github.com/kuyacarlo/bulwark-email-check/cmd/bwcheck@latest

# Verify one or more files / directories (recurses .html/.htm)
bwcheck check email.html
bwcheck check templates/

# Machine-readable output for CI
bwcheck check --format json email.html

# Autofix: dry-run (default), write copies, or overwrite in place
bwcheck fix email.html
bwcheck fix --out fixed/ email.html
bwcheck fix --write email.html

# Rule catalog
bwcheck rules
```

Exit codes:

| Code | Meaning |
| --- | --- |
| `0` | No findings at/above `--fail-on` (default for `check`: `warning`) |
| `1` | Findings at/above threshold |
| `2` | Usage or I/O error |

`check` flags: `--format text|json`, `--fail-on warning|error|none` (default
`warning`). `fix` flags: `--write`, `--out DIR`, `--format text|json`,
`--fail-on none|warning|error` (default `none`), `--verbose`.

## Rules

| ID | Severity | Checks | Autofix |
| --- | --- | --- | --- |
| B001 | error for body elements; warning for `<style>` | Inline `<svg>`, MathML, scripts, forms, and other elements stripped by Bulwark's sanitizer; `<style>` blocks dropped by the editor | Removes them. `<style>` removal does **not** inline responsive `@media` rules — inline critical CSS first if you need it outside Bulwark |
| B002 | warning | Hidden `display:none` content (usually the preheader) that becomes visible in Bulwark's rich-text editor | Removes the hidden element |
| B003 | warning | Table cells and text blocks missing both `align` attribute and CSS `text-align` (or with mismatched values) | Adds/mirrors `align` + `text-align`, inheriting the cell alignment |
| B004 | warning | Multi-column tables (3+ content cells in a row) missing `table-layout: fixed` or explicit widths | Sets `table-layout: fixed`; fills missing widths with equal percentages |
| B005 | warning | `<div>` inside a table cell (rich-text schema drops wrapper styles) | Converts to `<span style="display: block">` |
| B006 | warning | Button `background`/`padding`/`border` on `<a>` instead of its `<td>` (or CTA `<a>` inside a `<p>`) | Moves styles to `<td>`; wraps button-only `<p>` in a table + button cells |
| B007 | warning | Adjacent button cells with no spacer | Inserts `<td width="12">&nbsp;</td>` between them |
| B008 | error | Unclosed/misnested tags (symptom of pasted or merged markup) | Normalizes through an HTML5 parser. **Cannot recover missing content** |
| B009 | warning | Exact duplicate CTA links/buttons (same href + text), common after a merged paste | Not autofixed; review and delete the extra copy |

## Autofix notes

- `fix` parses and re-renders the document through `golang.org/x/net/html`.
  Output is valid HTML5 and idempotent, but formatting can change (for example,
  `<tbody>` wrappers, attribute order, escaped quotes, and entity normalization).
- `fix` never invents missing copy. On a merged-paste file it repairs nesting and
  styling but leaves B009 duplicate-CTA warnings for you to resolve.
- Always send a test email (and check Bulwark's composer preview) after fixing.
  The verifier checks static markup patterns; it cannot verify live inbox
  rendering, hidden preheader preview text behavior outside Bulwark, or your
  mail provider's link-tracking rewrites.

## CI/CD

- [`.github/workflows/ci.yml`](.github/workflows/ci.yml): format, vet, `go test
  -race`, build, strict self-check of the clean fixture, fixture fix/re-check
  regression, and JSON output smoke test.
- [`.github/workflows/release.yml`](.github/workflows/release.yml): on `v*` tags,
  tests, cross-compiles linux/darwin/windows amd64+arm64 archives with
  checksums, and publishes a GitHub release with `gh`.
- [`action.yml`](action.yml): reusable composite GitHub Action.
- [`.github/dependabot.yml`](.github/dependabot.yml): weekly Go module and
  Actions updates.

Example workflow step using the local CLI:

```yaml
- uses: actions/setup-go@v5
  with:
    go-version-file: go.mod
- run: go install github.com/kuyacarlo/bulwark-email-check/cmd/bwcheck@latest
- run: bwcheck check --fail-on warning templates/
```

Or as a reusable action in another repository:

```yaml
- uses: kuyacarlo/bulwark-email-check@v1
  with:
    paths: emails/
    fail-on: warning
```

## Fixtures and real-template findings

The `testdata/` directory contains anonymized-by-origin snapshots of the actual
templates this tool was built from:

- `outreach-original.html` — original hackathon template; contains inline
  `<svg>` at line 59, hidden preheader, missing alignment, missing fixed table
  layout, `<div>` metrics, and `<style>`.
- `outreach-bulwark-safe.html` — the clean **no-suffix** edited hackathon file.
  It has zero errors, but still triggers warnings for `<style>`, `<div>` metrics,
  button padding on `<a>`, and missing cell `text-align`. (`fix` resolves all of
  them.)
- `outreach-merged-broken.html` — the `(2)` variant: B008 unclosed tags plus two
  B009 duplicate CTA buttons; `fix` repairs structure but leaves the duplicates.
- `org-partnership-original.html` — original org template; reports B008 for the
  unclosed header tags that the takeaways mention.
- `org-partnership-bulwark-safe.html` — cleaned org template; structurally
  valid, but its buttons are still styled `<a>` inside a `<p>` (B006). `fix`
  wraps them into table-based button cells with a spacer.
- `clean-minimal.html` — minimal fixture that passes with zero findings.

Note: the takeaways document names `freestack-outreach-email-fixed.html` and
`freestack-partnership-bulwark-safe.html`; neither file exists in the original
Downloads directory. The tests use the actual files above.

## Development

```sh
make test          # go test -race ./...
make vet           # go vet ./...
make fmt-check     # gofmt check
make check-fixtures
```

Requires Go 1.26+ (see `go.mod`).
