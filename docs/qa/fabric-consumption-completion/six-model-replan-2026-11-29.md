# 六项目新版规划与消费复核

原六个模拟项目使用生成器 `planning-2026-11-29.1` 重新生成并准备确认清单。B300 原测试输入只有 4 台 Leaf 和 4 台 Spine。为测试完整 SU 预留，本次更新该草稿为 16 台 Leaf 和 8 台 Spine，生成 1,174 条双端端接。其他五个项目保留原输入。

| 项目 | 新规划 Generation | 确认清单 | 双端端接 | 端口规格冲突 | 落位歧义 |
| --- | --- | --- | ---: | ---: | ---: |
| H100 | `01a226ac-88f7-7b73-b134-99fa8903fea7` | `04a1388a-6e81-450a-8c4f-b2bcd0c4c69d` | 340 | 610 | 30 |
| H200 | `01a226ac-970d-727b-b545-6cbb79abf5ea` | `cc914596-aec5-46ea-8fdf-a4b939acbbfe` | 340 | 610 | 30 |
| B200 | `01a226ac-a70f-7beb-8eff-f1984910c78f` | `711fbe6c-2571-43af-aca0-8f3200f491c4` | 340 | 610 | 30 |
| B300 | `01a226ad-4ebf-77a6-a4ef-f2deaec05dde` | `72d2cb45-7fcc-43b5-b6cd-7fc32ef3dec5` | 1,174 | 278 | 28 |
| GB200 | `01a226ac-c0f4-7acc-bdf1-284ccf641367` | `ea1e7d07-dd16-4a64-91f7-065623b64fa0` | 784 | 1,430 | 115 |
| GB300 | `01a226ac-da56-79c2-a91e-fcb5428916f0` | `2312ace5-edf7-4290-80b9-1f1a1f696b02` | 676 | 576 | 81 |

- H100 实际提交，状态为 `partially_committed`。1,780 项中已写入 336 项，640 项待处理，804 项所在的 7 个依赖批次回滚并报 `RELATION_DEPENDENCY_CHANGED`。无新的固定 Planning Revision。其他五组生成了确认清单，停在待审核。B300 新交换机尚待创建产生的同批依赖单独计数。
- H100 样例 `H100-SPINE-00001 / OSFP cage 15 [2x400G:2]` 的原规划 Port 是 400G，模拟回采创建了同名 Interface 并正确指向该 Port。新规划端口按属主与名称取到两个不同类型的候选，错误报端口规格冲突。同一 UFM 设备同时有一条 planned 落位和一条 observed 落位，候选解析把两条都算成同层冲突。 [候选关系解析](../../../services/api/internal/cmdb/import_relations.go) · [提交依赖重读](../../../services/api/internal/kickoff/commit_relation_refresh.go)
- 下一步应让确认关系先按对象类型、稳定 ID 和规划事实层匹配，再按同一份确认清单处理旧计划落位和端接的有效期变更。对提交依赖检查实际变更回执，继续保留观测事实和已发布的旧快照。
- 原 Planning Revision 的 Topology 布线读回和 Fabric、Provision 工作区均返回 HTTP 200。当前六项目都没有发布新版规划快照，模拟数据仍使用原版本。
