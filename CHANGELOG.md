# Changelog

All notable changes to this project are documented here.

## Unreleased

### Changed

- The install script updates an existing binary instead of stopping when it finds
  one. It no longer uses `SHOW_ME_FORCE`.

## v1.2.0

### Added

- Render Markdown files ending in `.md` or `.markdown` as styled text, with
  clickable links, tables, task lists, alerts, code blocks, footnotes, and inline
  local images. This works in terminals without Kitty graphics support too, with
  image descriptions in place of the images.
- `--markdown` to read standard input, or files with other names, as Markdown.

## v1.1.0

### Added

- Support for HEIC and HEIF images, including iPhone photos, using a decoder
  written in Go.

### Security

- Apply `SHOW_ME_MAX_PIXELS` to the ICO or CUR entry that is actually decoded. A
  file with a corrupt first entry could get a larger second entry past the limit.
- Apply `SHOW_ME_MAX_PIXELS` across all icon entries tried. A small file with
  thousands of corrupt entries could keep the decoder busy for minutes.
- Escape control characters in error messages, so a file name cannot send
  commands to the terminal.
- Update `golang.org/x/image` to v0.49.0, which fixes GO-2026-5061,
  GO-2026-5062, GO-2026-5066, and GO-2026-6222 in the TIFF and WebP decoders.
- Build release binaries with the current stable Go release instead of the
  minimum version named in `go.mod`.

### Fixed

- Detect Kitty graphics support on macOS when the environment does not identify
  the terminal. The probe always timed out after two seconds.
- Probe the terminal inside tmux, GNU Screen, and Zellij instead of trusting
  environment variables inherited from the outer terminal.
- Probe the terminal when `TERM_PROGRAM` names another one, such as VS Code
  started from Kitty, instead of trusting variables it inherited.
- Leave room for the trailing newline when fitting to the terminal height, so the
  top row of a tall image no longer scrolls away.
- Turn JPEG photos and TIFF images upright using their orientation tag.
- Show lossy WebP images with full contrast. Black, white, and strong colors were
  washed out.
- Show GIFs whose first frame covers only part of the canvas at full canvas size.
- Keep partly transparent pixels in 32-bit icons that also carry a 1-bit mask.
- Choose between same-size cursor entries by bit depth, not hotspot position.
- Read plain PBM files that have no whitespace between samples, and PNM headers
  with a comment directly after a value.
- Clamp raw PNM samples above the declared maximum instead of wrapping them.
- Keep images within the terminal width when the terminal does not report its
  pixel size.
- Say that color-mapped TGA and animated WebP files are unsupported instead of
  reporting an unknown or invalid format.
- End the image transfer cleanly on Ctrl-C, so the terminal is not left waiting
  for the rest of it.
- Turn on escape sequence handling in Windows consoles that have it off.
- Name the file once in file errors, and shorten errors about corrupt PNM files.
- Report invalid flags once, and reject a repeated `-` before writing any image.
- Replace an existing binary atomically in the install script.

### Changed

- Accept flags after image paths, as in `show-me photo.jpg --width 40`. File names
  that start with `-` now need `--` before them wherever they appear.
- Show the remaining images when one cannot be read, then exit with an error.
- Shrink large images to the size they are shown at before sending them, when the
  terminal reports its size in pixels. This makes photos much faster over SSH.
- Encode images for the terminal several times faster. Large JPEG photos gain the
  most, and some images take more bytes to send.
- Building from source now requires Go 1.26.
- Release archives include the licenses, and releases are published only after
  tests pass.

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
