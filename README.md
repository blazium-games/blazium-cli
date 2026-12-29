<p align="center">
  <img src="docs/media/banner.png" alt="Blazium CLI: install editors, start projects and drive a running editor from your terminal or CI" width="100%">
</p>

<p align="center">
  <a href="https://blazium.app/download/cli"><b>Download</b></a> ·
  <a href="https://docs.blazium.app">Docs</a> ·
  <a href="https://blazium.app/chat">Discord</a> ·
  <a href="https://blazium.app">Blazium Engine</a> ·
  <a href="https://blazium.app/download/hub">Blazium Hub</a>
</p>

# Blazium CLI

`blazium-cli` is the command-line companion to the [Blazium Engine](https://blazium.app). It installs and switches editors, downloads project starters, keeps a list of your projects and opens each one in the right editor. It can also talk to an editor that is already running, so scripts, CI jobs and AI agents can do what you would otherwise do by hand. Uploads to Steam, itch.io and other stores are built in too.

It is free and open source under the MIT license, for Windows and Linux. The [Blazium Hub](https://blazium.app/download/hub) installer includes it.

![A real terminal session: install an editor, download a starter, register and open it, then drive the running editor](docs/media/cli-tour.gif)

<sub>A real session recorded on Windows. You can also watch the <a href="docs/media/cli-tour.mp4">MP4</a>. The user folder in paths is shortened and the remote-control token is hidden. Nothing else is edited.</sub>

## What you can do

### Install and switch editors

Get any Blazium release, preview or nightly build, with or without C# and export templates. Each editor gets its own folder, and you choose which one is the default.

```text
blazium-cli install 0.9.83
blazium-cli install nightly --templates
blazium-cli editors default 0.9.83
```

### Start a project from a starter

Starters are small, working projects: a 2D platformer, a 3D racer, menus, a LAN game and more. List them, then unpack one into a folder.

```text
blazium-cli starters list
blazium-cli starters download template_2d_platformer --dir MyPlatformer
blazium-cli projects add ./MyPlatformer
```

### Open and run projects

`open` starts the editor that matches the project. `run` plays the main scene. `projects` lists everything you have registered, the same list the Hub shows.

```text
blazium-cli open ./MyPlatformer
blazium-cli run ./MyPlatformer
blazium-cli projects
```

### Drive a running editor

When the CLI opens a project, it connects to the editor's remote-control server. From then on you can read its status and logs, run commands, run tests and take screenshots, all from the terminal.

```text
blazium-cli remote status
blazium-cli remote logs --limit 50
blazium-cli remote snapshot editor -o editor.png
blazium-cli remote autowork run --wait
```

<p align="center">
  <img src="docs/media/editor-snapshot.png" alt="The Blazium editor with the 2D platformer starter open, captured by blazium-cli remote snapshot" width="80%">
  <br><sub><code>editor.png</code> from the session above, captured by <code>blazium-cli remote snapshot editor</code>.</sub>
</p>

### Work with AI coding agents

<!-- generated from games_docs/connectors.json -->
[Blazium Engine connectors](https://blazium.app/connectors) use a local editor and a private token. The table describes the CLI profiles. Plugin installation and agent rosters have separate client requirements.

| Local editor | Client setup |
| --- | --- |
| Project MCP | [Claude Code](https://docs.blazium.games/docs/connectors#claude), [Codex CLI](https://docs.blazium.games/docs/connectors#codex), [Cursor](https://docs.blazium.games/docs/connectors#cursor), [VS Code with Copilot](https://docs.blazium.games/docs/connectors#vscode), [GitHub Copilot CLI](https://docs.blazium.games/docs/connectors#copilot), [Grok Build](https://docs.blazium.games/docs/connectors#grok), [Antigravity](https://docs.blazium.games/docs/connectors#antigravity), [OpenCode V2](https://docs.blazium.games/docs/connectors#opencode), [OpenCode V1](https://docs.blazium.games/docs/connectors#opencode-v1), [Devin Desktop and CLI](https://docs.blazium.games/docs/connectors#devin), [Kiro](https://docs.blazium.games/docs/connectors#kiro), [Gemini CLI](https://docs.blazium.games/docs/connectors#gemini), [Zed](https://docs.blazium.games/docs/connectors#zed), [Amp](https://docs.blazium.games/docs/connectors#amp), [Roo Code](https://docs.blazium.games/docs/connectors#roo) |
| User-wide MCP only | [Goose](https://docs.blazium.games/docs/connectors#goose), [Cline CLI](https://docs.blazium.games/docs/connectors#cline), [Hermes Agent](https://docs.blazium.games/docs/connectors#hermes), [OpenClaw](https://docs.blazium.games/docs/connectors#openclaw) |
| ACP presets | [Claude Code](https://docs.blazium.games/docs/connectors#claude), [Codex CLI](https://docs.blazium.games/docs/connectors#codex), [GitHub Copilot CLI](https://docs.blazium.games/docs/connectors#copilot), [Grok Build](https://docs.blazium.games/docs/connectors#grok), [Antigravity](https://docs.blazium.games/docs/connectors#antigravity), [OpenCode V2](https://docs.blazium.games/docs/connectors#opencode), [OpenCode V1](https://docs.blazium.games/docs/connectors#opencode-v1), [Kiro](https://docs.blazium.games/docs/connectors#kiro), [Hermes Agent](https://docs.blazium.games/docs/connectors#hermes), [Gemini CLI](https://docs.blazium.games/docs/connectors#gemini) |

For store pages, builds and libraries, use the separate [Blazium Games connectors](https://docs.blazium.games/docs/connectors).
<!-- end generated connectors -->

Run `blazium-cli skill list --json` for the installed CLI's current agent IDs, skill directories and MCP configuration paths. Select `--scope global` to check user settings. A missing path means that the client reads only the other scope.

For a project, launch the editor and give the coding client access to `BLAZIUM_MCP_TOKEN` in its private environment. Keep the token out of files shared with your project. Replace `codex` with the client ID you want.

```sh
blazium-cli skill install --agent codex --scope project
blazium-cli skill mcp-setup --agent codex --scope project
blazium-cli doctor --json
```

By default the client starts `blazium-cli mcp` over stdio. For Codex at the default editor address, setup adds the names `BLAZIUM_MCP_URL` and `BLAZIUM_MCP_TOKEN` to [env_vars](https://developers.openai.com/codex/mcp/). Their values stay out of the generated file. Set the token in the environment that launches Codex. Leave the URL unset for the default local editor. If you use a different address, check that it points to your own editor before setting the token.

Claude Code (project file), Copilot CLI, Gemini CLI, Hermes, OpenClaw and Roo Code get references to the same two names in the server's `env`, because most of these clients hide variables from local servers unless the entry asks for them.

If Codex, Copilot CLI, Gemini CLI, Hermes, OpenClaw or Roo Code lists the tools but search returns 401, rerun `mcp-setup` for the scope you used, restart the client and ask it to read the project name. Save any custom changes to the Blazium entry before running setup again.

For a direct HTTP connection, use `--transport http` and configure the editor bearer token in private client settings. Codex reads `BLAZIUM_MCP_TOKEN` for the default editor address.

If an editor tool reports HTTP 401, check that the client has the current editor session’s MCP token in its private environment. A project’s remote control token serves a different purpose. HTTP 403 means the editor refused access. Check session permissions. These failures return exit code 4. Use `blazium-cli api refresh` to check the connection again. For an offline editor, the connection check returns exit code 3.

Use `opencode` with the V2 configuration or `opencode-v1` with V1. `windsurf` remains an alias for `devin`. Cline CLI, Goose, Hermes and OpenClaw use global MCP settings. For OpenClaw with JSON5 syntax outside JSONC, use the native command `openclaw mcp add blazium --command blazium-cli --arg mcp`.

The CLI installs named skill packs directly under the client's skills folder. Clients sharing a directory keep their common skills until the last configured owner removes them. The project-level `.mcp.json` is shared by Claude Code and Copilot CLI. The CLI tracks those clients in `.blazium/mcp-clients.json`. To disconnect, use `skill mcp-remove` and `skill remove` with the same agent and scope.

Blazium Games uses separate [hosted MCP servers](https://docs.blazium.games/docs/mcp) for store and player accounts. Sign in with OAuth. Never send an editor token to a hosted server.

### Ship to stores

`blazium-cli deploy` uploads builds to Steam, itch.io, Google Play, the Meta Horizon Store and Poki, and tells SideQuest about a new version. It reads an optional `blazium-deploy.yml` next to your game, so the same command works on your machine and in CI. Blazium Games uploads use [chauffeur](https://docs.blazium.games/docs/cli/), which `blazium-cli games` calls for you.

### Stay up to date

`blazium-cli update check` lists new versions of the CLI, the Hub, the crash reporter, the toolchain and the editor. `blazium-cli upgrade` updates the CLI itself.

## Get it

| Way | How |
|-----|-----|
| Blazium Hub | The [Hub installer](https://blazium.app/download/hub) puts `blazium-cli` on your PATH. |
| npm | `npm install -g @blazium-engine/cli` (or `npx @blazium-engine/cli`) |
| Download | [blazium.app/download/cli](https://blazium.app/download/cli) or [GitHub Releases](https://github.com/blazium-games/blazium-cli/releases): Windows and Linux, 64-bit and 32-bit. |
| From source | Go 1.25 or newer: `go build -o blazium-cli .` |

More detail is in [Install](#install) below.

## First steps

1. Install an editor: `blazium-cli install latest`.
2. Get a starter: `blazium-cli starters download template_2d_empty --dir MyGame`.
3. Open it: `blazium-cli open ./MyGame`.
4. See what else is there: `blazium-cli --help`, or any command followed by `--help`.

Every command accepts `--format json` (or `--json`), so scripts can read the result.

---

## Part of Blazium

### Blazium Engine

[Blazium Engine](https://blazium.app) is the free MIT game engine. The editor and the tools in the table below belong to it. `blazium-cli` installs editors, manages projects, remote-controls a running editor, and deploys to Steam and itch.io. Two lines ship: `blazium-dev` is the Godot 4.3+ line, and `blazium_4.8` is the Godot 4.8+ line. Hub, the crash reporter, skills, and subagents track `blazium_4.8`.

### Blazium Games

[Blazium Games](https://blazium.games) is a separate store, operated by Divine Games, Inc. It is the platform for playing and publishing games, applications, mods, and assets. A game on that store does not have to be made with the Blazium engine, and the engine does not require that store. `chauffeur` is the only upload tool for Blazium Games. Docs are at [docs.blazium.games](https://docs.blazium.games).

### Community

- Official website: [https://blazium.app/](https://blazium.app/)
- IndieDB blog: [https://www.indiedb.com/engines/blazium-engine](https://www.indiedb.com/engines/blazium-engine)
- Official community: [Discord](https://blazium.app/chat)
- Docs: [docs.blazium.app](https://docs.blazium.app)

### Ecosystem

| Product | Role | Release |
|---------|------|---------|
| [Engine](https://github.com/blazium-games/blazium) | The editor. Two lines: `blazium-dev` (Godot 4.3+) and `blazium_4.8` (Godot 4.8+). Hub, crash reporter, skills, and subagents track `blazium_4.8`. | [blazium.app/download](https://blazium.app/download) |
| [CLI](https://github.com/blazium-games/blazium-cli) | Install editors, projects, remote control, Steam and itch.io deploy. Not the Games uploader. | Linux and Windows, x86_64 and x86_32. Catalog: [cli.json](https://cdn.blazium.app/cli/cli.json) |
| [Starters](https://github.com/blazium-games/blazium-templates) | Project starters the CLI and Hub can download. Each catalog entry includes the GitHub URL for a clone. Export templates stay on `blazium-cli templates`. | Catalog: [starters.json](https://cdn.blazium.app/starters/starters.json) |
| [BlaziumHub](https://github.com/blazium-games/blazium-hub) | Desktop program at `{autopf}\Blazium\Engine`. Installers bundle this CLI in `{autopf}\Blazium`. Engine builds track `blazium_4.8`. | Linux and Windows, x86_64 and x86_32. |
| [Crash reporter](https://github.com/blazium-games/blazium_crash_reporter) | Sidecar UI for engine and Hub crash reports. Engine builds track `blazium_4.8`. | Linux and Windows, x86_64 and x86_32. Catalog: [crash_reporter.json](https://cdn.blazium.app/crash_reporter/crash_reporter.json) |
| [Toolchain](https://github.com/blazium-games/blazium-toolchain) | PS1, PS2, N64, and Interactive DVD. `ps3` and `ps4` are reserved and do not ship. | Linux and Windows, x86_64 and x86_32. Catalog: [toolchain.json](https://cdn.blazium.app/toolchain/toolchain.json) |
| [Skills](https://github.com/blazium-games/blazium-skills) | Agent skill packs for Claude, Cursor, Codex, and Grok. Own semver, separate from the 0.8.x API baseline. | Catalog: [skills.json](https://cdn.blazium.online/skills/skills.json) |
| [Subagents](https://github.com/blazium-games/blazium-subagents) | Studio roster that loads those skills. Own semver. | Catalog: [subagents.json](https://cdn.blazium.online/subagents/subagents.json) |
| [Blazium Games](https://blazium.games) | Separate store. Upload with chauffeur, not with these tools. | Site [blazium.games](https://blazium.games), docs [docs.blazium.games](https://docs.blazium.games). |

How this engine differs from Godot, Redot, Unity, and Unreal is in the [engine README](https://github.com/blazium-games/blazium).

## Reference

The rest of this page is the full reference.

### Install

#### 1. npm

Linux and Windows, x64 and ia32:

```text
npx @blazium-engine/cli
npm install -g @blazium-engine/cli
```

The command is `blazium-cli`. Install `@blazium-engine/cli`. License: MIT.

npm installs one of these optional binaries for the current platform:

| Package | Platform | CPU |
|---------|----------|-----|
| `@blazium-engine/cli-linux-x64` | linux | x64 |
| `@blazium-engine/cli-linux-ia32` | linux | ia32 |
| `@blazium-engine/cli-win32-x64` | win32 | x64 |
| `@blazium-engine/cli-win32-ia32` | win32 | ia32 |

When that optional package is installed, its binary is used and nothing is downloaded. The CDN download runs only if that package is absent.

#### 2. GitHub Releases

Download a binary for your platform from:

https://github.com/blazium-games/blazium-cli/releases

| Platform | Arch | Asset |
|----------|------|--------|
| Windows | x86_64 | `blazium-cli-windows-x86_64.exe` |
| Windows | x86_32 | `blazium-cli-windows-x86_32.exe` |
| Linux | x86_64 | `blazium-cli-linux-x86_64` |
| Linux | x86_32 | `blazium-cli-linux-x86_32` |

Published binaries are Linux and Windows only. A CLI you build yourself on macOS can still install and open a macOS editor; that editor install is separate from these release assets.

Non-Windows assets may include a matching `.sig` (GPG detach-sign). Put the binary on your `PATH` and rename to `blazium-cli` / `blazium-cli.exe` if you prefer.

#### 3. CDN manifest

Published builds, URLs, and checksums:

`https://cdn.blazium.app/cli/cli.json`

Paths look like `https://cdn.blazium.app/cli/{os}/{arch}/{version}/blazium-cli[.exe]`.

#### 4. Self-update

If you already have a build:

```text
blazium-cli upgrade
blazium-cli update apply --product cli
blazium-cli update apply --product hub --install-root "C:\Program Files\Blazium"
blazium-cli update apply --product launcher --install-root "C:\Program Files\Blazium\Games"
```

`--product launcher` installs BlaziumLauncher into `{autopf}\Blazium\Games` (or `/opt/blazium/games`). On Windows the setup is started with `/NOCLI`, so an existing `blazium-cli` protocol handler stays in place. `--launch` adds Inno `/LAUNCH`.

On Windows, when CLI lives under Program Files (Hub install), update may prompt for elevation (UAC).

#### 5. Build from source

Requires [Go](https://go.dev/) 1.25+.

```text
git clone https://github.com/blazium-games/blazium-cli.git
cd blazium-cli
go test ./...
go build -o blazium-cli .
```

Embedded version strings live in `data/cliBuild.txt` and `data/defaultEngineBuild.txt` (placeholders are committed for local builds; CI overwrites them for releases).

### Hub commands

Registry file: `%APPDATA%\blazium\hub.json` (Windows) or `~/.config/blazium/hub.json` (Linux/macOS).

```text
blazium-cli install 0.9.198
blazium-cli install 0.6.751 --channel nightly
blazium-cli install nightly --templates
blazium-cli uninstall 0.9.198
blazium-cli uninstall 0.6.751 --channel nightly
blazium-cli editors
blazium-cli editors add C:\path\to\blazium.exe --version 0.9.198
blazium-cli editors default
blazium-cli editors default --channel release --version latest
blazium-cli editors default 0.9.198
blazium-cli editors path 0.9.198
blazium-cli install-path
blazium-cli install-path D:\Blazium\Editors
blazium-cli open ./MyProject
blazium-cli load ./MyProject
blazium-cli run ./MyProject
blazium-cli play ./MyProject
blazium-cli project-manager
blazium-cli handle-uri "blazium://hub"
blazium-cli projects
blazium-cli projects add ./MyProject
blazium-cli projects remove MyProject
blazium-cli upgrade --dry-run
blazium-cli upgrade
blazium-cli --quiet open ./MyProject
blazium-cli --help
```

Editors install under `{install-path}/{channel}/{version}` (`release`, `prerelease`, or `nightly`).

#### Deep links (`handle-uri`)

| URI | Action |
|-----|--------|
| `blazium://hub` | Launch/focus Hub via authenticated remote_control |
| `blazium://open?path=<path>` | Open the project in the editor (`--editor --path`) |
| `blazium://load?path=<path>` | Open the project in the editor and print the full profile |
| `blazium://project/<encoded-path>` | Shorthand for open (editor, not the running game) |
| `blazium://install?version=<ver>&channel=` | Download/install editor |
| `blazium://register?path=<path>&version=&channel=` | Register a local editor binary |
| `blazium://install/<uuid>` | Forward to the Games launcher. Does not install an editor |
| `blazium://game/<uuid>` | Forward to the Games launcher |
| `blazium://buy/<uuid>` | Forward `open_uri` to the Games launcher. Does not install |
| `blazium://friends`, `blazium://chat`, `blazium://library`, and the other launcher hosts | Forward to the Games launcher |

OS installers register `blazium://` to **this CLI** (`handle-uri`) when the CLI is installed. For Hub, CLI loads `hub_remote.json` from the **user** path then the **machine** path (`%ProgramData%\blazium\` / `/etc/blazium/`), launches Hub if needed, waits for `/v1/health`, then `exec` `show_hub` / `focus_window`. Games links use `launcher_remote.json` and port **39220**. Hub stays on port **39218**. `launcher-remote ensure` does not rotate a valid token. Editors use the same launch → wait → talk pattern with per-instance tokens in `cli.json`.

```text
blazium-cli hub-remote ensure
blazium-cli hub-remote ensure --path "C:\ProgramData\blazium\hub_remote.json"
```

`hub-remote ensure` never rotates a valid token; `--path` writes only that file (installer/machine use).

#### Default editor policy

Unset settings mean **latest release** among installed editors.

- `default_editor_channel`: `release` | `prerelease` | `nightly` (default `release`)
- `default_editor_version`: `latest` or a concrete version (default `latest`)
- Optional hard pin `default_editor` wins when that version is installed

#### Launch modes

`open` and `load` start the editor with `--editor --path`. They do not run the game, even when `application/run/main_scene` is set. `load` also prints a project profile (JustAMCP / remote_control / editor_version / features).

Both attach remote_control by default (`remote.enable_on_open`, default true). After the editor's `/v1/health` is up, the CLI assigns a short **6-character instance id** via `POST /v1/instance`. The editor serves remote_control and JustAMCP from one HTTP server, so when JustAMCP starts first, remote_control answers on the JustAMCP port. The CLI checks both ports and keeps the one that answers.

`run` (alias `play`) starts the game with `--path` and without `--editor`. If `application/run/main_scene` is empty, the CLI returns a JSON error (`no main scene`) and does not start the binary. Remote control stays off.

`project-manager` starts the default editor with `--project-manager` and no project path.

Disable remote on editor launch: `blazium-cli remote config set enable-on-open false`.

### Remote control

Talk to a running Blazium editor that has the `remote_control` module enabled.

```text
blazium-cli remote status --format json
blazium-cli remote instances
blazium-cli remote list
blazium-cli remote exec ping
blazium-cli remote eval "2 + 2"
blazium-cli remote eval-gdscript "2 + 2"
blazium-cli remote eval-lua "1 + 1"
blazium-cli remote logs --since 0 --limit 200
blazium-cli remote errors --limit 100
blazium-cli remote debugger info
blazium-cli remote debugger clear
blazium-cli remote failed-run
blazium-cli remote autowork run --wait
blazium-cli remote autowork status
blazium-cli remote autowork results
blazium-cli remote --instance AB3K7M status
blazium-cli remote --project ./MyProject status
blazium-cli remote config get enable-on-open
blazium-cli remote config set enable-mcp-on-load true
blazium-cli remote enable --path ./MyProject
blazium-cli remote doctor
```

Instance selection:

- **1** live instance → used automatically
- **2+** → newest is default; a warning is printed (suppress with `--quiet`)
- `--instance <id>` / `--project <path>` select explicitly

Env: `BLAZIUM_REMOTE_HOST`, `BLAZIUM_REMOTE_PORT`, `BLAZIUM_REMOTE_TOKEN`, `BLAZIUM_REMOTE_EVAL_DEFAULT`.

CLI prefs: `%APPDATA%\blazium\cli.json` / `~/.config/blazium/cli.json`.

### Template metadata sources

`install --templates` uses the CDN `.tpz` bundle. Individual template file helpers resolve metadata in this order:

1. `https://cdn.blazium.app/{channel}/{version}/template_files.json` (per-file CDN manifest)
2. `.../templates.json` (legacy per-file array or `{base,mono}` bundle)
3. `.../details.json` (export template manager bundle)
4. Blazium templates API `GET /api/v1/templates/{deploy_type}/{version}` on `https://blazium.app` (override base URL with `BLAZIUM_CEREBRO_URL`)

### Deploy (stores)

Steam and itch.io deploys live in this CLI. Blazium Games uploads live in [chauffeur](https://docs.blazium.games/docs/cli/), not here. `blazium-toolchain steam setup` only pin-fetches steamcmd. itch.io push and steam-sync use [itchio/butler](https://github.com/itchio/butler) as a Go module (no broth download). Steam Guard is in-process (no steamguard-cli / node-steam-totp).

Optional `blazium-deploy.yml` next to the game (see `blazium-deploy.example.yml`). Strings may use `${NAME}` or `${NAME:-default}`. Secrets come from flags, YAML after expansion, then `BLAZIUM_*` env.

```text
blazium-cli deploy tools status
blazium-cli deploy tools ensure
blazium-cli deploy steam guard totp
blazium-cli deploy steam guard setup          # interactive; write down the revocation code
blazium-cli deploy steam upload --dry-run
blazium-cli deploy steam upload
blazium-cli deploy steam set-live --build-id ID --beta-key beta
blazium-cli deploy itch login
blazium-cli deploy itch push ./build --target user/game:windows
blazium-cli deploy itch steam-sync --dry-run
blazium-cli deploy itch steam-logout
blazium-cli deploy check game.aab --for google-play  # Offline phone checks for target SDK and 16 KB alignment
blazium-cli deploy check game.apk --for meta          # or pico, android-tv. Contacts nobody
blazium-cli deploy google-play upload game.aab --package com.example.game --dry-run
blazium-cli deploy meta upload game.apk --app-id ID --channel alpha --age-group TEENS_AND_ADULTS
blazium-cli deploy poki upload ./build --game GAME_ID --wait
blazium-cli deploy nimble-fox upload ./build
blazium-cli deploy sidequest notify --version-code 12 --url https://example.com/game.apk
blazium-cli deploy app-store upload game.ipa --app-id 1234567890 --wait
blazium-cli deploy app-store upload game.pkg --app-id 1234567890 --version 1.2.0 --build 34
blazium-cli deploy epic upload ./build --version 1.2.0-windows --launch game.exe
blazium-cli deploy gog upload project.json --version 1.2.0 --branch beta
blazium-cli deploy microsoft-store pack ./build --launch game.exe --version 1.2.0 --logo logo.png --title "My Game"
blazium-cli deploy microsoft-store upload game.msix --app-id 9NBLGGH4R315
blazium-cli deploy galaxy-store upload game.apk --content-id 000012345678
blazium-cli deploy appgallery upload game.aab --app-id 123456789
blazium-cli deploy amazon upload game.apk --app-id com.example.game
blazium-cli deploy nexus-mods upload mod.zip --file-id 12345 --version 1.2.0 --dry-run
blazium-cli deploy stove upload ./build --game GM-20A5-67F4E943_IND --description "Version 1.2.0" --dry-run
blazium-cli deploy aptoide upload game.apk --release-notes "en=New levels"
blazium-cli deploy altstore source game.ipa --url https://example.com/game-1.2.0.ipa --developer "My Studio" --description "A small game" --icon https://example.com/icon.png
blazium-cli deploy snap upload game.snap --release edge
blazium-cli deploy xbox upload game.msixvc --product 9NBLGGH4R315 --branch Main --dry-run
blazium-cli deploy gumroad upload ./build --product my-game
blazium-cli deploy fourthwall upload game.zip --product PRODUCT_ID
blazium-cli deploy indiegala upload ./build --os win
blazium-cli deploy game-jolt upload game.zip --game 12345 --package 67890 --version 1.2.0
blazium-cli deploy viverse upload ./build --app-id APP_ID
blazium-cli deploy reddit upload ./devvit-project
blazium-cli deploy facebook-instant upload bundle.zip --app-id 1234567890
blazium-cli deploy telegram set-url https://example.com/game/ --text Play --chat-id 42
blazium-cli deploy line set-url https://example.com/game/ --liff-id 1234567890-AbcdEfgh --production
blazium-cli deploy wechat upload ./build --app-id wx0123456789 --version 1.2.0 --notes "New levels"
blazium-cli deploy douyin upload ./build --app-id tt0123456789 --version 1.2.0 --notes "New levels"
blazium-cli deploy tiktok upload ./build --client-key CLIENT_KEY --notes "New levels"
blazium-cli deploy meituan upload ./build --app-id APP_ID --notes "New levels"
blazium-cli deploy alipay upload ./build --app-id 2021000000000000 --version 1.2.0
blazium-cli deploy bilibili upload ./build --user 123456 --notes "New levels"
blazium-cli deploy zalo upload ./build --app-id 1234567890 --notes "New levels"
blazium-cli deploy oppo upload game.apk
```

| Store | What it uses | What you need first |
|---|---|---|
| Google Play | The [Play Developer API](https://developers.google.com/android-publisher). A release is a `draft` on the `internal` track unless you pass `--track` and `--status`. Android TV and Google Play Games on PC can have [tracks of their own](https://developers.google.com/android-publisher/tracks), such as `tv:qa` and `google_play_games_pc:production`. A review that is running is not cancelled unless you pass `--cancel-review` | The first bundle uploaded by hand in Play Console, and a service account with release rights. `BLAZIUM_GOOGLE_PLAY_SERVICE_ACCOUNT` holds its JSON key or the path of that file |
| Meta Horizon Store | Meta's [ovr-platform-util](https://developers.meta.com/vr/resources/publish-reference-platform-command-line-utility/), from `PATH` or `BLAZIUM_OVR_PLATFORM_UTIL`. The channel `store` needs `--production` | The app in Meta's dashboard, and `BLAZIUM_META_APP_SECRET` |
| Poki | Poki's [official CLI](https://github.com/poki/poki-cli) in a fixed version through `npx`, or your own with `BLAZIUM_POKI_CLI`. It creates a version and does not make it live | Node.js 20.7 or newer, a game that Poki accepted, and one sign-in in a browser: `npx @poki/cli@0.3.0 auth login` |
| SideQuest | The [version webhook](https://sidequestvr.com/github-releases). It does not upload a file, `--url` says where the APK is. SideQuest then replaces the APK address of the listing | A listing, and `BLAZIUM_SIDEQUEST_WEBHOOK` with the release webhook address from App Studio |
| Nimble Fox | The official [nimblefox CLI](https://nimblefox.ai/docs/agents/publish), version 0.1.3, or `BLAZIUM_NIMBLEFOX_CLI`. **It releases the version at once.** The tool keeps the id of the game in `.nimblefox/state.json` in the current folder, so run it from your project | Node.js 20 or newer, and one sign-in: `npx nimblefox@0.1.3 login`. In CI, a token in `NIMBLEFOX_TOKEN`. Without a sign-in the command stops, because the tool would create an account |
| App Store, Mac App Store | The [App Store Connect API](https://developer.apple.com/documentation/appstoreconnectapi/build-uploads). The build goes to TestFlight. You send the version to review in App Store Connect. Runs on every system, but signing the build needs a Mac | The app in App Store Connect, a signed `.ipa` or `.pkg`, and an API key: `BLAZIUM_APP_STORE_KEY` with the `.p8` text or its path, `BLAZIUM_APP_STORE_KEY_ID`, and `BLAZIUM_APP_STORE_ISSUER_ID` for a team key |
| Epic Games Store | Epic's [BuildPatch Tool](https://dev.epicgames.com/docs/epic-games-store/publishing-tools/uploading-binaries/bpt-instructions-180), from `PATH` or `BLAZIUM_EPIC_BUILDPATCHTOOL`. You attach the build to its artifact and release it in the Developer Portal | The product, its ids (`--organization`, `--product`, `--artifact`), and the BPT credentials from Product Settings in `BLAZIUM_EPIC_CLIENT_ID` and `BLAZIUM_EPIC_CLIENT_SECRET` |
| GOG | GOG's [Pipeline Builder](https://docs.gog.com/pb-build-game/), from `PATH` or `BLAZIUM_GOG_PIPELINE_BUILDER`. `--branch` publishes to a private branch. You publish to Master, the branch that players get, in the Developer Portal | A game that GOG accepted, and a project file from GOG's Build Creator. Sign in once in the tool, or set `BLAZIUM_GOG_USERNAME` and `BLAZIUM_GOG_PASSWORD`. A branch with a password needs `BLAZIUM_GOG_BRANCH_PASSWORD` |
| Microsoft Store, `pack` | `makeappx` from the Windows SDK, or `BLAZIUM_MAKEAPPX`. It makes an unsigned `.msix` from a Windows export, and the Store signs it. The game cannot write into its own folder, so save to `user://` | The Windows SDK, and the three values under Product identity in Partner Center: `--identity-name`, `--publisher`, `--publisher-name` |
| Microsoft Store, `upload` | Microsoft's [msstore](https://learn.microsoft.com/windows/apps/publish/msstore-dev-cli/overview), from `PATH` or `BLAZIUM_MSSTORE_CLI`. It replaces a draft that is open | The first submission made by hand in Partner Center, an MSIX package, and one `msstore reconfigure` |
| Samsung Galaxy Store | The [Content Publish API](https://developer.samsung.com/galaxy-store/galaxy-store-developer-api/content-publish-api.html). The new build goes to the same devices as the newest one | The app in Seller Portal, and a service account: `BLAZIUM_GALAXY_STORE_ACCOUNT` and `BLAZIUM_GALAXY_STORE_KEY` with the private key or its path |
| Huawei AppGallery | The [Publishing API](https://developer.huawei.com/consumer/en/doc/AppGallery-connect-References/agcapi-app-file-info-0000001111685202). `--submit` waits some minutes, because Huawei reads the package first | The app in AppGallery Connect with its countries set, and `BLAZIUM_APPGALLERY_SERVICE_ACCOUNT` with the JSON of a service account or its path |
| Amazon Appstore | The [App Submission API](https://developer.amazon.com/docs/app-submission-api/overview.html), APK only. An upcoming version that is already open is used only with `--use-open` | A live app, and a security profile: `BLAZIUM_AMAZON_CLIENT_ID` and `BLAZIUM_AMAZON_CLIENT_SECRET` |
| Nexus Mods | The [Nexus Mods API](https://github.com/Nexus-Mods/upload-action), the same steps as their official upload action. It adds a version to a file that is already on a mod page. **Players can download it at once.** `--archive-old` archives the version before | A mod page with one file uploaded by hand, the id of that file (Files tab, Advanced switched on), and your personal API key in `BLAZIUM_NEXUS_API_KEY` |
| STOVE | STOVE's [CLI Uploader](https://studiodocs.onstove.com/en/build-management/uploader-cli), a beta tool for Windows and Linux, from `PATH` or `BLAZIUM_STOVE_UPLOADER`. You set up the build and send it to review in STOVE Studio | The product in STOVE Studio and its game id. An account that signs in with an email address and password: `BLAZIUM_STOVE_USER` and `BLAZIUM_STOVE_PASSWORD`. The key from store.support@smilegate.com in `BLAZIUM_STOVE_CALLER_DETAIL` |
| Aptoide | The [Submission API](https://docs.connect.aptoide.com/apis/android-app-version-submission-api), APK and OBB only. The version waits for your approval in Aptoide Connect, or goes to review with `--submit` | An account of the type Developer with its subscription, and `BLAZIUM_APTOIDE_API_KEY`. Upload the first version by hand, unless the game is on Google Play |
| AltStore, SideStore and Feather | Nothing online. The command writes the [source file](https://faq.altstore.io/developers/make-a-source) that players add to their app. It reads the version, the entitlements and the privacy texts from the `.ipa` | A place on the internet for the `.ipa`, the icon and the source file. AltStore PAL also needs Apple's notarization and package: give the address of its `manifest.json` as `--url`, and set `--marketplace-id` and `--size` |
| Snap Store | [snapcraft](https://documentation.ubuntu.com/snapcraft/stable/), from `PATH` or `BLAZIUM_SNAPCRAFT`. Without `--release` no channel gets the snap | A registered snap name, and one `snapcraft login`. In CI, `BLAZIUM_SNAPCRAFT_CREDENTIALS` with the text or file from `snapcraft export-login`, limited to one snap |
| Xbox, Xbox on PC | Microsoft's [Package Uploader](https://github.com/microsoft/PackageUploader), from `PATH` or `BLAZIUM_PACKAGE_UPLOADER`. The package goes to a branch or flight. You publish in Partner Center | A product in Partner Center, a package from the Microsoft Game Development Kit (released Blazium editors cannot export one), and an Entra application: `BLAZIUM_XBOX_TENANT_ID`, `BLAZIUM_XBOX_CLIENT_ID`, `BLAZIUM_XBOX_CLIENT_SECRET` |
| Gumroad | The official [gumroad CLI](https://github.com/antiwork/gumroad-cli), from `PATH` or `BLAZIUM_GUMROAD_CLI`. A Web build is live only with `--promote`. With `--download` the file goes to the downloads, and **buyers get it at once** | The product, and one `gumroad auth login` or `BLAZIUM_GUMROAD_TOKEN` |
| Fourthwall | The [Platform API](https://docs.fourthwall.com). Fourthwall calls this part beta. **Buyers of a public product get the file at once** | A digital product, and an API key: `BLAZIUM_FOURTHWALL_USERNAME` and `BLAZIUM_FOURTHWALL_PASSWORD`. Files up to 1 GB, up to 25 MB on the free plan |
| IndieGala | IndieGala's [galaK](https://docs.indiegala.com/dev_showcase/galak.html), from `PATH` or `BLAZIUM_GALAK`. You enable the build on the page of the game. The guide does not say how galaK reports an error, so look at that page | The game in the Developer Showcase, `BLAZIUM_INDIEGALA_EMAIL`, and the upload token of the game in `BLAZIUM_INDIEGALA_TOKEN` |
| Game Jolt | Game Jolt's [gjpush](https://github.com/gamejolt/cli), from `PATH` or `BLAZIUM_GJPUSH`. **Players may get the build at once**, if the package is visible | The game and the package, and `BLAZIUM_GAMEJOLT_TOKEN`. Game Jolt gives tokens only to testers |
| VIVERSE | The official [VIVERSE CLI](https://www.npmjs.com/package/@viverse/cli), version 0.9.5-beta.10, or `BLAZIUM_VIVERSE_CLI`. You send the build to review in VIVERSE Studio | Node.js 22.15 or newer, the app, and a sign-in kept by the tool or `BLAZIUM_VIVERSE_EMAIL` and `BLAZIUM_VIVERSE_PASSWORD` |
| Reddit | The official [devvit CLI](https://developers.reddit.com/docs), version 0.15.9, or `BLAZIUM_DEVVIT_CLI`. The version is private. `--publish` sends it to review, **together with the source code of the project** | Node.js 20 or newer, an existing Devvit app with the Web build in it, and one sign-in: `npx devvit@0.15.9 login`. In CI, the content of `~/.devvit/token` in `BLAZIUM_REDDIT_TOKEN` |
| Facebook Instant Games | The [Graph API](https://developers.facebook.com/documentation/games/launch/upload-bundle). You test the bundle and push it to players in the App Dashboard | An app that Meta accepted, a ZIP file with `index.html` and `fbapp-config.json` at its top level, and `BLAZIUM_FACEBOOK_TOKEN`, best from a System User |
| Telegram | The [Bot API](https://core.telegram.org/bots/api#setchatmenubutton). It uploads nothing: you host the game. `--chat-id` changes the button in one chat, `--production` for every player | A bot from BotFather, and `BLAZIUM_TELEGRAM_BOT_TOKEN` |
| LINE | The [LIFF server API](https://developers.line.biz/en/reference/liff-server/). It uploads nothing: you host the game. The new address counts at once, so the command needs `--production` | A LIFF app, `BLAZIUM_LINE_CHANNEL_ID` and `BLAZIUM_LINE_CHANNEL_SECRET` |
| WeChat | WeChat's [miniprogram-ci](https://www.npmjs.com/package/miniprogram-ci), version 2.1.31, or `BLAZIUM_WECHAT_CLI`. It makes a development version | A mini game export with `project.config.json`, `BLAZIUM_WECHAT_KEY` with the upload key or its path, and the address of your computer on the list beside that key |
| Douyin | [tma](https://www.npmjs.com/package/tt-ide-cli), version 0.1.35, or `BLAZIUM_DOUYIN_CLI`. It makes a test version | Node.js 18.17 or newer, a project whose `project.config.json` names the same app, and `BLAZIUM_DOUYIN_TOKEN` |
| TikTok | [ttmg](https://www.npmjs.com/package/@ttmg/cli), version 0.5.14, or `BLAZIUM_TIKTOK_CLI`. You send the version to review yourself | Node.js 22 or newer, a verified company, and a sign-in kept by the tool or `BLAZIUM_TIKTOK_EMAIL` and `BLAZIUM_TIKTOK_PASSWORD` |
| Meituan | [mgc](https://www.npmjs.com/package/mgc-cli-external), version 0.1.20, or `BLAZIUM_MEITUAN_CLI`. It makes a development version, and writes a folder `.temp` into the export | A WeChat mini game export, and `BLAZIUM_MEITUAN_APP_SECRET` |
| Alipay | [minidev](https://www.npmjs.com/package/minidev), version 2.2.5, or `BLAZIUM_ALIPAY_CLI`. It makes a development version | A mini game made for Alipay (Blazium has no export for it), and the key file of minidev, as text or path, in `BLAZIUM_ALIPAY_IDENTITY_KEY` |
| Bilibili | [bili-sgame-cli](https://www.npmjs.com/package/bili-sgame-cli), version 2.1.27, or `BLAZIUM_BILIBILI_CLI`. It makes a development version | A mini game with `appId` and `version` in `game.json`, up to 4 MB for each package and 30 MB in all, and `BLAZIUM_BILIBILI_TOKEN` |
| Zalo | [zmp](https://www.npmjs.com/package/zmp-cli), version 4.0.8, or `BLAZIUM_ZALO_CLI`. It makes a development version. **It takes files up to 3 MB and 10 MB in all, so the engine does not fit.** Upload a small app that loads the game from your server | `index.html` and `app-config.json` with the list of scripts, and `BLAZIUM_ZALO_TOKEN` |
| OPPO | OPPO's [open API](https://open.oppomobile.com/documentation/page/info?id=10999). The APK goes to OPPO's server. `--submit` makes a version from it and sends it to review, with the texts in `--details`. `online_type` 1 in that file releases it right after the review | A company account with API access, the app made by hand, `BLAZIUM_OPPO_CLIENT_ID` and `BLAZIUM_OPPO_CLIENT_SECRET` |

The Microsoft, Samsung, Huawei, Amazon and Aptoide commands leave a draft. `--submit` sends it to review.

`--dry-run` checks your files and settings and shows the plan. It contacts no store and starts no tool.

Example CI: [docs/deploy.example.yml](docs/deploy.example.yml).

Security:

- steam-sync refresh tokens are full Steam account access; `deploy itch steam-logout` deletes local creds.
- Meta's tool takes the app secret only as an argument, and GOG's tool takes its passwords that way. Other users of the same computer can see them while the upload runs. Use a computer or runner of your own.
- The tools of VIVERSE, IndieGala, Douyin and Zalo take a password or token as an argument too. VIVERSE's, TikTok's and Bilibili's tools keep the sign-in in your home folder. Bilibili's tool does not check the certificate of the server while it sends the token, so use a token for that game only.
- STOVE's tool works only with an account that has no mobile OTP. Invite a second account to your Studio group just for uploads, and give it rights to that product only.
- Store keys come only from the environment, or from `blazium-deploy.yml` through `${NAME}`. No command takes one as an argument, and none is printed.
- Create a publisher Web API key just for the CLI; it is only used to list/authorize apps.
- CI uses `BLAZIUM_STEAM_*` / `BLAZIUM_BUTLER_API_KEY`. Do not run `guard setup` on a runner.
- Write down the Steam revocation code before Finalize. Losing it and the maFile can lock the builder account.
- After steam-sync assemble, the CLI surfaces butler’s Steamworks SDK warning when `steam_api` files are present.

## License

[MIT](LICENSE). Copyright Blazium Games.
