# 07. API、事件与场景发布契约

## 1. 原则

- 所有 API 固定使用 `/api/v1` 前缀；资源、命令和查询语义按本文件定义，不允许实现时自行更改路径或命名。
- 前端不得直接操作数据库。
- 场景消费者不得依赖 Kickoff 前端 API。
- 写入命令必须携带幂等键/预期 revision（适用时）。
- 所有列表接口分页；不得默认返回项目全部组件/连接。
- 所有发布消费必须显式指定 release_id 或 revision_id。

## 2. 建议 API 分组

| Group | 示例路由 | 责任 |
|---|---|---|
| Imports | `/api/v1/kickoff/imports` | 创建任务、状态、重试、取消（安全阶段） |
| Extractions | `/api/v1/kickoff/imports/{id}/candidates` | 候选和证据 |
| Reviews | `/api/v1/kickoff/reviews` | 审核、批量确认、驳回、修正 |
| Assets | `/api/v1/cmdb/assets` | 资产、身份、绑定 |
| Models | `/api/v1/cmdb/models` | 型号、revision、profile |
| Hardware | `/api/v1/cmdb/components` | 组件和槽位 |
| Placement | `/api/v1/cmdb/placements` | 机柜落位 |
| Connectivity | `/api/v1/cmdb/connections` | 端点、线缆、物理连接 |
| IPAM | `/api/v1/ipam/address-domains`, `/prefixes`, `/assignments` | 地址、分配、释放 |
| Scenarios | `/api/v1/kickoff/scenarios/{topology|fabric|provisioning}` | 场景资料、状态 |
| Readiness | `/api/v1/kickoff/readiness` | 规则和阻断项 |
| Releases | `/api/v1/kickoff/releases` | 创建、查看、消费发布版本 |
| Changes | `/api/v1/kickoff/changes` | 变更、影响分析 |
| Projections | `/api/v1/topology/views/*` | 五个拓扑页面查询投影 |

## 3. 命令/查询分离

Command 示例：CreateImport、ConfirmCandidates、CreateAssetBinding、UpdatePlacement、AssignIP、ApplyProfile、PublishScenario。Command 返回 command_id、revision、affected_entities 和 validation summary，不返回整个项目图。

Query 示例：GetImportStatus、ListReviewItems、GetRackDetail、TraceLink、GetNetworkArchitecture、GetReadiness、GetReleaseSnapshot。

## 4. 标准响应元数据

```json
{
  "meta": {
    "schema_version": "1.0.0",
    "project_id": "uuid",
    "revision_id": "uuid",
    "generated_at": "2026-11-04T08:00:00Z",
    "freshness": "current"
  },
  "data": {},
  "validation": {"errors": 0, "warnings": 0, "status": "pass"}
}
```

错误响应应包含稳定 `code`、用户可读 `message`、字段路径、冲突对象、可执行建议和 trace_id。不得把 SQL 错误或内部栈直接暴露前端。

## 5. 导入 API

- `POST /imports`：上传完成后创建 ImportJob，声明 mode、project、文件引用、目标意图（可选）。
- `GET /imports/{id}`：阶段、进度、耗时、计数、失败详情。
- `GET /imports/{id}/candidates`：分页读取候选。
- `POST /reviews/bulk-confirm`：候选 ID + expected revision + decision policy；服务端重新校验。
- `POST /reviews/{id}/resolve`：单个冲突处理。
- `POST /imports/{id}/retry`：从可恢复 checkpoint 重试。

不要在一个请求中等待大文件完成全部解析和写库。采用任务状态查询/SSE 或短轮询；SSE 断开后可恢复查询。

## 6. 场景发布协议

ScenarioRelease 必须冻结：project_id、scenario、release_no、data_revision_id、schema_version、dependency_release_ids、validation_summary、snapshot_ref、released_by、released_at。

Topology/Fabric/Provision 读取不可变 snapshot。发布后基础数据发生变化时，不覆盖历史 snapshot；根据 dependency registry 标记受影响 release 为 stale，并要求重新验证/发布。

下游确认消费可记录 ConsumerReceipt：consumer、release_id、consumed_at、status、correlation_id。不能把“发布成功”误报为“下游已消费成功”。

## 7. 事件

建议 Outbox 事件：AssetCreated、AssetBound、ModelBindingChanged、PlacementChanged、ComponentChanged、InterfaceChanged、PhysicalConnectionChanged、IPAssignmentChanged、ProfileChanged、ScenarioReadinessChanged、ScenarioReleased、ScenarioInvalidated。

事件包含 event_id、event_type、schema_version、project_id、aggregate_id、aggregate_revision、occurred_at、correlation_id、change_set_id。事件只传变更元数据和引用，不广播整个资产数据。

消费者必须幂等处理；事件顺序按 aggregate revision 检查；失败可重试和死信处理。

## 8. 五个拓扑查询

- Global Topology：按 project/site/region 范围分页，返回摘要和稳定 ID；局部节点展开按需加载。
- Network Architecture：按 network/fabric/revision 读取节点、逻辑链路、层级关系。
- Physical Cabling：按 rack/device/port 读取 Cable、Endpoint、Transceiver 和状态。
- Link Tracing：输入起点 TP、拓扑类型、方向、最大 hop/depth；返回节点/边路径、缺口和截断标记。
- Rack Detail：返回 Rack 几何、placements、组件摘要、端口连接和电力摘要；不得把 UI 坐标当物理坐标。

Link Tracing 必须设置最大深度、访问节点上限和环路检测，支持路径类型过滤（physical/logical/technology）。

## 9. 版本与并发

所有修改类请求使用 If-Match/expected_revision 或等价机制。revision 不匹配返回 409 Conflict 和差异信息。批量命令必须说明 all-or-nothing 或 partial success 语义；不能模糊处理。IP 分配等强一致约束必须在事务/数据库层执行。


## 10. Canonical scenario keys
The three user-facing scenario keys are exactly `topology`, `fabric`, and `provisioning`. Labels are Topology, Fabric, Provisioning. The Fabric scenario is the Kickoff IP Plan/IPAM import and review entry; it is not the Fabric Blueprint workspace. API paths, event payloads, Release types and frontend routes must use these canonical keys.

Canonical release types: `topology_input`, `network_input`, `provision_input`. The UI label `fabric` maps to `network_input` for downstream compatibility; do not create two different network input release types.



## 11. Canonical Kickoff operation paths
All paths are under `/api/v1`; all collection endpoints use cursor pagination.

### Imports
- `POST /api/v1/kickoff/imports`
- `GET /api/v1/kickoff/imports/{importId}`
- `GET /api/v1/kickoff/imports/{importId}/files`
- `POST /api/v1/kickoff/imports/{importId}/start`
- `POST /api/v1/kickoff/imports/{importId}/cancel`
- `POST /api/v1/kickoff/imports/{importId}/retry`
- `GET /api/v1/kickoff/imports/{importId}/candidates`
- `GET /api/v1/kickoff/candidates/{candidateId}`

### Review
- `GET /api/v1/kickoff/review-queues`
- `POST /api/v1/kickoff/reviews/bulk-confirm`
- `POST /api/v1/kickoff/reviews/bulk-reject`
- `POST /api/v1/kickoff/candidates/{candidateId}/resolve`

### Scenario preparation
- `GET /api/v1/kickoff/scenarios/{scenarioKey}` where scenarioKey is `topology|fabric|provisioning`.
- `PATCH /api/v1/kickoff/scenarios/{scenarioKey}`
- `POST /api/v1/kickoff/scenarios/{scenarioKey}/validate`
- `GET /api/v1/kickoff/scenarios/{scenarioKey}/readiness`
- `POST /api/v1/kickoff/scenarios/{scenarioKey}/releases`
- `GET /api/v1/kickoff/releases/{releaseId}`
- `GET /api/v1/kickoff/releases/{releaseId}/consumers`

### Mapping profiles
- `GET /api/v1/kickoff/mapping-profiles`
- `POST /api/v1/kickoff/mapping-profiles`
- `GET /api/v1/kickoff/mapping-profiles/{profileId}`
- `POST /api/v1/kickoff/mapping-profiles/{profileId}/revisions`

The Fabric scenario calls the CMDB IPAM Plan Draft API. Kickoff does not expose a second IP assignment write endpoint.

