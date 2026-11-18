# Keel managed Kea DHCP

Real ISC Kea DHCPv4 **2.6.3** and Control Agent from Debian trixie packages. No custom DHCP server. Linux Docker host networking receives management-network broadcasts; leases survive container replacement. Kea owns leases and DHCP state; Fabric owns project network intent and bootstrap resource references.

## Start

```sh
python3 infra/dev/kea/init.py
docker compose -f infra/dev/kea/compose.yaml up -d --build
```

Private configuration and a random Control Agent password are created under `.keys/kea/` (git-ignored). Existing configuration is never overwritten by initialization. The service initially listens on **no DHCP interface**. Control Agent listens on port **18080** with Basic authentication. `kea-dhcp4` serves UDP **67** after applying a management interface/subnet.

The Keel backend uses `KEEL_KEA_CONTROL_URL` (development default `http://host.docker.internal:18080`) and `KEEL_KEA_PASSWORD_FILE` (`/workspace/.keys/kea/password`). `KEEL_KEA_PASSWORD` supports externally provided credentials. No credential is returned to the browser. Compose adds the Linux host gateway alias.

## Configure from Fabric → ZTP / 接入

1. Enter the **Kea host** interface (e.g. `eno1`), management subnet, dynamic pool and optional gateway. The interface must exist and be connected. Save settings.
2. Apply DHCP configuration: native `config-get → config-test → config-set → config-write`, then probe. Only this Fabric workspace's subnet is replaced; other subnets are retained, overlapping ranges are rejected. Application is serialized against other Keel project updates.
3. Probe calls native DHCPv4 `status-get`, `version-get`, `config-get`. “Service reachable” means the DHCPv4 process responds. “DHCP ready” additionally means sockets are ready, DHCP is enabled and the saved project network revision is applied. Native socket/configuration errors remain visible.
4. Switch management ports must share the VLAN with the server, or a gateway must relay DHCP requests. A Control Agent probe cannot prove that the switch/relay can reach DHCP.
5. Enter a Keel URL reachable **from the switch**, not a browser-local loopback address. The current development frontend also proxies `/api/v1`; a reachable frontend/reverse-proxy URL may be used. An API bound only to host loopback is not directly reachable from switches.

Project NOS image URL, parameter-file URL and script fixed-file reference are saved, but **do not execute anything**. Script import, per-device expansion, batch dispatch and Flows integration are intentionally reserved for the next user task. No generic image installer is implied; ONIE installation and Cumulus startup ZTP are distinct stages.

The existing fixed-script/manual DHCP batch API remains compatible. Its ISC fragment is **not Kea configuration** and is not automatically published by applying the new network settings. Per-target MAC/IP/Option239 binding, image delivery and execution will be connected in the subsequent authorized integration; an address-only DHCP scope does not silently run old or new batches.

## Verification boundary

`docs/qa/fabric-kea/` records the native 2.6.3 service, real DORA exchange on an isolated Docker management network, project configuration, and browser probes. The QA bridge/subnet belongs to project `6273789a-1f92-48db-9b45-10402741c46a`; it is not a site switch network or hardware UAT. No option239 task, switch command, NOS installation or CMDB fact write was executed.

## Native publication increment (Fabric0.17.0)

The earlier “reserved” paragraph describes0.16. Native MAC/IP/Option239 publication and ONIE114 are now implemented through **Publish boot options to Kea** in an existing batch. A profile is optional; the built-in Keel Cumulus bootstrap does not call Flows. Choose Cumulus for a device already running that NOS, or ONIE for a device actually booting the installer environment. The ONIE choice publishes the configured image URL, not a generic running-NOS upgrade command. No remote reboot is initiated.

NVUE parameter URL is captured with each batch and downloaded on the device. The built-in bootstrap applies it as an NVUE patch; with no parameter file it performs onboarding only. The device callback reports actual IP/NOS separately from the reservation. Resources are reachable URL references; remote bytes are not silently declared immutable.

Custom-script import/Flows dispatch remain reserved. Official vendor reference scripts and license are present under `var/ztp-sources/nvidia-cumulus-5.16/`; their source manifest is committed under docs/qa/fabric-ztp-native. Do not run the official USB example as a network bootstrap without adapting its USB-specific input path. No official example is automatically selected for a project.

## ZTP discovery and managed confirmation (Fabric 0.18)

Rebuild the Kea container with `docker compose -f infra/dev/kea/compose.yaml up -d --build`. The image runs Kea and read-only tftpd-hpa on UDP/69. Existing private DHCP settings receive the native Kea lease hook when `python3 infra/dev/kea/init.py` runs. The API stages generated boot files under the ignored shared `var/ztp-tftp` directory. Keep the directory on the management service host.

The TFTP probe reads a sample file. The development API uses its Docker gateway to check this local service. Set `KEEL_ZTP_TFTP_PROBE_HOST` for another control-network route. The saved device-accessible Keel URL supplies the TFTP host advertised to equipment. The management network must be able to reach that host on TFTP and the configured HTTP(S) callback port.

Choose existing Cumulus or ONIE in the batch. ONIE needs a vendor installer and target version. The running OS reports its version after startup and consumes the generated initialization parameters. Run the per-device management check before confirming management. Its SSH banner verifies transport reachability. Credential authentication is part of subsequent Flows integration.
