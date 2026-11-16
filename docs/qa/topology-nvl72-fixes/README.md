# NVL72 机柜图缺陷验收

依据：Rack设计§4.2/4.3/5、Rack消费契约§14.4、全局Design System与Component Stack。

- `browser.json`：真实授权项目、固定Revision的只读浏览器验收；五种模式、成员选择、端口定位、URL恢复、跨柜/返回、SVG导出。两种桌面尺寸无页面错误、API错误及业务写请求。
- `stale-owner-fixed-1440.png`、`selected-port-fixed-1440.png`：选择一致性及当前端口保留。
- `rear-1920.png`、`dual-1920.png`：单/双面真实成员。
- `ordinary-regression-1440.png`：实际Cable跳转到原普通机柜画布。
- `model-error-visible-1920.png`：仅浏览器拦截型号读响应为503，验证错误可见且捕获装配保留；不是生产事实。
- `geometry-fixture.json`：仅浏览器注入600×1068×2236mm尺寸验证剖面用深度、端点不与柜体重叠；没有向项目或数据库写入该尺寸。
- `assembly.svg`：实际画布导出。

7项定向回归、定向ESLint、TypeScript检查和本轮Vite构建通过。未重跑AI/入库，未修改API、业务服务或正式数据。未宣称未知内部U/工厂端接已补齐，也不将样例性能当生产规模SLO。
