# Fedora packaging (COPR)

`bwcheck` is published in the [kuya-carlo/bwcheck](https://copr.fedorainfracloud.org/coprs/kuya-carlo/bwcheck/)
COPR repository. Install with:

```sh
sudo dnf copr enable kuya-carlo/bwcheck
sudo dnf install bwcheck
```

## Building the SRPM

```sh
make srpm
# or: ./packaging/build-srpm.sh [git-ref]
```

This archives the current tag (`v<version>` from the spec, falling back to
`HEAD` with a warning) into `dist/bulwark-email-check-<version>.tar.gz`, embeds
it in `dist/bwcheck-<version>-<release>.src.rpm`, and leaves dependency
resolution to the build root. The vendored Go module tree (`vendor/`) is
committed so builds work offline under Mock/COPR.

## Submitting to COPR

```sh
copr-cli build kuya-carlo/bwcheck dist/bwcheck-*.src.rpm
copr-cli watch-build <build-id>
```

## Chroots

The project targets Fedora 44, Fedora 45, and Fedora Rawhide on x86_64. Those
chroots ship Go >= 1.26, which `golang.org/x/net` v0.65.0 requires. Fedora 43
and older are not enabled.
