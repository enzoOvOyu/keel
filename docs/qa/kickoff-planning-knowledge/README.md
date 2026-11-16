# 交互式开局 AI 知识链整改 — 2026-11-16

## 边界和权威

依据根目录交互式任务书§4/§8/规划联合优化基线、Engineering Agent Skill与Knowledge Sources Governance§5–8。仅交互式Proposal的知识输入、参考适用性/引用及原Reference目录数据。未修改确定性优化器、型号规格、入库/采用、权限、前端或CMDB/Topology冻结HTTP/数据契约。没有新增HTTP接口/生成DTO/数据库迁移。

## 修复

1. 原来按GPU家族广搜四片段，存在H200检索到OS支持表、GB200/GB300混入旧HGX参考、B300取到导航文字的问题。现从固定批准Pack读取来源清单，按原Reference的官方文档根路径/精确URL选择源，再按用户网络技术、显式模式、OOB/Storage和端口需求检索。来源清单一次读取，全部来源/主题一次批量SQL查询，沿原索引/权限边界，无全库文本下载。
2. 优先问题对应章节：架构→logical/superpod architecture；计算网络→physical/network fabrics；端口→hardware/components。不让组件列表中的同名词反复抢占三个主题。保持固定源Revision/chunk/hash/页/章节、官方适用范围；HGX/MGX参考不作为DGX/OEM精确BOM认证。
3. 模型只看到当次有官方来源支持的参考选项；来源引用绑定到对应Reference，过滤未选参考的旁支引用，缺失引用可由Go补充已经提供的对应来源，不编造证据、不增加人工门禁。章节不足记录为局部警告。AI整体不可用时原手动Reference/Pattern路径保持。
4. 沿原工程模式目录补充DGX H200/B200 InfiniBand参考。NVIDIA官方Architecture/Network Fabrics文档确认InfiniBand、32系统SU；复用原IB rail规则，没有创建新网络算法。修正GB300旧URL，补GB200/H100可用来源。目录版本2026-11-16.1、Prompt interactive-plan-v5，HTTP wire结构不变。
5. 使用现有Playwright浏览器的离线DOM解析导出18份官方单页正文，保留章节、列表、表格单元格及合并标识；排除导航、页眉页脚、脚本、广告侧栏。没有执行厂商脚本/跳外链，不引入生产解析框架。原HTML/hash留在var/knowledge-sources/nvidia，导出工具scripts/knowledge/export-reference-pages.cjs仅用于受控资料维护。

## 知识发布

通过既有Admin API完成上传→ClamAV扫描→提取→逐源预览/适用范围审核→批准→Pack构建/回归→CAS激活。新Pack **01a1e325-8cc6-76a7-9634-df276b8f9a64**，48个来源；原34来源中四份组合/噪声导出只从新包移除，加入18份单页正文（含H200/B200 IB新资料）。旧发布版本/来源内容未覆盖或撤销，历史计划和导入继续固定旧Pack。

发布来源、原文/导出hash、文件路径、来源Revision、Pack内容hash和原内置回归结果见publication.json；原资料清单同步docs/knowledge/nvidia-source-manifest.json；原import-nvidia.py按实际PDF/MD/TXT扩展名和MIME上传，修正原来一律当PDF的格式问题，上一active_publication保留到publication_history。内置Pack回归不等于架构正确性认证。

**旧计划不会自动换包。** 新建计划固定新包；已有计划保留原固定版本，避免静默改变历史结果。本任务没有增加自动迁移/重跑或新的用户操作。

## 实际验证

- Kickoff/Skill/Knowledge/规划/解析/Worker/Gateway Go测试及Go服务构建通过；环境依赖测试按原开关跳过。
- 六平台（含H100两种网络，共七组合）真实发布Pack检索＋确定性模型响应检查通过，约0.13秒为七个代表性小样例的测试总耗时，非生产SLO。H100/H200/B200/B300分别读取架构、网络结构、硬件章节；GB200/GB300只读各自参考PDF；无OS支持表、网页导航或Agent Toolkit营销段落。详细来源/片段引用见retrieval.json。此项模型响应是stub，不能当作真实架构推荐质量。
- 混合H200/B300验证：即使模型只返回B300引用，Go仍为选定H200参考补对应已检索来源，不借另一平台引用替代；跨文档根路径隔离、模式/技术筛选、章节排序及原候选Schema/伪造引用回归通过。
- **一次真实AI API调用**：独立QA项目406f9134-13b0-4632-a34a-13897bba698c，新计划固定新Pack，选择精确已发布DGX H200型号。该次AI固定47源中间包；最终包补回原组合文档的软件正文成为48源，保留其他Skill知识覆盖，未重跑AI。返回dgx-h200-superpod-ib、ib-rail-leaf-spine与独立oob-fanout，带有效知识引用，约21.6秒。没有运行确定性生成、采用、CMDB写入或Release发布。详见live-proposal.json；隔离项目/草稿留作追溯，不影响已有项目。
- 后端部署及readyz通过；本轮无前端修改，未做无关浏览器页面截图。

## 限制

厂商图片/拓扑图不被猜成端接事实；较长表格仍需结合原页和型号能力，不宣称所有表格/图片均完成语义提取。Reference来源与章节对应只提供受控架构依据，不代表每条自然语言解释均已工程认证；精确设备能力和数值继续来自型号与Go计算。完整多规模规划、现场兼容性、生产SLO不因本轮知识整改视为验收完成。
