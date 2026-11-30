# GB300 单柜、多柜定容与工程输入核查

2026-11-30，本地原 GB300 模拟项目 `4c254619-8380-4328-9a14-eb376fc96ae3` 由 `planning-2026-11-30.2` 生成 `01a22a20-345a-7d2a-b605-3b95bf4f80e5`。API 逐条读回计算端接，A/B 各 72 条，计算 Leaf–Spine 0 条。单计算交换机故障后的最弱托盘计划接入线速 2,800 Gb/s。全部网络共 228 条规划端接，无未落位设备、待配端点或未算路径。输入中的 8 台多余 Leaf 和 8 台 Spine 列为计划备件。方案留在集中检查。

| 整柜规模 | 计算 Leaf | 计算 Spine | 验证 |
| --- | ---: | ---: | --- |
| 1 | 8 | 0 | 真实规划、API 回读与浏览器 |
| 2 | 8 | 4 | 真实核查 API 与布线回归 |
| 3 | 16 | 8 | 真实核查 API 与布线回归，末组按一柜 |
| 4 | 16 | 8 | 真实核查 API 与布线回归 |
| 5 | 24 | 12 | 布线回归，末组按一柜 |
| 8 | 32 | 12 | 真实核查 API 与布线回归 |

2、4、8 柜使用 NVIDIA 公布的独立计算 Spine 档位。其他多柜规模用实际节点与端口容量布线。8 柜核查沿用样例输入中的 16 台 Leaf、8 台 Spine 时，实测提示再补 16 台 Leaf、4 台 Spine。 [NVIDIA 计算网参考](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html#compute-node-east-west-fabric-table)

1440×900 浏览器点击「核查并继续」发起真实核查，请求完成后结果出现在设备需求区，用户确认后进入规划生成。 [浏览器验收](preflight-1440.png)
