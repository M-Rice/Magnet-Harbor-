# 第三方组件

Magnet Harbor 的 AGPL-3.0-only 声明仅适用于本项目原创部分。第三方软件保留各自的版权、许可证及商标。以下列出主要直接运行依赖，版本以 [go.mod](server/go.mod)、[go.sum](server/go.sum) 和 [pnpm-lock.yaml](web/pnpm-lock.yaml) 为准。

| 组件 | 许可证与来源 |
| --- | --- |
| anacrolix/torrent v1.62.0 | [MPL-2.0，未修改的对应源代码](https://github.com/anacrolix/torrent/tree/v1.62.0) · [许可证](https://www.mozilla.org/MPL/2.0/) |
| chi v5.5.0 | [MIT](https://github.com/go-chi/chi/tree/v5.5.0) |
| Go 及 x/crypto、x/sys、x/term、x/time | [BSD-3-Clause](https://go.dev/LICENSE) |
| go-yaml v3.0.1 | [MIT 与部分 Apache-2.0](https://github.com/go-yaml/yaml/tree/v3.0.1) |
| modernc.org/sqlite v1.62.0 | [BSD-3-Clause](https://gitlab.com/cznic/sqlite/-/tree/v1.62.0)，[SQLite 核心为公有领域](https://sqlite.org/copyright.html) |
| React、React DOM 19.3.1 | [MIT](https://github.com/facebook/react) |
| React Router DOM 7.18.5 | [MIT](https://github.com/remix-run/react-router) |
| TanStack React Query 5.107.1 | [MIT](https://github.com/TanStack/query) |
| Lucide React 0.577.0 | [ISC 与 MIT](https://github.com/lucide-icons/lucide/blob/main/LICENSE) |

可在 `server/` 执行 `go mod download` 和 `go list -m -json all` 获取各 Go 模块的版本及源代码目录。在 `web/` 执行 `pnpm install --frozen-lockfile` 和 `pnpm licenses list --prod` 检查前端依赖。再分发二进制或镜像时，请随附适用的完整版权和许可文本、对应源码及构建脚本，并检查传递依赖和基础镜像的许可条件。

FFmpeg 和 TorrServer 是可选的外部程序，不包含在本仓库或默认运行镜像中。
