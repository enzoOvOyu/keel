# Validation 现场测量执行

Validation 的 `validation.specialist.v1` 测量任务通过现有 Flows AutoJob 和项目 Flow Binding 调度。流程固定批准方案、计划及实物版本和目标 CI。测量执行与验收判定分别留存。项目在已有验收方案编辑器中批准测试参数和指标。部署端配置实际机器、启动器与工具路径。

## 项目绑定

1. 将 `specialist_runner.py` 安装至授权 Kestra 进程执行环境的 `/opt/keel/validation/`。采集 HPL GPU 时序时，所选 Slurm 执行节点也需要通过同一受控路径读取此文件。Python 至少 3.11。
2. 在执行环境挂载 `/etc/keel/validation-sites.json`。沿既有站点 Slurm 连接、权限和工具部署，配置只读工具及固定的测量程序版本。使用原项目 UUID 和该项目已交付的稳定资产 CI，绑定实际 Slurm 节点名称。
3. 将 [qualification-flow.yaml](qualification-flow.yaml) 保存到目标项目的 Flows 命名空间。根据现场任务运行环境调整固定脚本路径和运行器。通过已有 Flow Binding 将已保存的流程版本绑定到 `validation.specialist.v1`。
4. 从相应 Validation 工作区使用已批准方案启动。运行详情会保留实际命令的原始工件、执行步骤和 SHA-256。审批权限、Flow 绑定、日志与工件访问沿已有 Keel 授权。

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
          "rdma_address": "192.0.2.10"
        }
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
        "dcgm": {
          "version": "<pinned dcgmi version>",
          "executable": "/usr/bin/dcgmi"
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
| RDMA | `message_size`, `duration_seconds`，精确一对目标 | `bandwidth` Gbit/s 和 `message_rate` Mpps。使用站点固定接口及对端地址，监听步骤和客户端原始输出独立留档。 |
| DCGM | `diagnostic_level`；稳定性工作区另指定 `duration_seconds` | 按实际目标与时点记录 `diagnostic_failures` count。原始 JSON 诊断细节保存在工件。 |
| HPL 和 HPL-MxP | `duration_seconds`, 适用时 `gpus_per_node`、`sample_interval_seconds`。算例、网格及拓扑运行参数取站点固定配置 | `compute_performance` GFLOP/s 和 `correctness_errors` count。合并有效算例时长。GPU 采样记录实际 GPU UUID、温度、功率、SM 时钟、利用率及不可纠正 ECC；设备不提供的指标留空。 |
| FIO | `duration_seconds` | 只读批准的测试存储，输出 `read_bandwidth` MiB/s、`read_iops` IOPS、`io_errors` count。 |
| 业务负载 | `duration_seconds` 通过 `KEEL_VALIDATION_DURATION_SECONDS` 传入站点固定工作负载程序 | 站点程序输出测量数组 `measurements` 与实际 `elapsed_seconds`。通过适用的独立批准指标判定。 |

方案可以单独批准 `min_duration_seconds`、`tool_version`、`min_samples` 和 `max_sample_gap_seconds`。未单独给定最低实测时长时，沿用目标运行时长。计数准确性由系统约束，数值阈值以批准方案为准。历史结果只供其实际执行范围与版本。运行器未连接、现场目标缺失、工具不匹配、未完成或证据不足时保留实际结论。记录的目标和 GPU 样本覆盖范围随报告一起提交。

NCCL 和 DCGM 在稳定性工作区重复执行完整测量，连续的测量轮次使用实际时点和进程墙钟时长，受站点批准的总时限约束。原始日志通过现有 Flows 工作台的项目授权下载，回执包含执行专用工件引用与 SHA-256。

工具依据 [NVIDIA nccl-tests](https://github.com/NVIDIA/nccl-tests)、[NVIDIA NVBandwidth](https://github.com/NVIDIA/nvbandwidth)、[NVIDIA HPC Benchmarks](https://docs.nvidia.com/nvidia-hpc-benchmarks/HPL_MxP_benchmark.html)、[NVIDIA DCGM](https://docs.nvidia.com/datacenter/dcgm/latest/learn/modules/dcgm-diagnostics.html) 与 [Linux RDMA perftest](https://github.com/linux-rdma/perftest)。
