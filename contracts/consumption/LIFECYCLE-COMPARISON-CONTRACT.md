# Lifecycle Comparison 与验收消费

## 现状和权威映射

实施前的通用交付验收能力分布在 Kickoff、Fabric、Provision 以及 CMDB 的核查能力中。「交付验收」接续这些结果，Validation 登记比较、处置与签署。项目路由沿共享 `X-Project-ID` / `X-Deployment-ID` 适配器传递授权范围。

| 来源 | 可复用的所有者实现 | 边界 |
| --- | --- | --- |
| Kickoff | `ReadPublished`、`VerifyTopologyRelease`、场景 Release | 规划比较绑定已发布 Release 和原 CMDB Revision。 |
| CMDB | 固定 Revision 成员、版本化型号预期、组件关联、Observation、历史时态读取 | Revision 成员数代表已有事实范围。设备缺失需要覆盖证据，规划记录和 LLDP 分别保留原语义。 |
| Topology | 固定阶段快照、连接稳定 ID 和只读下钻 | 比较详情引用原连接和资产 ID。归属、物理关系与裁定由 CMDB 提供。 |
| Fabric | 固定交付 Revision、ChangeSet 的配置 Diff、回读和运行核查 | ChangeSet 会增加回读。比较冻结所消费的回读和字段证据。缺少专业核查时显示证据不足。 |
| Provision | 固定装机基线、实际回采、硬件操作前后证据和交付 Revision | 精确版本判定沿已批准基线。兼容矩阵未登记时没有兼容性结论。 |
| Flows | 平台已批准的工程任务、持久化执行和结构化输出 | 专项实测通过已绑定的 `provision.delivery_check.v1` 提交。Validation 校验实际目标和固定版本，按报告度量和判定规则得出检查结果。 |

待权威覆盖的内容包括完整现场设备盘点、缺少来源的物理端接和运行事实，以及未发布的版本兼容矩阵。缺口进入覆盖和 Finding，具体支持范围以当前实现记录为准。

## 新增所有权

HTTP 以 [validation.yaml](../openapi/validation.yaml) 为准。Validation 自有 Run、左右来源引用、规则版本、Finding、追加处置和验收记录。Keel 已有 CI、型号、关系、源文件和执行事实仍沿所属模块读取。Profile 与确定性规则用代码发布，比较仅固化所用规则版本和对照证据。整改链接只接受所属模块能够核实的已登记对象。

## 复现和验收

比较固定 Release、Revision 或明确的有效与记录时点。可变化来源记录检查所用字段和证据的摘要。运行结束后保留原始差异，复核是新 Run。Coverage 使用完成评估的规则对象数除以适用规则对象数，Pass Rate 使用评估通过数除以完成评估数。证据不足、来源不可用、新鲜度、冲突和不适用各自记录。签署只针对指定 Run 与签署时的处置记录，签署后按其冻结证据复现。

## 交付检查台

- `GET /validation/delivery` 按授权范围、工程阶段、查询条件和游标返回矩阵、当前输入、最近整组检查和签署条件。范围以项目、机柜、单个对象、已登记网络分组或 Fabric／Provision 正式交付批次选择。NVL72 托盘沿固定的整柜归属关联到机柜，具体 U 位使用实际落位证据。
- `POST /validation/delivery/checks` 按固定成员运行整组检查或定向复查。逐项下钻沿比较 Findings 查询选择检查项和工程对象。成员、阶段证据或适用实测报告变动后，旧检查继续可查，当前范围重新核查后才能签署。
- `/validation/delivery/test-launch` 预览并提交已批准的执行版本。真实输出可在 `/validation/delivery/test-evidence` 关联，也可登记经审核的现场报告。固定实际目标、计划及装机 Revision、执行时间、判定依据、指标单位和工件摘要。签署使用适用必验项与处置记录，报告保留原证据。

执行边界和本地验收见 [贯穿测试记录](../../docs/qa/lifecycle/workbench/README.md)。工程视图、判定规则和来源要求见 [交付检查消费设计](DELIVERY-VALIDATION-PROPOSAL.md)。

## 当前支持范围

| 比较 | 固定输入 | 结果边界 |
| --- | --- | --- |
| 规划与实际 | Kickoff Release → CMDB Revision 或实际交付 Version | 有证据的 CI、位置、角色与连接。现场漏采按覆盖处理。 |
| 型号预期与观测 | CMDB 固定型号预期 → 实际组件 | 按主机及组件类别比较数量，稳定槽位支持组成比较。预期部件与实物 CI 保持独立。 |
| Fabric 意图与运行 | 同一 ChangeSet 的目标及所选回读 | 下发后回读与后来发生的独立运行观测可分别比较。历史批次能提供的视角取决于其已保存证据。 |
| 装机基线与实际 | 已批准 Provision 基线及其回采 | 使用已批准的精确规则，未登记的版本范围、批准集合或兼容矩阵显示规则缺失。 |
| 操作前后 | 同一 Provision 硬件 Operation | 已留存的变更前和核验后事实。BIOS 生效以重启后回采为依据。 |
| 版本与历史 | CMDB Revision 或 `valid_at` 加 `known_at` | 支持已登记的资产、时态组件、位置、端接、LLDP、GPU 和实际地址证据。历史型号模板预期选择固定 Revision。 |
| 跨阶段 | Kickoff 规划与 Fabric／Provision Delivery 或所选实际 Revision | Delivery 的实际数据限于该批已交付 CI 集合。后继来源和阶段始终保留。 |

- 规划 Release 或 Revision 缺少固定 IPAM 分配集合时，该侧显示来源不足。实际接口地址回读仍可核查。
- 工程范围支持项目、部署、机柜、设备类型及稳定资产或组件 ID。设备组需要权威成员目录后才能作为正式范围。
- 任务已有租约、重试、安全取消和原子结果提交。当前以一次比较为恢复粒度。保留比较与签署状态供项目内查询，后续确有事件消费者时沿平台 Outbox 契约接入。
- 实测记录见 [交付验收 QA](../../docs/qa/lifecycle/README.md)。
