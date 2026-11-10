import i18n from "i18next";
const words: Record<string, [string, string]> = {
  contextMismatch: [
    "此地址域属于另一项目，请切换工程上下文或返回当前项目的地址域。",
    "This address domain belongs to another project. Switch context or return to this project’s address domains.",
  ],
  title: ["地址空间", "Address space"],
  help: [
    "按地址域组织 IPv4 / IPv6 前缀。地址域隔离地址唯一性；VRF 名称仅为引用，不在此生成网络配置。",
    "Organize IPv4 / IPv6 prefixes by address domain. Address domains isolate uniqueness; VRF names are references, not network configuration.",
  ],
  newDomain: ["新建地址域", "New address domain"],
  newPrefix: ["登记前缀", "Register prefix"],
  name: ["地址域名称", "Address domain name"],
  scope: ["作用域", "Scope"],
  project: ["当前项目", "Current project"],
  deployment: ["当前部署", "Current deployment"],
  tenant: ["租户范围", "Tenant scope"],
  vrf: ["VRF 引用（可选）", "VRF reference (optional)"],
  vrfColumn: ["VRF 引用", "VRF reference"],
  description: ["说明", "Description"],
  inspect: ["查看前缀", "View prefixes"],
  prefix: ["网络前缀（CIDR）", "Network prefix (CIDR)"],
  prefixColumn: ["网络前缀", "Network prefix"],
  gateway: ["网关（可选）", "Gateway (optional)"],
  gatewayColumn: ["网关", "Gateway"],
  family: ["地址族", "Address family"],
  effective: ["生效时间", "Effective time"],
  advanced: ["指定生效时间", "Specify effective time"],
  unknown: ["未登记", "Not registered"],
  emptyDomains: [
    "当前范围没有地址域。先建立地址域，再登记其网络前缀。",
    "No address domains in this scope. Create a domain, then register its prefixes.",
  ],
  emptyPrefixes: [
    "该地址域尚未登记前缀。",
    "No prefixes are registered in this address domain.",
  ],
  select: [
    "选择地址域查看前缀",
    "Select an address domain to inspect prefixes",
  ],
  noRead: [
    "当前账号没有地址空间读取权限。请使用已获 IPAM 授权的项目角色。",
    "Your account has no address-space read permission. Use an explicitly authorized IPAM project role.",
  ],
  noWrite: ["当前为只读权限。", "Read-only access."],
  domainHelp: [
    "作用域由当前工程上下文和服务端权限共同确认。地址域创建后身份及范围保持稳定。",
    "Scope is checked against engineering context and server-side permissions. Domain identity and scope remain stable after creation.",
  ],
  prefixHelp: [
    "主机位自动归一到网络地址；网关必须属于该前缀。父子前缀可以共存，不代表地址已分配或网络已配置。",
    "Host bits are normalized to the network address. The gateway must belong to the prefix. Parent and child prefixes may coexist; registration does not allocate addresses or configure the network.",
  ],
  saved: ["地址空间已保存", "Address space saved"],
  future: ["尚未生效", "Not yet effective"],
  prefixes: ["网络前缀", "Network prefixes"],
  needProject: ["请先选择项目。", "Select a project first."],
  clear: ["返回地址域", "Back to address domains"],
  save: ["保存", "Save"],
};
const errors: Record<string, [string, string]> = {
  IPAM_PREFIX_INVALID: [
    "请输入有效的 IPv4 或 IPv6 CIDR 前缀。",
    "Enter a valid IPv4 or IPv6 CIDR prefix.",
  ],
  IPAM_GATEWAY_OUTSIDE_PREFIX: [
    "网关必须与前缀同地址族，且位于前缀范围内。",
    "Gateway must have the same address family and belong to the prefix.",
  ],
  IPAM_PREFIX_EXISTS: [
    "此规范化前缀已在当前地址域登记，请查看已有记录。",
    "This canonical prefix already exists in the selected address domain.",
  ],
};
for (const [i, lng] of ["zh-CN", "en-US"].entries())
  i18n.addResourceBundle(
    lng,
    "translation",
    {
      ipam: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[i]]),
      ),
    },
    true,
    true,
  );
