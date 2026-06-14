# Changelog

All notable changes to this project are documented here.

## v1.0.0

### Added

- Initial `show-me` CLI for displaying images inline in Kitty graphics protocol
  compatible terminals, including Kitty, WezTerm, and Ghostty.
- Support for PNG, JPEG, GIF, BMP, TIFF, WebP, ICO, CUR, TGA, PBM, PGM, PPM,
  and PNM inputs.
- Aspect-preserving terminal fit, explicit width/height bounds, and optional
  transparent-image background compositing.
- Horizontal centering by default, with `--no-center` and `--center=false`
  opt-outs.
- Kitty graphics support probing before rendering, with `--force` and
  `SHOW_ME_FORCE=true` as explicit overrides.
- Defensive input controls via `SHOW_ME_MAX_BYTES` and `SHOW_ME_MAX_PIXELS`.
- Script-friendly controls for stdin input and non-terminal output via
  `--force` or `SHOW_ME_FORCE=true`.
- One-line Bash installer that downloads the latest release, verifies
  `SHA256SUMS`, and installs the `show-me` binary into a per-user bin directory.
- MIT license.

### CI / Testing

- CI now tests and builds on Linux, macOS, and Windows.
- Release workflow builds Linux, macOS, and Windows archives on `v*` tags and
  publishes a `SHA256SUMS` file with GitHub Releases.
