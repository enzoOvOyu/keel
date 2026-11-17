# Flows 生命周期独立预览

页面 http://localhost:5192；API 127.0.0.1:8089。使用现有登录账户及项目权限。

`docker compose -f infra/dev/flows-lifecycle-preview/compose.yaml up -d`

凭据通过 `/tmp/keel-flows-lifecycle-backend.env` 注入，不纳入仓库。静态 Go 二进制从 `/tmp/keel-flows-lifecycle-server` 挂载。复用现有 PG/Kestra，禁用 bootstrap、后台业务消费者和 AI，不运行迁移。只重启此 compose 的服务，不操作主环境。
