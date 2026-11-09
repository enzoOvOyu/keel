# ADR-KEEL-V2-002：持续富化 CMDB 与分阶段交付数据

状态：Accepted
日期：2026-11-05

## 决策
Keel 的核心链路为 Kickoff 开局 → 三场景补录/消费 → Fabric/Provision 分阶段实施 → CMDB 持续富化 → Topology 分阶段展示/检查 → 后续正式验收 → CMDB 运维支撑。

CMDB 必须保存 planned、expected、observed、verified 四类事实，不允许后续实施数据覆盖原始规划。

## 关键决策
- 多租户 RBAC；Admin 本期建设完整审计、平台日志、全局配置、可选 SSO。
- 对象存储统一 S3 协议，开发环境使用 MinIO。
- CMDB 型号目录采用 Global Catalog + Tenant Catalog；公开官方数据可导入，普通私有服务器支持手动导入或 Kickoff 抽取后人工确认。
- Kickoff 的 Fabric 场景 Tab 是 IPAM/IP 规划写入入口；Fabric 消费 Network Input Release。
- Topology 分 Planning、Network Implementation、Installed 三阶段视角。
- Fabric 是交互式工程实施平台，不是固定流程一键推送。
- Provision 以真实硬件发现为先，未接入真机前不冻结厂商和安装兼容矩阵。

## 后果
模块必须传递 tenant/project/deployment、asset IDs、release/revision、provenance 和 observation metadata。后续验收模块消费规划与实际差异，不反向成为资产事实来源。
