# bwcheck — Bulwark-safe HTML email verifier & autofixer

`bwcheck` is a Go CLI that checks HTML emails for patterns Bulwark's sanitizer
and rich-text editor strip, flatten, or re-normalize, and applies deterministic
autofixes where a safe transform exists. It can also check compatibility
against real email clients (Gmail, Outlook, Apple Mail, Yahoo, and more) using
the caniemail feature-support dataset.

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

## Container (Docker / Podman)

A multi-arch image (`linux/amd64`, `linux/arm64`) is published to GitHub
Container Registry on release tags. The entrypoint is `bwcheck`, so arguments
after the image name are normal CLI commands:

```sh
# Check every HTML file under emails/ from the current directory
podman run --rm -v "$PWD:/work:Z" -w /work \
  ghcr.io/kuyacarlo/bulwark-email-check check emails/

# Check a single file
podman run --rm -v ./email.html:/email.html:Z \
  ghcr.io/kuyacarlo/bulwark-email-check check /email.html

# Autofix in place (same-volume mount keeps writes on the mounted files)
podman run --rm -v "$PWD:/work:Z" -w /work \
  ghcr.io/kuyacarlo/bulwark-email-check fix --write emails/
```

Replace `podman` with `docker` on non-SELinux systems (drop `:Z` if your
runtime does not support it). With Docker, add `--user "$(id -u):$(id -g)"`
when using `fix --write` so rewritten files stay owned by you.

Build the image locally with `podman build -t bwcheck .` (or `docker build`).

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

# Rule catalog and target list
bwcheck rules
bwcheck targets

# Check inbox compatibility for specific clients
bwcheck check --targets gmail,outlook,apple-mail email.html
```

Exit codes:

| Code | Meaning |
| --- | --- |
| `0` | No findings at/above `--fail-on` (default for `check`: `warning`) |
| `1` | Findings at/above threshold |
| `2` | Usage or I/O error |

`check` flags: `--format text|json`, `--fail-on warning|error|none` (default
`warning`), `--targets LIST` (default `bulwark`). `fix` flags: `--write`,
`--out DIR`, `--format text|json`, `--fail-on none|warning|error` (default
`none`), `--verbose`, `--targets LIST` (default `bulwark`; controls the
remaining-findings report, `fix` still applies Bulwark autofixes).

## Email-client compatibility targets

`--targets` selects which profiles to check. The default `bulwark` preserves
the original behavior; provider targets add caniemail-backed warnings:

| Target | Client |
| --- | --- |
| `gmail` | Gmail (web, iOS, Android) |
| `outlook` | Outlook (Windows desktop, Windows Mail, macOS, Outlook.com, iOS, Android) |
| `apple-mail` | Apple Mail / iCloud (macOS, iOS) |
| `yahoo` | Yahoo Mail |
| `samsung-email` | Samsung Email (Android) |
| `thunderbird` | Thunderbird (Windows, macOS) |
| `protonmail` | Proton Mail |
| `fastmail` | Fastmail (web) |

`--targets` accepts a comma-separated list; `all` means `bulwark` plus all
eight provider targets. Aliases `icloud`/`apple` → `apple-mail` and
`office365`/`o365`/`outlook.com` → `outlook` are accepted, and any other
caniemail client ID (for example `gmx`, `aol`, `hey`) can be passed directly.

```sh
# Provider checks only
bwcheck check --targets gmail,outlook templates/

# Bulwark checks plus provider checks
bwcheck check --targets bulwark,gmail,outlook,apple-mail templates/

# Everything
bwcheck check --targets all templates/
```

Provider rules are **warnings and are not autofixed** — rewriting unsupported
CSS safely requires a layout decision, so `fix` stays deterministic and
Bulwark-focused:

- `C001` — a CSS feature (for example `display: flex`, `position`, `transform`,
  CSS variables, gradients, `@media`) is unsupported or partially supported by
  a selected client. The message names the affected client and platforms and
  links the caniemail feature slug in brackets.
- `C002` — an HTML element/attribute (`<video>`, `<audio>`, `<picture>`,
  `<svg>`, `srcset`, `<style>`, input types, `popover`, `loading`, etc.) is
  unsupported or partial.
- `G001` — Gmail clipping heuristic: the HTML source exceeds Gmail's ~102 KB
  threshold (102,400 bytes). This is a size heuristic, not a render test.
- `O001` — CSS `background-image` is ignored by Outlook on Windows desktop and
  no VML fallback (`<v:rect>` / `<v:fill>`) was found in the document.

Each compatibility finding carries `targets` (affected client IDs) and
`feature` (caniemail slug) in JSON output, and reports list the resolved
`targets`.

Caveats: the matrix comes from the vendored caniemail snapshot
(<https://www.caniemail.com/api/data.json>, last update 2026-09-16; MIT
license, see [`internal/emailcheck/data/`](internal/emailcheck/data/)). It
reflects documented feature support, not live rendering in every client
version; caniemail itself updates as clients change. Use it to catch likely
problems early, not as a replacement for sending a test email.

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
| C001 | warning | CSS feature unsupported/partial in a selected email-client target (requires `--targets`) | Not autofixed |
| C002 | warning | HTML element/attribute unsupported/partial in a selected target (requires `--targets`) | Not autofixed |
| G001 | warning | Gmail ~102 KB clipping heuristic (requires `gmail` target) | Not autofixed |
| O001 | warning | Outlook Windows `background-image` without VML fallback (requires `outlook` target) | Not autofixed |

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

## GitHub Actions

Use the composite action directly; it builds `bwcheck` from source and does not
need a `setup-go` step in your workflow:

```yaml
name: Email checks

on: [push, pull_request]

permissions:
  contents: read

jobs:
  bulwark:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: kuyacarlo/bulwark-email-check@v1
        with:
          paths: emails/ templates/   # files or directories, space-separated
          fail-on: warning            # warning, error, or none
          targets: bulwark,gmail,outlook  # optional; default "bulwark"
```

Inputs: `paths` (default `.`), `fail-on` (default `warning`), `format` (`text`
or `json`), `fix` (`true` to rewrite files in place before checking),
`targets` (default `bulwark`; accepts `all` or any provider list).

Notes:

- Pin `@v1` to follow 1.x releases, or pin the exact tag (`@v1.0.0`) or a full
  commit SHA for a frozen workflow.
- `fix: true` edits files in the runner's workspace in place. If you need the
  fixed HTML afterwards, commit it or upload it as an artifact in a later step.
- Tested on `ubuntu-latest`. macOS runners should work; Windows runners are not
  tested.
- `check` exits 1 when findings meet `fail-on`. Use `fail-on: error` to block
  only on structural or forbidden-element errors (B001 body elements and B008),
  or `fail-on: none` to report without failing.

### pre-commit hooks

The repo ships [`.pre-commit-hooks.yaml`](.pre-commit-hooks.yaml) with two
hooks: `bwcheck` (check staged HTML files; default `bulwark` targets) and
`bwcheck-fix` (manual-stage autofix). Add to your `.pre-commit-config.yaml`:

```yaml
repos:
  - repo: https://github.com/kuyacarlo/bulwark-email-check
    rev: v1.2.0
    hooks:
      - id: bwcheck
        args: ["--targets", "bulwark,gmail,outlook", "--fail-on", "warning"]
      # Optional: run autofixes on demand:
      # pre-commit run bwcheck-fix --all-files
      - id: bwcheck-fix
```

Then run `pre-commit install` once and `pre-commit run --all-files` to test.
Without the framework, a plain `.git/hooks/pre-commit` works too:

```sh
#!/bin/sh
files=$(git diff --cached --name-only --diff-filter=ACM | grep -E '\.html?$' || true)
[ -z "$files" ] && exit 0
printf '%s\n' "$files" | xargs -r bwcheck check --fail-on warning --targets bulwark
```

### Use the CLI directly

```yaml
- uses: actions/setup-go@v7
  with:
    go-version: "1.26"
- run: go install github.com/kuyacarlo/bulwark-email-check/cmd/bwcheck@latest
- run: bwcheck check --fail-on warning templates/
```

## CI/CD

- [`.github/workflows/ci.yml`](.github/workflows/ci.yml): format, vet, `go test
  -race`, build, strict self-check of the clean fixture (Bulwark and `all`
  targets), fixture fix/re-check regression, provider fixture assertions,
  pre-commit hook validation, and JSON output smoke test.
- [`.github/workflows/release.yml`](.github/workflows/release.yml): on version
  tags (`vX.Y.Z`) it tests, cross-compiles linux/darwin/windows amd64+arm64
  archives with checksums, and publishes a GitHub release. Moving major tags
  (`v1`) are skipped, and assets are uploaded to an existing release if one was
  created in the web UI. It also builds and pushes the multi-arch container
  image to `ghcr.io/kuyacarlo/bulwark-email-check`.
- [`action.yml`](action.yml): reusable composite GitHub Action.
- [`.pre-commit-hooks.yaml`](.pre-commit-hooks.yaml): pre-commit framework hooks
  (`bwcheck`, `bwcheck-fix`).
- [`.github/dependabot.yml`](.github/dependabot.yml): weekly Go module,
  Actions, and Docker base image updates.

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
- `clean-minimal.html` — minimal fixture that passes with zero findings (for
  Bulwark and for all provider targets).
- `provider-issues.html` — email-client compatibility fixture: flex/grid,
  position, `@media`, `<style>`, `<video>`, and CSS `background-image`.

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
