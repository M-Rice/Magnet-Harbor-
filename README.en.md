<p align="center">
  <img src="docs/assets/logo.svg" width="96" height="96" alt="Magnet Harbor logo">
</p>
<h1 align="center">Magnet Harbor</h1>
<p align="center">A self-hosted BitTorrent player and download manager. Browse the files first, then choose what to stream or save.</p>
<p align="center">
  <a href="https://github.com/M-Rice/Magnet-Harbor-/actions/workflows/build.yml"><img src="https://github.com/M-Rice/Magnet-Harbor-/actions/workflows/build.yml/badge.svg?branch=main&amp;event=push" alt="Build and test status on main"></a>
  <a href="https://github.com/M-Rice/Magnet-Harbor-/releases/latest"><img src="https://img.shields.io/github/v/release/M-Rice/Magnet-Harbor-?color=168569&amp;label=release" alt="Latest release"></a>
  <a href="https://github.com/M-Rice/Magnet-Harbor-/pkgs/container/magnet-harbor"><img src="https://img.shields.io/badge/GHCR-linux%2Famd64-287b9b?logo=docker&amp;logoColor=white" alt="GHCR image for Linux amd64"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0--only-51677a" alt="AGPL-3.0-only license"></a>
</p>
<p align="center">
  <a href="README.md">简体中文</a> · <strong>English</strong>　|　<a href="https://m-rice.github.io/Magnet-Harbor-/">Website (中文)</a> · <a href="https://github.com/M-Rice/Magnet-Harbor-/releases/latest">Download</a> · <a href="#docker-compose">Docker Compose</a> · <a href="#screenshots">Screenshots</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/player.png">
    <img src="docs/assets/demo.gif" width="882" alt="Paste a magnet link, open a folder of three videos and play the second episode in the browser">
  </picture>
</p>

This recording uses a local peer and an original WebM clip. Waiting periods are shortened. [View a still frame](docs/assets/player.png)

## How it works

Run a single Go executable on your computer or server. It serves the React interface and stores tasks and sessions in SQLite. The web interface is in Simplified Chinese. Use the labels below to follow along.

| Goal | In the web interface |
| --- | --- |
| Inspect a torrent | Paste a BT v1 magnet and click **解析链接**, or select **种子文件** to import a `.torrent`. Both 40-character hex and 32-character Base32 `btih` values are supported. |
| Watch one episode | Click **播放** next to a file. Even a single video waits for your click. The player uses HTTP Range requests to seek. |
| Save a copy | **下载** saves the file through your browser. Choose **批量下载到服务器** to select files for storage on the server. |
| Watch without peers | Open **视频库** to upload a local copy or add an approved HTTP(S) URL. Play it independently, or match it to a torrent file by size and piece verification. Only a fully verified match replaces the torrent source. |

**Streaming transfers data and uses a disk cache.** It does not select the entire file for a permanent server download. Use content you have permission to access and share. Peers and trackers may see your IP address and the torrent identifier. See [Security and privacy](SECURITY.md).

## Windows and Linux binaries (x86-64)

Download a [v0.1.0 release](https://github.com/M-Rice/Magnet-Harbor-/releases/tag/v0.1.0) archive below, extract it into an empty directory and enter `dist`. Copy `config.example.yaml` to `config.yaml`.

| Download | Generate a password hash | Start the server |
| --- | --- | --- |
| [Windows ZIP](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-windows-amd64.zip) | `./magnet-player.exe hash-password` | `./magnet-player.exe` |
| [Linux tar.gz](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-linux-amd64.tar.gz) | `./magnet-player hash-password` | `./magnet-player` |

Generate a hash first. Enter a password of 12–72 UTF-8 bytes and paste the entire bcrypt hash into `auth.admin_password_hash` in `config.yaml`. Start the server, open [http://127.0.0.1:7799](http://127.0.0.1:7799) and sign in with `admin` and your original password. There is no default password.

## Docker Compose

Use Docker Engine or Docker Desktop with Compose v2 or later supporting `up --wait`. Download [compose.yaml](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/compose.yaml) and [env.example](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/env.example) into the same empty directory. For a new installation, copy `env.example` to `.env`. Keep the existing `.env` and directory name on upgrades.

The release uses `ghcr.io/m-rice/magnet-harbor:v0.1.0` for Linux amd64. If GHCR is unavailable, download the [offline image](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-docker-linux-amd64.tar.gz) and replace `docker compose pull` below with `docker load -i magnet-harbor-v0.1.0-docker-linux-amd64.tar.gz`. To build from a checkout, use the repository's `compose.yaml`, copy `.env.example` to `.env` and replace the pull with `docker compose build`.

```sh
docker compose pull
docker compose run --rm --no-deps harbor hash-password
```

Enter a password of 12–72 UTF-8 bytes. Put the full bcrypt hash in `.env` between single quotes, keeping every `$` character. The server refuses to start without a valid hash.

```dotenv
MP_AUTH_ADMIN_PASSWORD_HASH='paste the entire bcrypt hash here'
```

```sh
docker compose up -d --wait
docker compose ps
```

Open [http://127.0.0.1:7799](http://127.0.0.1:7799) and sign in with `admin` and the password you entered. For a first playback test, upload a short WebM or MP4 to **视频库**. This works without public peers.

| `.env` setting | Default | Purpose |
| --- | --- | --- |
| `HARBOR_PORT` | `7799` | Binds the web service to host loopback. The container listens on `8080`. |
| `MP_BT_LISTEN_PORT` | `42069` | Publishes TCP and UDP for peer traffic, separately from the web service. |
| `MP_STORAGE_HTTP_HOSTS` | Empty | Comma-separated public hosts, e.g. `media.example.org,cdn.example.org:8443`. Omit schemes and paths. |
| `MP_AUTH_SECURE_COOKIE` | `false` | Set to `true` behind an HTTPS reverse proxy. Preserve the original `Host` and Range requests. |

Apply settings with `docker compose up -d --wait`. Inspect startup with `docker compose logs --tail 80 harbor`. Stop with `docker compose down`. **Adding `-v` removes the data volume.** Before upgrading, back up the data, update the release Compose file, pull the new image and start the service again. For a source build, update the checkout and run `docker compose up -d --build --wait`.

## Screenshots

| Workspace · add and find tasks | File browser · stream or save an episode |
| :---: | :---: |
| [![Workspace](docs/assets/workspace.png)](docs/assets/workspace.png) | [![File browser](docs/assets/files.png)](docs/assets/files.png) |
| **Player · seek during playback** | **Video library · local copies and URLs** |
| [![Player](docs/assets/player.png)](docs/assets/player.png) | [![Video library](docs/assets/library.png)](docs/assets/library.png) |

<details>
<summary>View the mobile file browser</summary>
<p align="center"><img src="docs/assets/mobile.png" width="320" alt="Mobile file browser with separate play and download actions for each episode"></p>
</details>

## Build from source

Use Go 1.26.4, Node.js 22.18+ (CI uses 24) and pnpm 11.25.0. Install pnpm with `npm install --global pnpm@11.25.0`. The build scripts install locked dependencies, bundle the UI, embed `server/web/dist` in the Go binary and collect license texts.

Windows PowerShell:

```powershell
./scripts/build.ps1
Copy-Item ./dist/config.example.yaml ./dist/config.yaml
./dist/magnet-player.exe hash-password
```

Linux:

```sh
sh scripts/build.sh
cp dist/config.example.yaml dist/config.yaml
./dist/magnet-player hash-password
```

Set `auth.admin_password_hash` in `dist/config.yaml`. From the project root run `./dist/magnet-player.exe -config ./dist/config.yaml` on Windows or `./dist/magnet-player -config ./dist/config.yaml` on Linux. The native app reads [YAML](server/config.example.yaml) and `MP_` environment variables, which take precedence. It does not load the Compose `.env` file. Run `pnpm --dir web dev` for the Vite development server, which proxies `/api` to `127.0.0.1:7799`.

## Storage and troubleshooting

Native paths are relative to the configuration file, so the examples above use `dist/data/`. Compose mounts the `media` volume at `/app/data` with UID 10001. Stop the service before backing up the entire data directory and private configuration.

| Path | Contents |
| --- | --- |
| `app.db` | SQLite task records and sessions. |
| `downloads/` | Files selected for server downloads. |
| `stream-cache/` | Cached BitTorrent pieces. |
| `library/` | Imported copies, bindings, URLs and cached HTTP blocks. Defaults: 10 GiB for local media and 1 GiB for HTTP cache. |
| `metainfo/` | Torrent metadata for restoring tasks after a restart. |

- **No file list:** The hash does not contain file names. Import the matching `.torrent` or wait for a peer to supply metadata. The sample configuration enables DHT and static trackers. Public metadata lookups and automatic tracker refresh are off. To use a trusted metadata endpoint, enable `bt.public_metadata_cache` and set `bt.metadata_sources` to public HTTPS templates containing `{HASH}` or `{hash}`.
- **Files listed, playback times out:** Metadata alone cannot supply missing pieces. Use a local copy or an approved direct URL. The origin must return `206 Partial Content` and a strong ETag or a valid Last-Modified header. Redirects and private hosts are not supported.
- **Download works but playback fails:** Browser codec support varies. RMVB transcoding needs FFmpeg with libx264 and AAC on the server's PATH. The default image omits FFmpeg. The optional TorrServer fallback is disabled by default and must run in the same network namespace. qBittorrent is not required.

## Development and releases

`web/` contains the React and TypeScript UI. `server/internal/` contains authentication, the BitTorrent engine, tasks, media library and streaming. Run a full build before running Go tests so the embedded assets exist.

```sh
node scripts/check-install.mjs
node scripts/check-install.mjs --compose
```

These checks use isolated credentials to verify login, upload, restart persistence, range reads and full downloads. The second requires Docker. See [Contributing](CONTRIBUTING.md) for browser decoding and seek tests.

[GitHub Actions](.github/workflows/build.yml) tests Windows, Linux and Docker on pushes, pull requests and manual runs. CI artifacts expire after 14 days. [Releases](https://github.com/M-Rice/Magnet-Harbor-/releases) include the binaries, offline image, configuration, matching source and `SHA256SUMS`. Publishing requires a maintainer to enable `publish` on a manual run from upstream `main` and pass the checks.

## License

Copyright © 2026 Magnet Harbor contributors. Original code is distributed under [GNU AGPL v3.0 only](LICENSE), without warranty. Keep the copyright and license notices and provide corresponding source when distributing the program. If you modify it and offer it over a network, give users a prominent way to obtain the complete corresponding source of that version at no charge. See [Third-party notices](THIRD_PARTY_NOTICES.md) and the generated `licenses-*.txt` files for dependency licenses.
