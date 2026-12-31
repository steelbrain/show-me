# show-me Agent Instructions

Follow these instructions when working in this repository. They are specific to
`github.com/steelbrain/show-me`, a small Go CLI that displays local images and
Markdown files inline in Kitty graphics protocol compatible terminals.

## Project Shape

- The only shipped command is `cmd/show-me`; keep it a single static-friendly Go
  binary with no runtime helper commands.
- `internal/cli` owns argument parsing, environment variables, terminal checks,
  sizing, centering, stdin/file handling, and user-visible errors.
- `internal/imgdecode` owns defensive reads, format detection, pixel/byte
  limits, background compositing, and PNG normalization.
- `internal/kitty` owns Kitty graphics protocol output and support probing.
- `internal/ico`, `internal/pnm`, and `internal/tga` are local image decoders.
  Keep parser changes deterministic and covered with focused package tests.
- `internal/markdown` parses Markdown and lays it out as styled terminal text. It
  does not touch files or the terminal: `internal/cli` resolves links and images.
- Public behavior is documented in `README.md`; release history is summarized in
  `CHANGELOG.md`.

## Validate Before Editing

- Read the files you plan to modify plus their callers or tests before changing
  code.
- Search existing patterns with `rg` before adding new flags, environment
  variables, decoders, terminal behavior, or release workflow logic.
- Confirm CLI-visible behavior against both `README.md` and the `usage` string
  in `internal/cli/cli.go`; keep them in sync.
- Confirm release/build assumptions against `Makefile`,
  `.github/workflows/ci.yml`, and `.github/workflows/release.yml`.
- For unclear conventions, find two local examples before inventing a new one.

## Implementation Rules

- Prefer the Go standard library. Add dependencies only when they materially
  improve image format support, portability, or safety.
- Do not shell out to terminal-specific tools. Terminal support must remain
  internal to this binary.
- Preserve safe defaults: non-terminal stdout and unsupported terminals must be
  rejected unless `--force` or `SHOW_ME_FORCE=true` is set. Markdown does not need
  graphics support; its images fall back to their descriptions.
- Text from a Markdown file must pass through `sanitize` or `escapeAddress` in
  `internal/markdown` before it is written.
- Preserve defensive input handling. Decode untrusted input only after byte and
  pixel limits have been applied.
- Keep ordinary tests independent of a real terminal by using fakes around the
  `Terminal` interface.
- Keep Kitty protocol generation isolated in `internal/kitty`; direct escape
  sequence assertions belong in deterministic tests.
- Keep release builds single-binary and stripped with
  `-trimpath -ldflags="-s -w"`.
- Do not change supported formats, flags, environment variables, or safety
  limits without updating tests and user-facing docs.

## Verification

- For code changes, run `make test` and `make vet` before committing.
- For CLI behavior changes, add or update `internal/cli` tests and verify the
  help text, README examples, and error guidance still match.
- For decoder changes, add package-level tests for valid input, malformed input,
  truncation, dimensions, alpha/background behavior when relevant, and advertised
  format names.
- For Kitty protocol changes, test chunking, placement fields, support probing,
  and terminal fallback behavior without requiring an actual terminal.
- For release behavior changes, run `make build` and check the release workflow
  matrix stays aligned with README release claims.
- Documentation-only changes do not require Go tests unless they change commands,
  flags, supported formats, or release instructions.

## Git Conventions

- New branches must use `steelbrain/<descriptive-kebab-case-name>`.
- Keep changes small and independently reviewable. Do not commit unrelated
  working-tree changes.
- Commit messages must be present tense and imperative, with a first line no
  longer than 72 characters.
- Documentation-only commit titles must include `[ci skip]`.
- Use these emoji prefixes when they fit:
  - `:new:` for new functionality.
  - `:bug:` for bug fixes.
  - `:art:` for structure or formatting improvements.
  - `:racehorse:` for performance improvements.
  - `:fire:` for removing code or files.
  - `:memo:` for documentation.
  - `:white_check_mark:` for tests.
  - `:arrow_up:` or `:arrow_down:` for dependency changes.
  - `:lock:` for security.
  - `:green_heart:` for CI fixes.
  - `:shirt:` for linter cleanup.
  - `:non-potable_water:` for memory leak fixes.
- If no emoji fits, omit it rather than forcing one.
