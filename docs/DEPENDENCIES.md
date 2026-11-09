# Phase 0 依赖与来源

采用规范冻结的 Go/pgx/sqlc/goose/AWS SDK v2 与 React/Vite/shadcn Radix/Tailwind/i18next/TanStack Query 栈。精确版本由 `services/api/go.mod`、`go.sum`、根 `package-lock.json` 和 Compose 镜像标签固定。TanStack Table、React Hook Form/Zod、图表与画布在实际消费阶段引入。

MinIO 当前开发镜像 `keel-minio:2025-10-15-9e49d5e` 对应固定 commit `9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a`。缺镜像时使用 `infra/dev/docker/minio.Dockerfile` 构建，与准备好的环境保持同版本，未替换存储服务。上游来源：[MinIO 官方发布记录](https://github.com/minio/minio/releases/tag/RELEASE.2025-10-15T17-29-55Z)。镜像包含上游 AGPLv3 license。

shadcn 官方 CLI 源码与 MIT license 保留于共享 UI；仅调整 tokens、布局组合和必要的纯函数/i18n 适配。没有加入其他 UI 框架。
