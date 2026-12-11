# TeraBox CLI (tbc)

![tbc_logo](https://repository-images.githubusercontent.com/963345828/78ea40a2-977c-4de4-b24d-74d9f3cef4c6)

**English** · [Русский](README_ru.md) · [日本語](README_ja.md)

A simple and powerful command-line client for TeraBox, written in Go.
It supports `ls`-like file listing, memory-efficient split upload/download, and an interactive mode (REPL).

## ✨ Features

- **Unix-like Experience**: Familiar commands like `ls`, `cp`, `mv`, `rm`.
- **Rich Display**: `ls` command supports ANSI colors and grid display, automatically adjusting to terminal width.
- **Memory Efficient**: Implements streaming processing to minimize memory usage even during large file uploads/downloads.
- **GUI and CLI as separate programs**: `tbc` is the command-line client (with `tbc repl` for the interactive shell), `tbc-gui` is the desktop window. Each can be built and shipped without the other.
- **Progress Bar**: Visual progress bar for transfers.

## 📦 Installation

### Download Binary
Download the latest binary from the Releases page (Coming soon).

### Build from Source

Requires Go 1.24 or higher.

```bash
git clone https://github.com/yourusername/tbc.git
cd tbc

# CLI only (no C compiler needed)
CGO_ENABLED=0 go build -o tbc ./cmd/tbc

# GUI only (Fyne needs cgo: gcc; on Linux also libgl1-mesa-dev xorg-dev)
CGO_ENABLED=1 go build -o tbc-gui ./cmd/tbc-gui
```

Or use the build scripts, which take an optional target (`all` by default):

```bash
./build_linux.sh            # tbc and tbc-gui
./build_linux.sh cli        # tbc only
./build_linux.sh gui        # tbc-gui only
```

```powershell
.\build_windows.ps1                # tbc.exe and tbc-gui.exe
.\build_windows.ps1 -Target cli    # tbc.exe only
.\build_windows.ps1 -Target gui    # tbc-gui.exe only (no console window)
```

The Windows script embeds the icon and version info, so it needs `goversioninfo` (`go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest`).

### Release builds (Windows and Android)

`build_release.ps1` runs the tests and makes, in `release\`, a zip with `tbc-gui.exe` and a signed Android APK (`android/arm64`). It needs the `fyne` tool (`go install fyne.io/tools/cmd/fyne@latest`), and for Android the SDK and NDK (`ANDROID_HOME`, `ANDROID_NDK_HOME`, found in `%LOCALAPPDATA%\Android\Sdk` by default).

```powershell
.\build_release.ps1                # Windows zip + Android APK
.\build_release.ps1 -SkipAndroid   # Windows only
```

The APK is signed with `%USERPROFILE%\.tbc-signing\tbc-release.jks` (or `$env:TBC_KEYSTORE`); the password comes from `$env:TBC_KEYSTORE_PASS` or `keystore-password.txt` next to the key. Keep this key: an installed app can only be updated by an APK signed with the same key. Version and build number are in `cmd/tbc-gui/FyneApp.toml`.

### GUI languages

The GUI is available in Russian, English and Kyrgyz. The language is asked on the first start and can be changed in **☰ → Settings** (applied after a restart). The texts live in `internal/ui/locales/<code>.json` (keys are semantic identifiers such as `action.upload`; `%s`/`%d` are filled in by the program; `fyne.*` keys translate Fyne's own buttons). A `locales/<code>.json` placed next to `tbc-gui.exe` or next to the settings file replaces the built-in catalog, so a translation can be fixed without rebuilding.

## 🚀 Usage

### 🔑 Authentication

You need a TeraBox cookie (`ndus`). Get it via browser developer tools and set it in the `TERABOX_COOKIE` environment variable, or save it to a file and use the `-c` option.

The most reliable way is to copy the **whole `Cookie` request header** from `DevTools → Network` (any `/api/...` request), because some accounts also need `ndut_fmt`, `csrfToken` and `TSID` cookies in addition to `ndus`.

If your account uses another TeraBox frontend, point the client at its API host with `--base-url` (or `TERABOX_BASE_URL`), e.g. `--base-url https://dm.terabox.com`.

```bash
# Set via environment variable (PowerShell)
$env:TERABOX_COOKIE = "ndus=YOUR_COOKIE_VALUE"

# Or load from file
./tbc.exe -c cookie.txt ls
```

### 🌐 API host (`--base-url`)

Some accounts are served by a different TeraBox frontend, and `www.terabox.com` rejects the cookie issued there. In that case, point the client at the host from your browser's address bar. `--base-url` (alias `-u`) is a global option and applies to every command.

```powershell
# Full URL
.\tbc.exe --base-url https://dm.terabox.com ls

# Short alias; the https:// scheme is added automatically
.\tbc.exe -u dm.terabox.com ls

# Can also be placed after the command name
.\tbc.exe ls -u dm.terabox.com

# Combined with a cookie file
.\tbc.exe -c cookie -u https://dm.terabox.com get video.mp4
```

Inside interactive mode:

```text
tbc> -u https://dm.terabox.com ls
```

The value is resolved in this order: `--base-url`/`-u` → `TERABOX_BASE_URL` environment variable (can be set in `.env`) → `https://www.terabox.com`.

### 💻 Commands

```text
NAME:
   tbc - TeraBox CLI client
            Use `tbc repl` for interactive mode; the GUI is the separate tbc-gui program.

USAGE:
   tbc [global options] [command [command options]]

AUTHOR:
   SHA-5010

COMMANDS:
   ls       List files in a remote directory
   mv       Move remote files or directories
   cp       Copy remote files or directories
   rm       Remove remote files or directories
   mkdir    Make remote directory
   find     Search for files in a remote directory
   info     Show user information
   put      Upload files to TeraBox
   get      Download file from TeraBox
   df       Display disk usage of TeraBox storage
   help, h  Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --cookie-file string, -c string  TeraBox cookie file
       # if not specified, use TERABOX_COOKIE environment variable
   --base-url string, -u string     TeraBox API base URL
       # if not specified, use TERABOX_BASE_URL environment variable
   --help, -h  show help
```

### 💡 Examples

#### List Files (`ls`)
Supports standard `ls` flags like `-l` (long format), `-h` (human-readable), `-r` (reverse), `-t` (sort by time), and `-S` (sort by size).

```bash
tbc ls                  # List current directory
tbc ls /path/to/dir     # List specific directory
tbc ls -l               # Long listing (size, date, etc.)
tbc ls -lh              # Human-readable sizes
```

#### Download (`get`)
```bash
tbc get remote_file.mp4
tbc get -d ./downloads remote_file.mp4
```

#### Upload (`put`)
```bash
tbc put local_file.txt /remote/dir
```

#### Interactive Mode
Use `tbc repl` for the interactive shell. The desktop window is the separate `tbc-gui` program.

```bash
$ ./tbc.exe repl
tbc> ls -l
... (file list) ...
tbc> get video.mp4
... (download starts) ...
tbc> exit
```

## 📄 License

MIT License
