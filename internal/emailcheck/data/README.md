# Vendored caniemail data

- `caniemail.json`: unmodified snapshot of <https://www.caniemail.com/api/data.json>
  (last update date in file: 2026-09-16; SHA-256 `7328f873fae3bb24455d10bf3005464b2af12cbbcc5b54da51683d4911235628`).
- `caniemail.LICENSE`: MIT license from
  <https://github.com/hteumeuleu/caniemail> (Copyright (c) 2019 Rémi Parmentier).

Refresh with:

```sh
curl -sS https://www.caniemail.com/api/data.json -o internal/emailcheck/data/caniemail.json
```

Then update `docs/VERIFICATION.md` and run `go test ./...`.
