import { useEffect } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { ErrorNotice } from "../admin/common";
import { selectStyle } from "./WorkbenchControls";
import type { S, Words } from "./ExecutionShared";

export type ManagementInputs = {
  managed: boolean;
  credential: string;
  username: string;
  usePool: boolean;
  domain: string;
  prefix: string;
  start: string;
};

export function PxeManagementInputs({
  value,
  update,
  project,
  w,
}: {
  value: ManagementInputs;
  update: (change: Partial<ManagementInputs>) => void;
  project: string;
  w: Words;
}) {
  const profiles = useQuery({
    queryKey: ["provision", project, "bootstrap-ssh-profiles"],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": project } },
        })
        .then(unwrap),
  });
  const onlyProfile =
    profiles.data?.profiles.length === 1
      ? profiles.data.profiles[0].credential_ref
      : undefined;
  useEffect(() => {
    if (value.managed && !value.credential && onlyProfile)
      update({ credential: onlyProfile });
  }, [onlyProfile, value.managed, value.credential, update]);
  const enroll = value.managed || !!value.credential;
  const domains = useInfiniteQuery({
    queryKey: ["provision", project, "bootstrap-address-domains"],
    enabled: enroll && value.usePool,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/ipam/address-domains", {
          signal,
          params: { query: { limit: 100, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const prefixes = useInfiniteQuery({
    queryKey: ["provision", project, "bootstrap-prefix", value.domain],
    enabled: enroll && value.usePool && !!value.domain,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/ipam/prefixes", {
          signal,
          params: {
            query: {
              address_domain_id: value.domain,
              limit: 100,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  return (
    <fieldset className="space-y-3 border-y py-4">
      <legend className="px-1 text-sm font-semibold">
        {w("安装后管理接入", "Installed host access")}
      </legend>
      <div className="flex flex-wrap gap-2" role="group">
        {([true, false] as const).map((managed) => (
          <Button
            key={String(managed)}
            type="button"
            size="sm"
            variant={value.managed === managed ? "secondary" : "ghost"}
            aria-pressed={value.managed === managed}
            onClick={() => {
              if (managed !== value.managed)
                update({ managed, credential: "", usePool: false });
            }}
          >
            {managed
              ? w("Ubuntu 自动交接", "Ubuntu first boot")
              : w("使用现场安装脚本", "Site installer")}
          </Button>
        ))}
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <label className="grid gap-1 text-sm">
          {w("项目 SSH 密钥", "Project SSH key")}
          <select
            className={selectStyle}
            value={value.credential}
            onChange={(e) => update({ credential: e.target.value })}
          >
            <option value="">
              {value.managed
                ? w("选择已登记密钥", "Select a registered key")
                : w("由现场脚本回报", "Site-reported inventory")}
            </option>
            {profiles.data?.profiles.map((p) => (
              <option key={p.credential_ref} value={p.credential_ref}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        {enroll && (
          <>
            <label className="grid gap-1 text-sm">
              {w("安装后的登录用户", "Installed login user")}
              <Input
                autoComplete="off"
                value={value.username}
                onChange={(e) => update({ username: e.target.value })}
              />
            </label>
            <label className="grid gap-1 text-sm">
              {w("带内管理地址", "In-band management address")}
              <select
                className={selectStyle}
                value={value.usePool ? "pool" : "plan"}
                onChange={(e) => update({ usePool: e.target.value === "pool" })}
              >
                <option value="plan">
                  {w(
                    "沿用规划地址，未指定时使用 DHCP",
                    "Use planned address or DHCP",
                  )}
                </option>
                <option value="pool">
                  {w(
                    "未分配的从项目 IPAM 分配",
                    "Allocate missing addresses from project IPAM",
                  )}
                </option>
              </select>
            </label>
            {value.usePool && (
              <>
                <label className="grid gap-1 text-sm">
                  {w("地址域", "Address domain")}
                  <select
                    className={selectStyle}
                    value={value.domain}
                    onChange={(e) =>
                      update({ domain: e.target.value, prefix: "" })
                    }
                  >
                    <option value="">{w("选择地址域", "Select domain")}</option>
                    {domains.data?.pages
                      .flatMap((p) => p.items)
                      .map((d) => (
                        <option
                          key={d.address_domain_id}
                          value={d.address_domain_id}
                        >
                          {d.name}
                        </option>
                      ))}
                  </select>
                  {domains.hasNextPage && (
                    <Button
                      type="button"
                      variant="link"
                      size="sm"
                      onClick={() => domains.fetchNextPage()}
                    >
                      {w("更多地址域", "More domains")}
                    </Button>
                  )}
                </label>
                <label className="grid gap-1 text-sm">
                  {w("网段 / CIDR", "Subnet / CIDR")}
                  <select
                    className={selectStyle}
                    value={value.prefix}
                    onChange={(e) => update({ prefix: e.target.value })}
                  >
                    <option value="">{w("选择前缀", "Select prefix")}</option>
                    {prefixes.data?.pages
                      .flatMap((p) => p.items)
                      .map((d) => (
                        <option key={d.prefix_id} value={d.prefix_id}>
                          {d.prefix}
                          {d.gateway_ip ? " · " + d.gateway_ip : ""}
                        </option>
                      ))}
                  </select>
                  {prefixes.hasNextPage && (
                    <Button
                      type="button"
                      variant="link"
                      size="sm"
                      onClick={() => prefixes.fetchNextPage()}
                    >
                      {w("更多前缀", "More prefixes")}
                    </Button>
                  )}
                </label>
                <label className="grid gap-1 text-sm">
                  {w("起始地址（可选）", "Starting address (optional)")}
                  <Input
                    value={value.start}
                    onChange={(e) => update({ start: e.target.value })}
                  />
                </label>
              </>
            )}
          </>
        )}
        <ErrorNotice
          error={profiles.error || domains.error || prefixes.error}
        />
      </div>
    </fieldset>
  );
}

export function pxeManagementPayload(
  value: ManagementInputs,
): Pick<
  S["ProvisionBatchCreate"],
  "installer_mode" | "ssh_access" | "management_pool"
> {
  if (!value.managed && !value.credential) return {};
  return {
    installer_mode: value.managed ? "managed_ubuntu" : "site_script",
    ssh_access: {
      credential_ref: value.credential,
      username: value.username.trim(),
    },
    ...(value.usePool
      ? {
          management_pool: {
            address_domain_id: value.domain,
            prefix_id: value.prefix,
            start_address: value.start.trim() || undefined,
          },
        }
      : {}),
  };
}
