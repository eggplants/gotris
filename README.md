# gotris

[![Go Reference](
  <https://pkg.go.dev/badge/github.com/eggplants/gotris.svg>
)](
  <https://pkg.go.dev/github.com/eggplants/gotris>
) [![ci](
  <https://github.com/eggplants/gotris/actions/workflows/ci.yml/badge.svg>
)](
  <https://github.com/eggplants/gotris/actions/workflows/ci.yml>
) [![release](
  <https://github.com/eggplants/gotris/actions/workflows/release.yml/badge.svg>
)](
  <https://github.com/eggplants/gotris/actions/workflows/release.yml>
)

A Go port of [rbtris](https://github.com/eggplants/rbtris), which ports [shtris](https://github.com/ContentsViewer/shtris), a falling-block puzzle game for the terminal.

![demo](demo.gif)

## Install

```sh
# via mise
mise use -g github:eggplants/gotris

# via go
go install github.com/eggplants/gotris/cmd/gotris@latest

# via docker
docker run --rm -it ghcr.io/eggplants/gotris
```

## Usage

```sh
gotris [options]
```

| Option                | Effect                                                         |
| --------------------- | -------------------------------------------------------------- |
| `-d`, `--debug`       | Append debug logs to `./.log`                                  |
| `-l`, `--level LEVEL` | Starting level, 1 to 15 (default 1)                            |
| `--rotation MODE`     | `super` (default) or `classic`                                 |
| `--lockdown RULE`     | `extended` (default), `infinite` or `classic`                  |
| `--seed SEED`         | Seed for the order of pieces, 1 to 4294967295                  |
| `--theme THEME`       | `standard` (default, 256 colors) or `system` (16 colors)       |
| `--no-color`          | Don't display colors                                           |
| `--no-beep`           | Disable beep                                                   |
| `--hide-help`         | Don't show the key help on start                               |
| `-h`, `--help`        | Show help                                                      |
| `-V`, `--version`     | Show version                                                   |

| Key                | Action           |
| ------------------ | ---------------- |
| `←` / `→`          | Move left, right |
| `z`                | Rotate left      |
| `x`, `↑`           | Rotate right     |
| `c`                | Hold             |
| `↓`                | Soft drop        |
| `Space`            | Hard drop        |
| `Tab`, `F1`        | Pause, resume    |
| `R`                | Refresh screen   |
| `C`                | Toggle color     |
| `B`                | Toggle beep      |
| `H`                | Toggle help      |
| `Q`, `Esc` `Esc`   | Quit             |
| `Ctrl-C`           | Abort            |

The numpad works too: `4` `6` move, `1` `5` `9` and `3` `7` rotate, `0` holds, `2` soft drops and `8` hard drops.

## Development

```sh
mise install
mise generate git-pre-commit -w
```

## License

[MIT](LICENSE)

gotris is a port of [rbtris](https://github.com/eggplants/rbtris), a port of [shtris](https://github.com/ContentsViewer/shtris) by [IOE](https://github.com/ContentsViewer).
shtris is based on [bash-tetris](https://github.com/dkorolev/bash-tetris).
