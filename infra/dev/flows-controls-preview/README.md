# Flows controls 独立预览

此配置只启动当前 worktree 的静态构建预览，监听5186；不重建后端、Kestra或5174。源代码来自本 worktree，依赖卷只读，缓存独立，复用现有开发网络/后端/登录。

```sh
npm run build -w @keel/web
docker compose -f infra/dev/flows-controls-preview/compose.yaml up -d --no-deps frontend
```

容器 `keel-v2-dev-flows-controls-preview`；访问 `http://localhost:5186`，使用现有账号登录并选择授权项目。预览保存/运行会调用真实后端；验收仅使用 docs/qa/flows/studio-controls/result.json 记录的 QA 项目，测试定时触发器停用。

仅停止本预览：

```sh
docker compose -f infra/dev/flows-controls-preview/compose.yaml down
```
