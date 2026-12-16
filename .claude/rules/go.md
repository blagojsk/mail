# Go

## Toolchain

- A `go` line at the newest stable Go, with a pinned `toolchain` line. `GOTOOLCHAIN` stays `auto`, Go's default: the
  `toolchain` line is the minimum, downloaded when the installed Go is older.
- A release is the tag `golang/vX.Y.Z`; `go get` resolves it. There is no binary to build.

## Gate

- In `golang/`, `$(go env GOROOT)/bin/gofmt -l`, the module's toolchain's own, prints nothing (read its output, not its
  exit code), then `go vet`, then `staticcheck` and `govulncheck` at pinned versions through `go run`, never added to
  `go.mod`.
- `go test -race ./...` through `scripts/coverage-floor.sh`, which needs cgo: the machine running the gate has a C
  toolchain. `RACE= scripts/coverage-floor.sh` runs it without `-race`.
- `.gitattributes` sets `*.go`, `go.mod`, `go.sum` and `*.sh` to `eol=lf`.

## Code

- `context.Context` first on I/O. Wrap errors with `%w`, test them with `errors.Is`. Inject the clock.
- Secrets are compared in constant time (`hmac.Equal`, `crypto/subtle`).
- The library takes no consumer's domain types in any signature: no `User`, `Order` or `Listing`. A change that would be
  easier with one is the wrong change.

## Tests

- Table-driven where it reads better. Fakes only at process boundaries. No live provider: `httptest` and an in-process
  `go-smtp` server, asserting the wire.
- Coverage floor: 90% statements per package (`scripts/coverage-floor.sh`), excluding `internal/mailtest`. Floors only
  go up.

## Dependencies

- No third-party runtime dependency. `go.mod` requires `github.com/emersion/go-smtp` and `github.com/emersion/go-sasl`
  (MIT), imported only by tests. An addition needs a written reason, measured against "is this genuinely more than a
  few hundred lines of well-scoped Go?", not convenience.
