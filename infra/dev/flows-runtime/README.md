# Local script validation images

Run `python3 infra/dev/flows-runtime/build-environments.py` from the repository root. It builds both images, checks actual commands with networking disabled, and writes the environment catalog consumed by the backend. `--skip-build` verifies existing images. Run this on the **Kestra Docker host**; immutable local image IDs are host-specific. No KVM or VM is required.

| Environment | Actual contents | Intended check |
|---|---|---|
| `keel-v2-dev-flows-ubuntu-gpu:26.10-r1` | Pinned official Ubuntu 26.10, Python/Ansible/SSH, network/storage/RDMA discovery and diagnostic tools | Shell/Python execution, parameter substitution, file processing, command availability |
| `keel-v2-dev-flows-nvue:5.18.3-r1` | Debian 12, unchanged NVIDIA NVUE/addons package payloads from the official Cumulus 5.18.3 repository, native nvued startup | Real NVUE syntax validation and supported candidate configuration operations |

The NVUE container is **not a complete Cumulus VX appliance**. Vendor payloads are extracted with `dpkg-deb` without fabricating installed full-NOS dependencies or editing vendor code. Necessary Python/runtime dependencies are installed; package copyright notices remain. `/usr/lib/nvue/nvued-pre.sh` generates ephemeral internal credentials on startup. The verified entry point starts the original nvued using `/etc/default/nvued`; no credentials are baked into the image or exposed through Keel.

The signed NVIDIA repository and exact downloaded package SHA-256 checks are in `Dockerfile.nvue`. Repository release 5.18.3 ships **NVUE 1.14.0.81-cl5.18.2u5**; these are distinct version identifiers. Sources:

- [Official NVIDIA package repository](https://download.nvidia.com/cumulus/apt.cumulusnetworks.com/repo/dists/CumulusLinux-5.18.3/).
- [Official Ubuntu image](https://hub.docker.com/_/ubuntu).
- [Kestra Docker Task Runner](https://kestra.io/docs/task-runners/types/docker-task-runner).

Both images record installed package versions in `/usr/local/share/keel-package-manifest.tsv`. They do not provide GPU drivers, GPU passthrough, switch ASICs, real port/forwarding behavior or RoCE performance validation. Some native NVUE operations require full NOS/platform services and may fail; such failures are reported directly, never replaced by canned output. `nv config diff` returns **1 when a difference exists**; set the expected script exit code accordingly.

Container trials have no network access, no host/device/credential mounts, 1 CPU, 1 GB memory and a two-minute task timeout. They execute scripts, rather than merely parsing them. Normal production execution through anchor hosts is a separate path. Native Kestra remains the only execution engine.

The generated catalog records verified image IDs and timestamps for this local host. For another deployment, build/verify locally and inject its catalog via `KEEL_FLOWS_EXECUTION_ENVIRONMENTS_FILE`. Existing saved Flows are not silently moved to new image revisions.
