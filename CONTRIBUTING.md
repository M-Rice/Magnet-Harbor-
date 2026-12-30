# 贡献指南

请先按 [README](README.md) 从源码构建。前端产物会嵌入 Go 程序，第一次执行后端检查之前必须完成前端构建与嵌入。

```sh
pnpm --dir web run lint
pnpm --dir web test
go -C server mod verify
go -C server vet ./...
go -C server test ./...
node scripts/check-install.mjs
```

涉及播放、导入或下载界面时，执行以下检查。可通过 `MP_BROWSER_EXECUTABLE` 指向本机 Chromium 或 Edge 程序，跳过浏览器下载。

```sh
pnpm --dir web exec playwright install chromium
pnpm --dir web run test:e2e
pnpm --dir web run test:import
```

浏览器测试通过本地回环节点和实时生成的 WebM 验证单文件点播、目录选集、下载、拖动、重启与种子恢复。`.test-browser/` 和 `verification/` 仅供本机排查。若修改容器相关配置，运行 `node scripts/check-install.mjs --compose`；它使用随机项目名和专用卷，结束时只清理本次测试创建的卷。

提交前用 `git diff --cached --check`、`git diff --cached --stat` 和 `git status --short` 核对内容。测试请使用合成数据。PR 说明问题、可见行为和验证结果；涉及隐私或安全请参照 [SECURITY.md](SECURITY.md)。提交的原创贡献按 AGPL-3.0-only 授权，新增依赖须注明来源和许可条件。
