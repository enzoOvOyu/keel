# 独立脚本批次预览

此配置仅供分支验收，不替换主Keel：前端5196、后端8091，沿原Docker开发网络连接Kestra2.0.7，数据库为独立副本`keel_flows_scripts_dev`。迁移00078只应用副本，主数据库未由本任务迁移。新增三个无宿主端口的专用SSH fixture，现有业务设备不作为命令目标。

```sh
CGO_ENABLED=0 go build -o /tmp/keel-flows-scripts-server ./cmd/server # cwd services/api
node node_modules/vite/bin/vite.js build apps/web                  # cwd repo root
docker compose -f infra/dev/flows-script-batches-preview/compose.yaml up -d
```

后端使用本机0600文件`/tmp/keel-flows-script-batches-backend.env`，不进Git。重新准备时从既有部署配置继承数据库/会话/文件引用签名及Kestra认证，覆盖DATABASE_URL到独立副本、关闭后台业务worker；不得把预览迁移运行到主数据库。配置文件和二进制路径可由compose中KEEL_FLOWS_PREVIEW_ENV/KEEL_FLOWS_PREVIEW_BINARY替换。

新部署项`KEEL_FLOWS_SCRIPT_SSH_PROFILES`是JSON数组，字段与用途见`contracts/FLOWS-API-BASELINE.md` §11。每项必须明确项目allowlist、镜像digest、可达目标的Docker网络、现有Kestra Secret名称及可信public known_hosts。当前`dev-ssh`只授权两个测试项目，目标为`keel-v2-dev-script-target-{1,2,3}`，SSH用户keeltest。生产连接需要管理员配置真实项目/凭据/主机公钥，不自动复用测试授权。

已有账号可在独立预览中登录；账号/项目事实来自创建副本时的快照，预览变更不会回写主Keel。页面入口`/projects/<projectId>/flows/jobs`。不要提交env、登录session、SSH私钥或数据库dump。

复现API验收：提供tests/flows/workbench_e2e.py要求的session环境及KEEL_BASE_URL=http://127.0.0.1:8091、KEEL_SCRIPT_TARGETS_JSON（三个已授权资产与专用SSH连接对象），运行`python3 tests/flows/script_batches_e2e.py`。浏览器验收使用KEEL_SCRIPT_SESSION_FILE（0600的token/project临时文件）和KEEL_WEB_URL，运行`node tests/flows/script_batches_browser.cjs`。测试只执行echo/sleep/显式非零退出脚本，不写CMDB或业务设备。
