<p align="center">
  <img src="docs/assets/logo.svg" width="96" height="96" alt="磁力港 Logo">
</p>
<h1 align="center">Magnet Harbor · 磁力港</h1>
<p align="center">自托管的磁力播放器与下载工作台。先看目录，再决定哪一集要播放、哪一集要保存。</p>
<p align="center">
  <a href="https://github.com/M-Rice/Magnet-Harbor-/actions/workflows/build.yml"><img src="https://github.com/M-Rice/Magnet-Harbor-/actions/workflows/build.yml/badge.svg?branch=main&amp;event=push" alt="main 分支构建与测试状态"></a>
  <a href="https://github.com/M-Rice/Magnet-Harbor-/releases/latest"><img src="https://img.shields.io/github/v/release/M-Rice/Magnet-Harbor-?color=168569&amp;label=release" alt="最新正式版"></a>
  <a href="https://github.com/M-Rice/Magnet-Harbor-/pkgs/container/magnet-harbor"><img src="https://img.shields.io/badge/GHCR-linux%2Famd64-287b9b?logo=docker&amp;logoColor=white" alt="GHCR Linux amd64 镜像"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0--only-51677a" alt="许可证 AGPL-3.0-only"></a>
</p>
<p align="center">
  <strong>简体中文</strong> · <a href="README.en.md">English</a>　|　<a href="https://m-rice.github.io/Magnet-Harbor-/">项目官网</a> · <a href="https://github.com/M-Rice/Magnet-Harbor-/releases/latest">下载正式版</a> · <a href="https://m-rice.github.io/Magnet-Harbor-/#install">一键复制 Docker 命令</a> · <a href="#功能截图">功能截图</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/player.png">
    <img src="docs/assets/demo.gif" width="882" alt="在工作台粘贴磁力链接，打开《海岸手记》目录，选择第二集《灯塔与帆》并在浏览器播放">
  </picture>
</p>

演示使用本机测试节点和原创 WebM 短片，等待时间经过压缩。[查看静态画面](docs/assets/player.png)

## 使用方式

在自己的电脑或服务器上运行一个 Go 程序，就能从浏览器管理任务。React 界面已内嵌，SQLite 在本地保存任务和会话。即使目录里只有一个视频，也会等你点击「播放」。

| 你想做什么 | 在网页上怎么操作 |
| --- | --- |
| 先看有哪些文件 | 在工作台解析磁力链接，或上传种子文件。支持 40 位十六进制和 32 位 Base32 的 `btih`。 |
| 播放其中一集 | 展开文件夹，点击视频旁的「播放」。浏览器通过 HTTP Range 读取需要的片段。 |
| 保存视频 | 点击文件旁的「下载」保存到浏览器指定的位置；使用「批量下载到服务器」才会设置服务器下载任务。 |
| 没有做种者 | 在「视频库」导入已有视频或登记允许的 HTTP(S) 直链，可独立播放。已有种子目录时，可按文件大小筛选并校验分片，校验完整后再关联。 |

**只播放也会传输数据并使用磁盘缓存。** 它不会自动勾选整部视频做长期下载。请只使用你有权访问、保存和分享的内容。BT 网络会向对端暴露 IP 和资源标识，详见 [安全说明](SECURITY.md)。

## 功能截图

| 下载工作台 · 添加链接并查找任务 | 文件目录 · 逐集播放或下载 |
| :---: | :---: |
| [![下载工作台](docs/assets/workspace.png)](docs/assets/workspace.png) | [![文件目录与操作按钮](docs/assets/files.png)](docs/assets/files.png) |
| **网页播放器 · 拖动进度条** | **视频库 · 导入本地文件或直链** |
| [![网页播放器](docs/assets/player.png)](docs/assets/player.png) | [![视频库](docs/assets/library.png)](docs/assets/library.png) |

<details>
<summary>查看手机上的选集与下载界面</summary>
<p align="center"><img src="docs/assets/mobile.png" width="320" alt="手机端文件目录，每集均可单独播放或下载"></p>
</details>

## 免编译安装（x86-64）

从 [v0.1.0 正式版](https://github.com/M-Rice/Magnet-Harbor-/releases/tag/v0.1.0) 选择安装包，解压后进入 `dist`，复制 `config.example.yaml` 为 `config.yaml`。

| 系统 | 生成密码哈希 | 启动服务 |
| --- | --- | --- |
| [Windows ZIP](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-windows-amd64.zip) | `./magnet-player.exe hash-password` | `./magnet-player.exe` |
| [Linux tar.gz](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-linux-amd64.tar.gz) | `./magnet-player hash-password` | `./magnet-player` |

先生成哈希，把完整输出填到 `config.yaml` 的 `auth.admin_password_hash`，再启动服务。打开 [http://127.0.0.1:7799](http://127.0.0.1:7799)，使用 `admin` 和自己设置的原始密码登录。

## Docker Compose 快速启动

需要 Docker Engine 或 Docker Desktop，使用支持 `up --wait` 的 Compose v2 或更高版本。将 Release 附件 [compose.yaml](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/compose.yaml) 与 [env.example](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/env.example) 保存到同一空目录。首次安装时将 `env.example` 复制为 `.env`，升级时保留已有 `.env` 和原目录名。

固定版本镜像为 `ghcr.io/m-rice/magnet-harbor:v0.1.0`（Linux amd64）。无法访问 GHCR 时，下载 [离线镜像](https://github.com/M-Rice/Magnet-Harbor-/releases/download/v0.1.0/magnet-harbor-v0.1.0-docker-linux-amd64.tar.gz)，用 `docker load -i magnet-harbor-v0.1.0-docker-linux-amd64.tar.gz` 代替下方的 `docker compose pull`。如需从源码构建，请在仓库根目录使用仓库自带的 `compose.yaml`，复制 `.env.example` 为 `.env`，用 `docker compose build` 代替拉取。

```sh
docker compose pull
docker compose run --rm --no-deps harbor hash-password
```

按提示输入自己设置的密码（UTF-8 编码后 12～72 字节）。复制命令输出的整行 bcrypt 哈希，填到 `.env` 的单引号之间，保留所有 `$` 字符：

```dotenv
MP_AUTH_ADMIN_PASSWORD_HASH='在这里粘贴完整哈希'
```

不要填明文密码。系统没有预置密码，缺少有效哈希时服务会拒绝启动。

```sh
docker compose up -d --wait
docker compose ps
```

打开 **[http://127.0.0.1:7799](http://127.0.0.1:7799)**，使用 `admin` 和刚才输入的原始密码登录。首次验证可在视频库导入自己的短 WebM 或 MP4，确认播放、拖动与下载，不依赖公网做种者。

| `.env` 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `HARBOR_PORT` | `7799` | 网页仅绑定宿主机回环地址，容器内为 `8080`。 |
| `MP_BT_LISTEN_PORT` | `42069` | BT 对端通信，映射宿主机的 TCP 和 UDP 端口。与网页端口分开。 |
| `MP_STORAGE_HTTP_HOSTS` | 空 | 允许访问的公网视频主机，逗号分隔，如 `media.example.org,cdn.example.org:8443`，不要填协议或路径。 |
| `MP_AUTH_SECURE_COOKIE` | `false` | 接入 HTTPS 反向代理后设为 `true`，保留原始 `Host` 和 Range 请求。 |

修改 `.env` 后执行 `docker compose up -d --wait`。查看启动日志使用 `docker compose logs --tail 80 harbor`。停机使用 `docker compose down`。升级前备份数据，换用新版 Release 的 `compose.yaml`，执行 `docker compose pull` 和 `docker compose up -d --wait`。源码部署则更新源码后执行 `docker compose up -d --build --wait`。**`down -v` 会移除数据卷。**

## 从源码运行

使用 Go 1.26.4、Node.js 22.18+（CI 使用 24）和 pnpm 11.25.0。可用 `npm install --global pnpm@11.25.0` 安装包管理器。构建脚本安装锁定依赖、构建前端、嵌入 `server/web/dist`、编译 Go 程序并收集许可文本。

Windows PowerShell：

```powershell
./scripts/build.ps1
Copy-Item ./dist/config.example.yaml ./dist/config.yaml
./dist/magnet-player.exe hash-password
```

Linux：

```sh
sh scripts/build.sh
cp dist/config.example.yaml dist/config.yaml
./dist/magnet-player hash-password
```

将哈希写入 `dist/config.yaml` 的 `auth.admin_password_hash` 字段，保留引号。Windows 执行 `./dist/magnet-player.exe -config ./dist/config.yaml`，Linux 执行 `./dist/magnet-player -config ./dist/config.yaml`。登录地址与 Compose 相同。拿到已构建的程序包时，解压到独立目录，从复制配置开始即可。

原生程序读 [YAML 配置](server/config.example.yaml) 和 `MP_` 环境变量，**不会读取 Compose 的 `.env`**。环境变量优先，如 `MP_SERVER_LISTEN=127.0.0.1:7799`。开发时可另开终端执行 `pnpm --dir web dev`，Vite 将 `/api` 代理到本机 `7799`。

## 数据与播放限制

原生程序的相对路径以配置文件所在目录为准。按上述步骤，数据在 `dist/data/`。Compose 使用命名卷 `media` 挂载到 `/app/data`，容器使用 UID 10001。备份时停服并保留整个数据目录及私有配置。

| 相对数据目录 | 用途 |
| --- | --- |
| `app.db` | SQLite 任务记录和登录会话。 |
| `downloads/` | 主动选择的服务器下载。 |
| `stream-cache/` | BT 播放分片，可能占用磁盘。 |
| `library/` | 导入的视频副本、匹配关系、直链记录及 HTTP 分块缓存。默认视频库 10 GiB，HTTP 缓存 1 GiB。 |
| `metainfo/` | 任务种子元数据，用于重启恢复。 |

- **长时间没有目录**：链接中的哈希不包含文件名。需要对端或可信元数据源提供目录。可在任务详情补充匹配的 `.torrent`。示例开启 DHT 和静态 Tracker，默认关闭第三方元数据缓存和 Tracker 自动更新。自建元数据源可在 YAML 中配置 `bt.public_metadata_cache: true` 和 `bt.metadata_sources`，使用包含 `{HASH}` 或 `{hash}` 的公网 HTTPS 模板。
- **有目录但播放超时**：目录和视频字节来自不同阶段。若没有任何对端提供所需分片，增大缓冲也无法补齐。可使用已导入副本或可用直链。直链要支持 `206 Partial Content`，并提供强 ETag 或有效的 Last-Modified，不支持跳转和内网地址。
- **能下载但不能解码**：播放取决于浏览器对封装、音视频编码的支持。RMVB 转码需要服务器 PATH 中有支持 libx264 和 AAC 的 FFmpeg。默认容器未包含 FFmpeg。TorrServer 备用引擎默认关闭，只支持同一网络命名空间的本机服务；日常运行不需要 qBittorrent。

## 开发与自动构建

`web/` 是 TypeScript 界面，`server/internal/` 包含认证、BT 引擎、任务、视频库和流服务，`scripts/` 提供构建和本地测试。首次运行 Go 测试前先执行完整构建，确保嵌入资源已生成。

```sh
node scripts/check-install.mjs
node scripts/check-install.mjs --compose
```

第一条检查原生程序，第二条需要 Docker。两者使用独立随机凭据，验证登录、上传、重启持久化、分段读取和整文件下载。实际解码与拖动由 [浏览器测试](CONTRIBUTING.md) 覆盖。

[GitHub Actions](.github/workflows/build.yml) 在推送、PR 和手动触发时执行 Windows、Linux 构建以及容器验证。普通构建的 Artifacts 保留 14 天。正式版附件保存在 [Releases](https://github.com/M-Rice/Magnet-Harbor-/releases)，包含程序、离线镜像、配置、对应源码和 `SHA256SUMS`。仅当维护者在上游 `main` 分支手动勾选 `publish` 并通过全部验证时才发布版本。

## 许可证

Copyright © 2026 Magnet Harbor contributors。原创代码采用 [GNU AGPL v3.0 only](LICENSE)，无担保。分发时请保留版权、许可声明和对应源代码。若修改后通过网络提供服务，应在用户可见的位置提供获取该版本完整对应源码的免费入口。第三方依赖按各自许可证授权，详见 [第三方说明](THIRD_PARTY_NOTICES.md) 和构建生成的 `licenses-*.txt`。
