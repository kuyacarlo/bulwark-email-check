Name:           bwcheck
Version:        1.2.0
Release:        1%{?dist}
Summary:        Verifier and autofixer for Bulwark-safe HTML emails

License:        MIT
URL:            https://github.com/kuyacarlo/bulwark-email-check
# Source archive created from the matching git tag with git archive,
# prefixed bulwark-email-check-<version>/ as tar.gz.
Source0:        bulwark-email-check-%{version}.tar.gz

# Go binaries are stripped (-s -w); disable automatic debuginfo/debugsource
# subpackages, which otherwise fail with an empty debugsourcefiles.list.
%global debug_package %{nil}

BuildRequires:  golang >= 1.26

%description
bwcheck is a command-line tool that checks HTML emails for patterns that
Bulwark webmail's sanitizer and rich-text editor strip or flatten, and applies
deterministic autofixes where a safe transform exists. It encodes nine rules
(B001-B009), supports text and JSON reports for CI pipelines, and can rewrite
templates in place or to a separate output directory.

%prep
%autosetup -n bulwark-email-check-%{version}

%build
export GOFLAGS="-mod=vendor"
export GOPROXY="off"
export GOSUMDB="off"
export GOTOOLCHAIN="local"
export CGO_ENABLED=0
export GOPATH="%{_builddir}/gopath"
export GOCACHE="%{_builddir}/gocache"
go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=%{version}" \
    -o bin/bwcheck ./cmd/bwcheck

%check
export GOFLAGS="-mod=vendor"
export GOPROXY="off"
export GOSUMDB="off"
export GOTOOLCHAIN="local"
export CGO_ENABLED=0
export GOPATH="%{_builddir}/gopath"
export GOCACHE="%{_builddir}/gocache"
go test ./...

%install
install -Dpm 0755 bin/bwcheck %{buildroot}%{_bindir}/bwcheck

%files
%license LICENSE
%doc README.md docs/VERIFICATION.md
%{_bindir}/bwcheck

%changelog
* Thu Dec 24 2026 kuya-carlo <106532351+kuya-carlo@users.noreply.github.com> - 1.2.0-1
- Release 1.2.0 (email-client compatibility targets, pre-commit hooks)

* Thu Dec 24 2026 kuya-carlo <106532351+kuya-carlo@users.noreply.github.com> - 1.1.0-1
- Release 1.1.0 (container image published to GHCR)

* Thu Dec 24 2026 kuya-carlo <106532351+kuya-carlo@users.noreply.github.com> - 1.0.0-1
- Release 1.0.0

* Thu Dec 24 2026 kuya-carlo <106532351+kuya-carlo@users.noreply.github.com> - 0.1.1-1
- Release 0.1.1
- Disable automatic debuginfo subpackages for the stripped Go binary
