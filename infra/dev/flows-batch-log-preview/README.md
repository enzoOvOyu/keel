# 批次执行日志独立预览

前端 http://localhost:5194，API127.0.0.1:8090。使用现有账号和项目权限。

`docker compose -f infra/dev/flows-batch-log-preview/compose.yaml up -d`

静态服务二进制 `/tmp/keel-flows-batch-server`，凭据只由0600的 `/tmp/keel-flows-batch-log-backend.env` 注入，不提交。唯一容器及代理别名flows-batch-log-api，禁用bootstrap/后台消费者/AI；复用PG/Kestra，直接启动服务不执行迁移。页面静态构建沿现有Vite配置。

历史回归：`/projects/6273789a-1f92-48db-9b45-10402741c46a/flows/runs/5kXL4XCS3e9XXlI9FeOYCs`。不得重发其设备命令。安全QA批次位于独立QA项目，执行ID见docs/qa/flows/batch-log/api-result.json。
