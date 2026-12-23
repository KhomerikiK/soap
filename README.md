# soap

Soap for your Mac.

soap is a terminal app for macOS. It finds junk, developer caches, large files, duplicate files and
unused apps, and it frees that space. It also shows what runs on your Mac: listening ports, network
connections and memory use.

Every clean-up shows a preview first. Most items go to the Trash, and you can put them back.

## Screens

Open soap and press a number key to switch screens.

| Key | Screen      | What it shows |
|-----|-------------|---------------|
| `0` | Home        | A dashboard: disk, memory, CPU, network, the things that need attention, and past clean-ups |
| `1` | Ports       | Listening ports, with the process or Docker container behind each port |
| `2` | Network | Network connections, grouped by app, with the owner of each IP address (after `soap update-db`) |
| `3` | Memory      | Memory pressure and the apps that use the most memory |
| `4` | Cleanup        | App caches, browser caches, logs and crash reports, the Trash, iOS device backups |
| `5` | Developer         | Xcode data, simulators, Docker images and build cache, package caches, build folders in old projects |
| `6` | Disk        | A browser of your home folder, largest items first |
| `7` | Duplicates       | Sets of identical files in your own folders, with a suggested copy to keep |
| `8` | Apps        | Your apps, unused apps first, with their leftover files, and the leftovers of apps you removed |

Developer knows these package caches: npm, Yarn, pnpm, Composer, Gradle, CocoaPods, pip, Go and Homebrew.
In your projects it finds `node_modules`, `vendor`, `.venv`, `Pods`, `target`, `.next`, `.nuxt`,
`.turbo`, `.svelte-kit` and Gradle `build` folders.

## Install or update

Soap runs on macOS 13 Ventura or later on Apple silicon and Intel Macs.
### Install [Soap v0.2.0](https://github.com/KhomerikiK/soap/releases/tag/v0.2.0)

The universal binary includes both architectures. No Go toolchain or sudo is
needed. This installs or replaces `~/.local/bin/soap` after verifying the
archive against the release's SHA-256 checksum.

```bash
(
  set -e
  work="$(mktemp -d)"
  cd "$work"
  base=https://github.com/KhomerikiK/soap/releases/download/v0.2.0
  archive=soap-macos-universal.tar.gz
  curl -fsSLO "$base/$archive"
  curl -fsSLO "$base/$archive.sha256"
  shasum -a 256 -c "$archive.sha256"
  tar -xzf "$archive" soap
  mkdir -p "$HOME/.local/bin"
  install -m 755 soap "$HOME/.local/bin/soap"
  "$HOME/.local/bin/soap" --help
)
```

For future updates, use `base=https://github.com/KhomerikiK/soap/releases/latest/download`
in the same commands. The binary is ad hoc signed and has no Apple notarization.

### Install with Go

With Go 1.27.3 or later and the Xcode Command Line Tools installed, run the
following for v0.2.0. Use `@main` in place of `@v0.2.0` for development builds.

```bash
mkdir -p "$HOME/.local/bin" &&
  GOBIN="$HOME/.local/bin" CGO_ENABLED=1 go install github.com/KhomerikiK/soap/cmd/soap@v0.2.0 &&
  "$HOME/.local/bin/soap" --help
```

### Start Soap

```bash
"$HOME/.local/bin/soap"
```

To run `soap` from any directory, add the following line once to `~/.zshrc`
and open a new terminal window. Putting this directory first also gives the new
copy priority over an older installation in `/usr/local/bin`.

```bash
export PATH="$HOME/.local/bin:$PATH"
```

Run `command -v soap` to check which copy your shell uses.

## Use

`soap` with no arguments opens the terminal UI. Press `?` to understand the selected item or `H` to see all keys.

| Key | Action |
|-----|--------|
| `0`–`8` | Switch screen |
| `j` `k` or `↓` `↑` | Move |
| `enter` | Open a finding, folder or group. In Memory, expand an app or inspect an individual process. |
| `space` | Select or deselect an item |
| `a` | Select the safe items only (Cleanup, Developer) |
| `d` / `D` | Select all copies except the kept one in this set / every set (Duplicates) |
| `c` | Preview all selected items, including those outside the filter |
| `y` / `n` | Confirm or cancel an action |
| `v` | View the latest clean-up results |
| `?` | Explain the selected item, risks and consequences |
| `H` | Show keyboard shortcuts |
| `P` | Review permissions and incomplete scans from any screen |
| `t` | Toggle friendly names and technical information |
| `g` | Switch between app groups and individual processes in Memory |
| `Page Up` / `Page Down` | Scroll the selected row's details in a wide window |
| `h` | Show past clean-ups; `u` puts a trashed item back |
| `x` / `X` | Stop the selected process; `X` forces it |
| `/` | Filter rows |
| `r` | Scan again |
| `q` | Quit |

Use `j` and `k` or the arrow keys to scroll previews, results and help. Press `esc` to go back.

### Understanding a row

The inspector works offline. Use `?` at any window size and Page Up or Page Down to
read longer entries. The technical view includes executable names, process IDs,
full paths or cleanup identifiers where available. Switching views keeps the
same action targets. Stopping a child process can disrupt the rest of its app.

Soap groups a virtual machine with an app when its parent process belongs to that
app bundle and runs as the same user. If macOS hides the relationship, Soap shows
**Virtual machine**. A local web address is a suggestion based on the listening
port. Soap does not probe the service. Node.js project labels come from local
`node_modules` entry scripts.

Apps uses an App Store receipt to identify Mac App Store installations. Other
sources are shown as unknown. Duplicates suggests a keeper based on location,
creation date and path length. Identical contents alone cannot prove which copy
came first.

### Layout and colors

Soap fits an 80×20 terminal. At 100 columns Home shows CPU, memory, storage and network
cards. At 130 columns the other screens show details for the selected row. At 160 columns
Home adds a list of network activity by app. Cleanup previews use the full width.

Soap uses the terminal background to choose a light or dark palette. If true color or
background detection is unavailable, it uses the terminal's own colors. The default
background stays transparent. Set `SOAP_THEME` to `auto`, `dark`, `light`, `native` or `mono`
to choose a theme. A nonempty `NO_COLOR` overrides the theme and disables color.

```sh
SOAP_THEME=light soap
SOAP_THEME=native soap
```

### Reading the meters

The status line shows the refresh interval or whether live updates are paused.

- Network compares each app's combined download and upload rate with the busiest app.
- Memory shows each app's share of physical RAM. Disk shows each item's share of its folder.
- Cleanup and Developer compare each category with the total found on that screen. Home highlights
  the portion marked safe to clean in green.
- During a scan, a spinner shows activity. A progress bar appears when the total is known.

### Command line

Each subcommand prints the same data as a screen, for scripts. Most of them take `--json`.

```text
soap ports              listening ports
soap conns              connections, grouped by app (--loopback includes this Mac)
soap mem                memory use and the top apps
soap junk               junk soap can clean
soap dev                developer junk soap can clean
soap disk [path]        the largest items in a folder (your home folder by default)
soap dupes              sets of identical files
soap apps               apps, unused first, with their leftovers
soap clean --safe       clean what the UI selects by default
soap clean <id>...      clean items by their IDs (from junk, dev, disk, dupes or apps)
soap clean --dry-run    show what would be cleaned, and stop
soap history            past clean-ups
soap restore <id>       put an item from the Trash back where it was
soap kill :<port>       stop the process on a port (or: soap kill <pid>)
soap update-db          download the IP owner database (about 11 MB, from iptoasn.com)
```

Exit codes: `0` success, `1` error or cancelled, `2` nothing matched.

## How soap cleans

- **Nothing goes without a preview.** In the UI you select items, press `c`, read the preview and
  press `y`. `soap clean` asks before it starts. Use `--dry-run` to only look.
- **Each item says how it goes.**
  - **To the Trash:** Disk, Duplicates, Apps, Xcode archives and iOS device backups. You can put them
    back: press `h` and then `u`, or run `soap restore <id>`.
  - **Removed for good:** caches and logs that rebuild by themselves, project build folders that
    you reinstall (the item says how, such as `composer install`), and emptying the Trash.
  - **The tool's own command:** Docker images and build cache, old simulators and runtimes, and the
    Go, pnpm and Homebrew caches run that tool's own clean-up, such as `docker builder prune -a -f`
    or `brew cleanup --prune=all`.
- **Only safe items are selected by default.** You select everything else yourself.
- **soap never** asks for an admin password, runs clean-ups with `sudo`, removes Apple's own apps,
  or removes an app that is running.
- soap keeps a history of every clean-up in `~/Library/Application Support/soap/history.jsonl`.

## Permissions

Press **`P`** on any screen to review access. Soap uses the terminal name reported
by your environment as a hint. If you use a multiplexer, check the terminal app
that started it.

- Move with `j` and `k` or the arrow keys. Press `Enter` to open the selected pane
  in System Settings › Privacy & Security. You decide whether to change access.
- Press `r` to check whether Soap can list Documents, Downloads, Desktop and the
  Trash. macOS may ask for consent. A readable Trash only confirms access to
  that folder. Unreadable files can also be caused by ownership or other errors.
- Rechecking refreshes affected scans that are already in use. Soap preserves
  Disk marks and duplicate selections. Finish reviewing them before rescanning
  those screens manually. If access stays blocked, quit and reopen your terminal.
- Press `Esc` to return to the previous screen.

**Full Disk Access is optional.** Enabling it for your terminal also gives other
commands run there broader access. Prefer Files & Folders when only a specific
folder is needed. App Management applies to removing protected apps. Automation
consent applies per app when requesting a normal quit. Soap never tests these
permissions by quitting or deleting anything.

## Settings

soap writes its settings to `~/Library/Application Support/soap/config.json` the first time it runs:

```json
{
  "project_roots": ["~/Projects"],
  "stale_days": 30,
  "dupes_min_mb": 1,
  "unused_days": 30
}
```

| Setting | Meaning |
|---------|---------|
| `project_roots` | The folders where Developer looks for your projects |
| `stale_days` | Developer offers a project's build folders when the project didn't change for this many days |
| `dupes_min_mb` | Duplicates leaves out files smaller than this many MB |
| `unused_days` | Apps calls an app unused when you didn't open it for this many days |

## Build from source

You need Go 1.27.3 or later, and the Xcode Command Line Tools, because soap calls macOS APIs
through cgo:

```bash
xcode-select --install
```

```bash
git clone https://github.com/KhomerikiK/soap.git
cd soap
go build -o soap ./cmd/soap
./soap
```

Run the tests with `go test ./...`. The tests never touch your home folder, your apps or your Trash.

To make the universal release build (Apple silicon and Intel, macOS 13 or later):

```bash
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 CGO_CFLAGS="-mmacosx-version-min=13.0 -O2" CGO_LDFLAGS="-mmacosx-version-min=13.0"
mkdir -p dist
GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/soap-arm64 ./cmd/soap
GOARCH=amd64 CC="clang -arch x86_64" go build -trimpath -ldflags="-s -w" -o dist/soap-amd64 ./cmd/soap
lipo -create -output dist/soap dist/soap-arm64 dist/soap-amd64
codesign -s - -f dist/soap
codesign --verify --strict --all-architectures dist/soap
lipo dist/soap -verify_arch arm64 x86_64
(
  cd dist &&
    COPYFILE_DISABLE=1 tar -czf soap-macos-universal.tar.gz soap &&
    shasum -a 256 soap-macos-universal.tar.gz > soap-macos-universal.tar.gz.sha256
)
```

## Uninstall

```bash
rm "$HOME/.local/bin/soap"
```

If you previously installed to `/usr/local/bin`, that copy can be removed separately
with `sudo rm /usr/local/bin/soap`.

To also remove the settings, the history and the IP database:

```bash
rm -rf ~/Library/Application\ Support/soap ~/Library/Caches/soap
```
