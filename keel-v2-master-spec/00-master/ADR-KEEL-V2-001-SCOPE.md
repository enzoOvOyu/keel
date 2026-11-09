# ADR-KEEL-V2-001：Greenfield 产品范围与交付路线

状态：Accepted
日期：2026-11-05

## 决策

全部从零开发新代码库，不读取、复制或 Review 旧实现代码。当前建设范围：
- Login / Authentication
- Admin / RBAC
- Project / Deployment
- CMDB
- Kickoff
- Topology 五个专业工作区

Topology 完成后的下一阶段：
- Fabric：已有完整产品设计，按 `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md` 实施。
- Provision：Kickoff 已有输入契约；需先完成独立产品详细设计，再实施。
- Auto Jobs：采用 Kestra 为执行基座，Keel 只开发业务适配器、任务契约和结果映射，不自研通用执行引擎。

## 领域边界
- CMDB 是资产身份、型号、硬件组成、接口/端口、物理连接和机柜位置的唯一权威数据源。
- Kickoff 负责资料导入、资产规则调用、异常核查、三场景补录和发布。
- Topology 消费 CMDB/Kickoff 的稳定 ID、关系、版本和证据，不创建第二资产库。
- Fabric 拥有网络 Blueprint/Intent、ZTP、配置编译、变更控制和网络 Assurance。
- Provision 拥有 OS/PXE/驱动/固件安装计划、执行状态和安装验收。
- Kestra 提供任务/Flow 执行运行时。

## UI 决策
所有模块统一使用 Keel Global Design System 和选定的第三方组件库栈；禁止自行重造基础组件。详见 `01-platform-foundation/COMPONENT-STACK-AND-REUSE.md`。

## 后果
Fabric 和 Provision 不是永久路由占位；仅在前序阶段完成前不提前开发。历史数据可选择性迁移，但旧代码不是实现参考。
