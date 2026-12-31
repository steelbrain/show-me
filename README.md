# show-me

Show local images and Markdown files directly in your terminal.

`show-me` is a small Go command-line tool for terminals that support the Kitty
graphics protocol, including Kitty, WezTerm, and Ghostty. Point it at an image
file and it decodes the image locally, fits it to your terminal, and writes the
terminal graphics escape sequences itself. Markdown files are rendered as styled
text with their images inline.

![show-me rendering the Blue Marble image in a terminal](docs/demo.png)

## Install

Install the latest prebuilt binary:

```sh
curl -fsSL https://raw.githubusercontent.com/steelbrain/show-me/main/scripts/install.sh | bash
```

The installer verifies the download checksum and installs `show-me` to
`~/.local/bin` by default. Set `SHOW_ME_INSTALL_DIR=/path/to/bin` to choose a
different directory, `SHOW_ME_VERSION=v1.0.0` to install a specific release, or
`SHOW_ME_FORCE=1` to reinstall over an existing binary.

With Go installed:

```sh
go install github.com/steelbrain/show-me/cmd/show-me@latest
```

## Quick Start

```sh
show-me photo.jpg
show-me --width 60 diagram.tiff
show-me --no-center sprite.png
show-me --background white transparent-logo.png
cat image.ppm | show-me -
show-me README.md
cat notes.txt | show-me --markdown -
```

Use `-` to read one image, or Markdown with `--markdown`, from standard input. By default, `show-me` refuses to
write escape sequences when stdout is not a terminal or when the terminal
does not report Kitty graphics support. Markdown files need a terminal, but not
graphics support. Use `--force` when intentionally piping
or capturing output, or when the support probe is wrong for a Kitty-compatible
terminal.

Supported inputs: BMP, CUR, GIF, HEIC/HEIF, ICO, JPEG/JPG, PBM, PGM, PNG, PNM,
PPM, TGA, TIFF/TIF, and WebP. All supported inputs are decoded locally, checked
against byte and pixel limits, and re-encoded as PNG for terminal transfer.
HEIC, JPEG, and TIFF images are turned upright using their stored orientation.
Animated GIFs show their first frame. Animated WebP and color-mapped TGA files
are not supported.

## Markdown

Files ending in `.md` or `.markdown` are rendered as GitHub Flavored Markdown:
headings, lists, task lists, tables, quotes, alerts such as `> [!NOTE]`, code
blocks, footnotes, and common HTML tags. Use `--markdown` for standard input and
for files with other names.

- Text wraps to the terminal width, or to `--width` if that is smaller. Code is
  not wrapped, so it can be copied in one piece.
- Links are clickable in terminals that support OSC 8 hyperlinks, including
  Kitty, WezTerm, and Ghostty. Relative links open the local file. In terminals
  that are not known to support them, the address follows the link text, or
  the table that the link is in.
- Tables shrink to fit by wrapping their cells. A table with too many columns for
  the width is written as a list of `header: value` lines. So are HTML tables that
  have images, or code that does not fit.
- Local images are shown at their own size, or at the `width` of an HTML `<img>`,
  and shrunk to fit the terminal and `--height`. `--background` applies to them.
- An image that is a link gets a clickable caption below it.
- Images inside Markdown tables, remote images, and images that cannot be read are
  replaced by their description. `show-me` never downloads anything.

The other placement flags do not affect Markdown.

## Options

```text
show-me [flags] <file> [...]

-h, --help               show help
    --list-formats       list supported input formats
    --markdown           read all inputs as Markdown, whatever their names
-w, --width int          placement width in terminal cells, or Markdown text width
    --height int         placement height in terminal cells, or the limit for images in Markdown
    --fit                fit within terminal or explicit size while preserving aspect ratio (default true)
    --no-fit             disable automatic aspect-preserving fit
    --center             center placement horizontally when terminal size is known (default true)
    --no-center          disable horizontal centering
    --background string  background for transparent pixels: none, white, black, name, or hex (default "none")
    --force              skip terminal checks and write escape sequences anyway
    --no-newline         do not print a newline after each file
    --no-cursor-move     ask the terminal not to move the cursor after placement
```

Flags can come before or after file paths. Put `--` before file names that start
with `-`. If one file cannot be read, the others are still shown and `show-me`
exits with an error.

With `--fit` enabled, `show-me` decodes each image before choosing placement. If
no size is supplied, it fits within the current terminal while preserving the
image aspect ratio. If both `--width` and `--height` are supplied, they are
treated as maximum bounds unless `--no-fit` or `--fit=false` is set.

When the terminal reports its size in pixels, images larger than their placement
are shrunk to it before they are sent. Use `--no-fit` without a size to send the
full resolution.

Images are horizontally centered by default when terminal size and display width
are known. Use `--no-center` or `--center=false` to render at the current cursor
column.

`--background` controls how transparent pixels are handled before the PNG is
sent to the terminal. The default is `none`, which preserves transparency. Use
`white`, `black`, `red`, `green`, `blue`, `yellow`, `cyan`, `magenta`,
`gray`/`grey`, or hex colors such as `#fff`, `#ffffff`, or `#ffffffff` to
composite transparent images over a background.

## Environment

```text
SHOW_ME_FORCE=true       skip terminal checks and write escape sequences anyway
SHOW_ME_MAX_BYTES=n      maximum input bytes per file (default 104857600)
SHOW_ME_MAX_PIXELS=n     maximum decoded pixels per image (default 64000000)
```

The size limits are defensive controls for untrusted input. They cap how much
data `show-me` reads and how large an image may expand after decoding.

## Safety

- No shell-outs to terminal-specific tools.
- Refuses non-terminal stdout, and refuses to show image files in terminals that
  do not report Kitty graphics support, unless `--force` or `SHOW_ME_FORCE=true` is set.
- Limits input size with `SHOW_ME_MAX_BYTES` (default 100 MiB).
- Limits decoded dimensions with `SHOW_ME_MAX_PIXELS` (default 64,000,000
  pixels).
- Replaces control characters in Markdown files, so they cannot send commands to
  the terminal.
- Sends direct Kitty graphics chunks no larger than 4096 base64 bytes.

## Development

```sh
make test
make vet
make build
```

## License

MIT. See [LICENSE](LICENSE). Licenses of included software are in
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
