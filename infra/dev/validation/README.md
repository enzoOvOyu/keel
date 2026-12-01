# Validation 现场测量执行

Validation 的 `validation.specialist.v1` 测量任务通过现有 Flows AutoJob 和项目 Flow Binding 调度。流程固定批准方案、计划及实物版本和目标 CI。测量执行与验收判定分别留存。项目在已有验收方案编辑器中批准测试参数和指标。部署端配置实际机器、启动器与工具路径。

## 项目绑定

1. 将 `specialist_runner.py` 安装至授权 Kestra 进程和 Slurm 执行节点的 `/opt/keel/validation/`。GPU 采样、CUDA 设备身份和 RDMA 端口计数通过节点上的同一脚本读取。Python 至少 3.11。
2. 在执行环境挂载 `/etc/keel/validation-sites.json`。沿既有站点 Slurm 连接、权限和工具部署，配置只读工具及固定的测量程序版本。使用原项目 UUID 和该项目已交付的稳定资产 CI，绑定实际 Slurm 节点名称。
3. 将 [qualification-flow.yaml](qualification-flow.yaml) 保存到目标项目的 Flows 命名空间。根据现场任务运行环境调整固定脚本路径和运行器。通过已有 Flow Binding 将包含两个执行工件输出的流程版本绑定到 `validation.specialist.v1`。
4. 从相应 Validation 工作区使用已批准方案启动。Flows 流式校验原始日志的 SHA-256。Validation 对完整 NDJSON 测量流验证摘要与行数，再按冻结范围判定。首屏显示摘要，正式明细可以按目标、指标和时间窗读取。

以下为站点映射的字段示例。现场补入本项目真实 UUID、目标地址、受控工具路径和版本。

```json
{
  "projects": {
    "<project UUID>": {
      "srun": "/usr/bin/srun",
      "launcher_args": ["--mpi=pmix", "--partition=gpu-validation"],
      "nodes": {
        "<delivered compute CI UUID>": {
          "host": "gpu-a01",
          "rdma_device": "mlx5_0",
          "rdma_port": 1,
          "rdma_address": "192.0.2.10",
          "rdma_ports": {
            "<Fabric fixed CMDB Port ID>": {
              "device": "mlx5_0",
              "port": 1,
              "address": "192.0.2.10",
              "gid_index": 3,
              "netdev": "eth1",
              "lossless_priority": 3
            }
          }
        }
      },
      "measurement_exporter": {
        "executable": "/opt/validation/correlated-site-metrics",
        "metrics": {"rack_power_kw": "kW", "coolant_inlet_temp_c": "C", "nic_error_count": "count"}
      },
      "tools": {
        "nccl": {
          "version": "<pinned nccl-tests build>",
          "binary_dir": "/opt/nccl-tests/build",
          "timeout_seconds": 3600,
          "environment": {"NCCL_IB_HCA": "=mlx5_0:1"}
        },
        "nvbandwidth": {
          "version": "<pinned nvbandwidth build>",
          "executable": "/opt/nvbandwidth/nvbandwidth"
        },
        "rdma": {
          "version": "<pinned linux-rdma perftest build>",
          "executable": "/usr/bin/ib_write_bw",
          "server_port": 18515
        },
        "network_failover": {
          "version": "<approved site failover capture revision>",
          "executable": "/opt/validation/capture-network-failover"
        },
        "dcgm": {
          "version": "<pinned dcgmi version>",
          "executable": "/usr/bin/dcgmi"
        },
        "cpu": {
          "version": "<pinned sysbench build>",
          "executable": "/usr/bin/sysbench"
        },
        "memory_bandwidth": {
          "version": "<pinned STREAM build and architecture>",
          "executable": "/opt/validation/stream_openmp"
        },
        "cuda_functional": {
          "version": "<pinned CUDA samples build>",
          "executable": "/opt/validation/vectorAdd"
        },
        "software_packages": {
          "version": "<pinned package tooling>",
          "manager": "dpkg",
          "executable": "/usr/bin/dpkg-query"
        },
        "hpl_mxp": {
          "version": "<NVIDIA HPC benchmark version>",
          "executable": "/opt/hpc-benchmarks/hpl-mxp.sh",
          "args": ["<approved site grid/size/affinity arguments>"]
        },
        "fio": {
          "version": "<pinned fio version>",
          "executable": "/usr/bin/fio",
          "job_file": "/opt/validation/readonly-storage.fio"
        },
        "workload": {
          "version": "<site workload driver revision>",
          "executable": "/opt/validation/workload-driver"
        }
      }
    }
  }
}
```

## 确定性测量

| 类型 | 方案参数 | 实测字段 |
|---|---|---|
| NCCL | `collective`, `message_sizes`（字节）, `gpus_per_node`, `iterations`, `warmup_iterations`, 可选 `transport`；稳定性工作区另指定 `duration_seconds` | `latency` us, `algorithm_bandwidth` / `bus_bandwidth` GB/s, `wrong_elements` count。两个数据放置模式分别记录。实际 GPU UUID 通过命令输出的节点与 PCI 身份对照，跨 NVLink 节点核对相同域及 Clique，RoCE／IB 按所绑定的设备和链路层核对。 |
| NVBandwidth | `test_case`, `gpus_per_node`，适用时批准 `transport=nvlink` | GPU 对的 `bandwidth` GB/s 或工具明确报告单位的 `latency`。缺矩阵成员保留缺证据。 |
| RDMA | `message_size`、`duration_seconds`、固定 Fabric 平面上的一对已选主机端口 | `bandwidth` Gbit/s、`message_rate` Mpps。已绑定端口校验活动链路层。支持计数的接口记录测试前后增量，包括 IB 符号错误、链路掉线、接收错误、RoCE ECN 和指定优先级的 PFC 暂停帧。 |
| 网络路径切换 | `failover_mode` 为 `bond` 或 `redundant_path`、`duration_seconds`、两端各自固定的主用／备用物理路径 | 双向 `network_failover_interruption_ms`、`network_failover_lost_packets` 和 `network_failover_recovery_failures`。原始报告保留故障端口、备用激活和数据包时间。 |
| DCGM | `diagnostic_level`，稳定性工作区另指定 `duration_seconds` | 每个目标的 `diagnostic_failures` count，按工具子项及可确认的物理 GPU UUID 保存诊断状态和错误代码。 |
| CPU | `duration_seconds`、`cpu_threads`、`cpu_max_prime` | 每节点 sysbench CPU `cpu_operations_per_second` ops/s 和 `cpu_errors` count。对比时固定工具版本、线程和最大素数。 |
| 内存带宽 | 站点固定 STREAM 构建和线程／内存配置 | 每节点 STREAM Copy、Scale、Add、Triad 的 `memory_bandwidth` MB/s 和 `memory_errors` count。 |
| CUDA 功能 | `gpus_per_node` | Slurm 为每次向量加法分配一个 GPU，由 CUDA Driver API 读取实际 UUID，在该 GPU 上完成内核与结果校验，记录 `cuda_errors` count。 |
| 软件包核查 | `packages` 为项目批准的包名与精确版本，站点选择 dpkg 或 RPM | 每个批准项的实装结果及 `package_mismatches` count。RPM 版本使用 `epoch:version-release`。 |
| HPL 和 HPL-MxP | `duration_seconds`, 适用时 `gpus_per_node`、`sample_interval_seconds`。算例、网格及拓扑运行参数取站点固定配置 | `compute_performance` GFLOP/s 和 `correctness_errors` count。合并有效算例时长。GPU 采样记录实际 GPU UUID、温度、功率、SM 时钟、利用率及不可纠正 ECC；设备不提供的指标留空。 |
| FIO | `duration_seconds` | 所选节点并发运行批准的只读存储测试，输出 `read_bandwidth` MiB/s、`read_iops` IOPS、`io_errors` count。 |
| 业务负载 | `duration_seconds` 通过 `KEEL_VALIDATION_DURATION_SECONDS` 传入站点固定工作负载程序 | 站点程序在选定 rank 输出单份聚合 JSON，包含 `measurements` 与实际 `elapsed_seconds`。通过适用的独立批准指标判定。 |

方案可以单独批准 `min_duration_seconds`、`tool_version`、`min_samples` 和 `max_sample_gap_seconds`。未单独给定最低实测时长时，沿用目标运行时长。计数准确性由系统约束，数值阈值以批准方案为准。历史结果只供其实际执行范围与版本。运行器未连接、现场目标缺失、工具不匹配、未完成或证据不足时保留实际结论。记录的目标和 GPU 样本覆盖范围随报告一起提交。

NCCL 和 DCGM 在稳定性工作区重复执行完整测量，连续的测量轮次使用实际时点和进程墙钟时长，受站点批准的总时限约束。原始日志通过现有 Flows 工作台的项目授权下载，回执包含执行专用工件引用与 SHA-256。

`sample_interval_seconds` 让 NCCL、DCGM、HPL、FIO 和站点业务任务在测量时采集可见 GPU 指标。站点也可以绑定已部署的 BMS、PDU、网卡或环境遥测导出器。导出器通过 `KEEL_VALIDATION_OBSERVATION_SCOPE` 取得准确目标 CI 和测量时窗，每行输出一条含 `asset_id`、`timestamp`、`metric`、`unit`、`value` 的 NDJSON。若测量对象是确定的机柜、PDU 或其他设备，在 `facility_asset_id` 中给出正式资产 CI。配置指标名称及单位须精确对应实际来源，如机柜 `rack_power_kw`（kW）、`coolant_flow_lpm`（L/min）、`coolant_supply_temp_c`（C）与 PDU `pdu_online`（count）。设备未提供字段时保持缺项。

## 固定网络端口与现场切换

Fabric 阶段的专项请求保存正式交付来源、网络平面、每侧主机 CI、主机物理端口和已观测交换机对端 CI／端口。节点 `rdma_ports` 的键是对应主机的 CMDB 物理端口 UUID，值明确到本机 RDMA 设备、端口和测试地址。RoCE 还使用同一接口已批准的 GID 索引。采集 PFC 时依站点登记的以太网接口和无损优先级。网络切换使用 `backup_local_port_id`、`backup_remote_asset_id` 和 `backup_remote_port_id` 保存已记录的第二条物理路径，主用和备用分别绑定不同的本机物理端口。

站点切换工具通过 `KEEL_VALIDATION_FAILOVER_SCOPE` 获取 `mode`、`duration_seconds` 和完整的 `target_paths`。使用站点既有受控切换流程和记录工具，Keel 校验报告、物理路径和两端流量。工具输出一个 JSON 对象，包含以下实际观测。

- `started_at` 和 `finished_at` 表示双向测试的实际时窗，使用带时区时间。
- `paths` 至少包含一个发生变化的主机。每项使用 `asset_id` 和 `target_paths` 中六个固定端口／对端字段，另给出 `failed_at` 与实际观察到的可选 `standby_active_at`。
- `flows` 包含双方各向另一端发包的记录。每项提供 `asset_id`、`peer_id`、`packets_sent`、`packets_received`、`last_primary_packet_at` 和实际恢复时的 `first_standby_packet_at`。中断按最后一笔主用路径有效包到第一笔备用路径有效包计算，丢包按所测窗口的发收差值计算。

只有已观测到备用激活、完整双向样本且达到批准阈值时才通过。流量未恢复保留失败与原始测量。缺少实际故障路径或计数时保留证据不足。

工具依据 [NVIDIA nccl-tests](https://github.com/NVIDIA/nccl-tests)、[NVIDIA NVBandwidth](https://github.com/NVIDIA/nvbandwidth)、[NVIDIA HPC Benchmarks](https://docs.nvidia.com/nvidia-hpc-benchmarks/HPL_MxP_benchmark.html)、[NVIDIA DCGM](https://docs.nvidia.com/datacenter/dcgm/latest/learn/modules/dcgm-diagnostics.html)、[Linux RDMA perftest](https://github.com/linux-rdma/perftest)、[sysbench](https://github.com/akopytov/sysbench)、[NVIDIA Grace STREAM 指南](https://github.com/NVIDIA/grace-cpu-benchmarking-guide/blob/main/src/foundations/STREAM/index.md) 和 [NVIDIA CUDA 向量加法示例](https://github.com/NVIDIA/cuda-samples/tree/master/cpp/0_Introduction/vectorAdd_nvrtc)。

RoCE 测试默认使用 v2。perftest 以固定端口对应站点绑定的地址选择活动的 v2 GID，再按两端各自的索引运行。多 Rail 的 NCCL 可在各主机配置 `nccl_roce_ports`，每项包含 `device`、`port` 及可选 `address`、`netdev`、`gid_index`。同一主机上的参与端口须能确定一个共同的 v2 GID 索引。结果保留每台主机的端口、索引以及实际使用的 NCCL 通道。
