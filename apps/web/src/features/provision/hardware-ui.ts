import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";

export type HardwareScope = {
  project: string;
  deployment?: string;
  permissions: readonly string[];
  key: readonly (string | undefined)[];
};

type Schema = components["schemas"];
export type HardwarePlan = Schema["ProvisionHardwarePlan"];
export type HardwareOperation = Schema["ProvisionHardwareOperation"];
export type FirmwarePackage = Schema["ProvisionFirmwarePackage"];
export type OobDevice = Schema["ProvisionOobDevice"];

export const provisionHardwarePath = (s: HardwareScope, suffix = "") =>
  "/projects/" +
  s.project +
  "/provision/hardware" +
  suffix +
  (s.deployment ? "?deployment_id=" + s.deployment : "");

export const hardwareRequestKey = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (value) =>
    value.toString(16).padStart(2, "0"),
  ).join("");

export const commandHeaders = (key?: string) => ({
  ...csrfHeaders(),
  "Idempotency-Key": key ?? hardwareRequestKey(),
});

export const createHardwarePlan = (body: HardwarePlan, key: string) =>
  api
    .POST("/provision/hardware-operations", {
      params: { header: commandHeaders(key) },
      body,
    })
    .then(unwrap);

export function useHardwareText() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}

const stateLabels: Record<string, [string, string]> = {
  unbound: ["未绑定", "Unbound"],
  identity_pending: ["待验证身份", "Identity pending"],
  bound: ["已绑定", "Bound"],
  not_checked: ["未检查", "Not checked"],
  reachable: ["最近检查可达", "Last check reachable"],
  unavailable: ["不可达", "Unavailable"],
  auth_failed: ["认证失败", "Authentication failed"],
  permission_denied: ["权限不足", "Permission denied"],
  unsupported: ["不支持", "Unsupported"],
  tls_error: ["证书错误", "TLS error"],
  simulator: ["SIM 设备", "SIM device"],
  hardware: ["现场设备", "Field device"],
  available: ["有设备读数", "Available"],
  supported: ["设备支持", "Supported"],
  pending_field_validation: ["待真机验收", "Pending hardware validation"],
  needs_discovery: ["待发现", "Needs discovery"],
  blocked: ["预检有待处理项", "Preflight needs attention"],
  awaiting_approval: ["待审批", "Awaiting approval"],
  approved: ["已审批", "Approved"],
  queued: ["排队中", "Queued"],
  running: ["运行中", "Running"],
  waiting_device: ["等待设备", "Waiting for device"],
  reboot_required: ["待重启", "Reboot required"],
  verifying: ["核查中", "Verifying"],
  succeeded: ["核查通过", "Verified"],
  partial: ["部分成功", "Partially successful"],
  failed: ["失败", "Failed"],
  cancelled: ["已取消", "Cancelled"],
  unknown: ["设备结果待确认", "Device outcome unknown"],
  retired: ["已停用", "Retired"],
  power: ["电源控制", "Power control"],
  boot: ["启动引导", "Boot override"],
  bios: ["BIOS 配置", "BIOS settings"],
  firmware: ["固件更新", "Firmware update"],
  credential_rotate: ["远端密码轮换", "Rotate remote password"],
};

export function hardwareLabel(
  value: string,
  text: (zh: string, en: string) => string,
) {
  const translation = stateLabels[value];
  return translation ? text(...translation) : value;
}
