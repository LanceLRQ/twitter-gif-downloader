# tgd

English · [简体中文](README_zh.md)

Turn a video link into a GIF for sharing in a chat. `tgd` downloads the video with yt-dlp and converts it with FFmpeg. The default is 15 frames per second at 360 pixels wide. `xgd` is another name for the same command.

## Install

With Go 1.23 or later, run this from the repository root to install both commands:

```sh
go install ./cmd/...
tgd setup
```

Go installs the executables in `GOBIN`, or in the `bin` directory under `GOPATH` when `GOBIN` is empty. If your shell cannot find `tgd`, run `go env GOBIN GOPATH` and add the installation directory to your `PATH`. You can then run either command from any directory. `tgd setup` lists the installed versions of yt-dlp and FFmpeg and gives installation instructions for any missing tool.

Once the source is on the remote default branch or in a tagged release, both commands can also be installed without cloning:

```sh
go install github.com/LanceLRQ/twitter-gif-downloader/cmd/...@latest
```

To build just the local executable, run `go build -o tgd ./cmd/tgd`.

## Convert a video

Replace `"$URL"` with a single video link. Put options before the URL and the optional filename after it.

```sh
tgd "$URL"                            # Use the downloaded video's name
xgd "$URL" cat                        # Save cat.gif in the current directory
tgd -p small "$URL" cat-small
tgd --fps 12 --size 320 "$URL" cat-320.gif
tgd --max-file-size 512kb "$URL" cat-sticker
```

You can supply a path to an existing directory, such as `clips/cat.gif`. If the output file already exists, choose another name. Each conversion uses its own temporary download directory.

| Preset | Frames per second | Width |
| --- | ---: | ---: |
| `small` | 15 | 240 px |
| `default` | 15 | 360 px |
| `large` | 15 | 480 px |

Use `-p` or `--preset` to select a preset. `--fps` overrides the frame rate (minimum 10 fps), and `--size` or `--width` overrides the width in pixels (minimum 240 px). The height follows the video's aspect ratio.

### Progress and help

On startup, `tgd` prints the preset, frame rate, width and size limit. It then shows which step is running: checking dependencies, downloading, encoding or saving. In a terminal, the download shows the bytes received and transfer speed. When the total is known, a bar shows the percentage. During encoding, FFmpeg reports the video time processed. If yt-dlp provides a duration, you also get an encoding percentage.

Progress goes to standard error. Redirecting it to a file gives you the steps without animated bars. `--quiet` hides routine progress while keeping errors and size warnings. On success, standard output contains only the GIF path, so you can capture it in a script:

```sh
gif_path=$(tgd --quiet "$URL")
```

Run `tgd help`, `xgd --help` or either command with no arguments to see usage. An incomplete command such as `tgd --size 320` prints help and exits with an error. Chinese locales get Simplified Chinese help and status messages. Other locales get English.

## GIF size warnings

The default warning threshold for a WeChat sticker is 1 MB. Whether a GIF can be sent depends on the client. If the GIF exceeds the threshold, `tgd` prints a warning, keeps the file and exits successfully. A file exactly at the threshold passes. [Background on the default](docs/superpowers/specs/2026-11-28-tgd-cli-design.md#微信表情大小提醒)

| `--max-file-size` | Bytes |
| --- | ---: |
| `1k`, `1K`, `1kb`, `1KB` | 1024 |
| `1m`, `1M`, `1mb`, `1MB` | 1048576 |
| `1000000` or `1000000B` | 1000000 |

Use a positive integer. K and M use multiples of 1024. For a smaller GIF, try `--preset small` or lower the frame rate or width and choose a new filename.
