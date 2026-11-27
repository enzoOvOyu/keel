# BioFabric 端接编排与验收

- 经典绘图采用端口横线、线缆竖列和正式端点方块。行按登记位置和设备排序，横线覆盖实际端接范围。 [BioFabric 官网](https://biofabric.systemsbiology.net/) · [Longabaugh，2012](https://doi.org/10.1186/1471-2105-13-275)
- 2026 年的研究表明，读图依赖稳定编排，连续关系也适合作为视觉线索。Keel 依工程关系先排序再分页，按已证实的并行配线定位端口关系，每根线保留独立列。 [Weaving (Bio)Fabric，GD 2026](https://doi.org/10.4230/LIPIcs.GD.2026.23) · [Unfolding Ordered Matrices into BioFabric Motifs，EuroVis 2026](https://diglib.eg.org/items/2ad99fa6-3ed9-4f4a-b02c-c65809cb7ba8)
- 固定 Planning Revision `6f0f8c05-cc53-4797-a5de-77f791cc595a` 的 B300 SU 通过真实 API 分两次读回 24＋12 根线缆列，列 ID 无重复，切换排序拒绝复用旧游标。A 平面矩阵单元格返回的 16 列均来自同一成员集合。
- 1440 × 900 桌面验证了紧凑切换、点击列查询精确成员、刷新恢复和翻页。模型回归覆盖缺端和同 Cable 多组端点。 [验收截图](biofabric-2026-1440.png)
