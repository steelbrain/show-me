# Contributing

`show-me` is a small command-line tool, so changes should keep the binary lean,
portable, and easy to audit.

## Development Loop

1. Gather context with `rg`, `go test`, and focused file reads before editing.
2. Keep changes in small, reviewable chunks.
3. Run `make test` before committing implementation changes.
4. Run `make build` before changes that affect release behavior.

## Coding Standards

- Prefer the Go standard library.
- Add dependencies only when they materially improve format support,
  portability, or safety. Add their license to `THIRD_PARTY_LICENSES`.
- Keep terminal protocol generation in isolated packages with deterministic
  tests.
- Decode untrusted image input with explicit byte and pixel limits.
- Do not shell out to terminal-specific tools.
- Keep commands non-interactive by default and safe for scripts.
- Keep command behavior covered at the package level; do not require an actual
  terminal for ordinary tests.
- Keep release builds single-binary and stripped with `-trimpath -ldflags="-s -w"`.

## Release Shape

The release artifact is a single `show-me` binary. Release builds should use:

```sh
go build -trimpath -ldflags="-s -w" ./cmd/show-me
```
