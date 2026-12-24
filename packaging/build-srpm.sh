#!/usr/bin/env bash
# Build a source RPM for bwcheck from a git ref (default: the v<version> tag).
#
# Usage: ./packaging/build-srpm.sh [git-ref]
# Output: dist/bwcheck-<version>-<release>.src.rpm
set -euo pipefail

cd "$(dirname "$0")/.."
spec="packaging/bwcheck.spec"

version=$(rpmspec -q --srpm --qf '%{VERSION}' "$spec" | head -n1 | tr -d '\r')
if [ -z "$version" ]; then
  echo "could not read Version from $spec" >&2
  exit 1
fi

ref="${1:-v$version}"
if ! git rev-parse -q --verify "refs/tags/$ref" >/dev/null 2>&1; then
  if [ "$#" -gt 0 ]; then
    echo "git ref not found: $ref" >&2
    exit 1
  fi
  echo "warning: tag $ref not found, packaging HEAD instead" >&2
  ref=HEAD
fi

prefix="bulwark-email-check-$version"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/rpmbuild"/{BUILD,RPMS,SOURCES,SPECS,SRPMS}
git archive --prefix="$prefix/" --format=tar.gz \
  -o "$work/rpmbuild/SOURCES/$prefix.tar.gz" "$ref"
cp "$spec" "$work/rpmbuild/SPECS/bwcheck.spec"

rpmbuild -bs "$work/rpmbuild/SPECS/bwcheck.spec" \
  --define "_topdir $work/rpmbuild" \
  --define "_sourcedir $work/rpmbuild/SOURCES" \
  --define "_srcrpmdir $work/rpmbuild/SRPMS" >/dev/null

outdir="${OUTDIR:-dist}"
mkdir -p "$outdir"
cp "$work/rpmbuild"/SRPMS/*.src.rpm "$outdir/"
echo "$outdir/$(basename "$(ls "$work/rpmbuild"/SRPMS/*.src.rpm)")"
