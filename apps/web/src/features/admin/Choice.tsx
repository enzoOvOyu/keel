import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Check, ChevronsUpDown } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@keel/ui/components/popover";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@keel/ui/components/command";
import { ErrorNotice } from "./common";
type Kind =
  | "users"
  | "tenants"
  | "my-tenants"
  | "roles"
  | "oidc"
  | "projects"
  | "deployments"
  | "project-users"
  | "project-owners"
  | "project-roles";
export function Choice({
  kind,
  value,
  label,
  onChange,
  tenant,
  project,
  id,
  disabled = false,
  open: controlledOpen,
  onOpenChange,
  prompt,
  emptyLabel,
}: {
  kind: Kind;
  value: string;
  label?: string;
  tenant?: string;
  project?: string;
  id?: string;
  disabled?: boolean;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  prompt?: string;
  emptyLabel?: string;
  onChange: (id: string, label: string) => void;
}) {
  const { t } = useTranslation();
  const [localOpen, setLocalOpen] = useState(false);
  const open = controlledOpen ?? localOpen;
  const [q, setQ] = useState("");
  const setOpen = (next: boolean) => {
    if (onOpenChange) {
      if (!next) setQ("");
      onOpenChange(next);
    } else {
      setLocalOpen(next);
    }
  };
  const query = useInfiniteQuery({
    queryKey: ["admin", "choices", kind, tenant, project, q],
    initialPageParam: undefined as string | undefined,
    enabled: open,
    queryFn: async ({ pageParam }) => {
      const params = { query: { q, cursor: pageParam, limit: 50 } };
      if (kind === "projects") {
        const d = unwrap(await api.GET("/projects", { params }));
        return {
          ...d,
          items: d.items.map((x) => ({ id: x.project_id, name: x.name })),
        };
      }
      if (kind === "deployments") {
        const d = unwrap(
          await api.GET("/projects/{project_id}/deployments", {
            params: { ...params, path: { project_id: project! } },
          }),
        );
        return {
          ...d,
          items: d.items.map((x) => ({ id: x.deployment_id, name: x.name })),
        };
      }
      if (kind === "project-users" || kind === "project-owners") {
        const d =
          kind === "project-owners"
            ? unwrap(await api.GET("/projects/owner-candidates", { params }))
            : unwrap(
                await api.GET("/projects/{project_id}/member-candidates", {
                  params: { ...params, path: { project_id: project! } },
                }),
              );
        return {
          ...d,
          items: d.items
            .filter((x) => kind !== "project-owners" || x.status === "active")
            .map((x) => ({
              id: x.user_id,
              name: x.display_name + " · " + x.username,
            })),
        };
      }
      if (kind === "project-roles") {
        const d = unwrap(
          await api.GET("/projects/{project_id}/roles", {
            headers: { "X-Project-ID": project! },
            params: { ...params, path: { project_id: project! } },
          }),
        );
        return {
          ...d,
          items: d.items.map((x) => ({ id: x.role_id, name: x.name })),
        };
      }
      if (kind === "users") {
        const d = unwrap(await api.GET("/admin/users", { params }));
        return {
          ...d,
          items: d.items.map((x) => ({
            id: x.user_id,
            name: x.display_name + " · " + x.username,
          })),
        };
      }
      if (kind === "tenants" || kind === "my-tenants") {
        const d = unwrap(
          await api.GET(
            kind === "tenants" ? "/admin/tenants" : "/auth/tenants",
            { params },
          ),
        );
        return {
          ...d,
          items: d.items.map((x) => ({ id: x.tenant_id, name: x.name })),
        };
      }
      if (kind === "roles") {
        const d = tenant
          ? unwrap(
              await api.GET("/tenants/{tenant_id}/roles", {
                params: { ...params, path: { tenant_id: tenant } },
              }),
            )
          : unwrap(await api.GET("/admin/roles", { params }));
        return {
          ...d,
          items: d.items
            .filter((x) => x.scope === (tenant ? "tenant" : "platform"))
            .map((x) => ({ id: x.role_id, name: x.name })),
        };
      }
      const d = unwrap(await api.GET("/admin/auth/providers", { params }));
      return {
        ...d,
        items: d.items.map((x) => ({
          id: x.provider_id,
          name: x.display_name,
        })),
      };
    },
    getNextPageParam: (last) =>
      last.has_more ? last.next_cursor || undefined : undefined,
  });
  const items = query.data?.pages.flatMap((p) => p.items) || [];
  const selected = items.find((x) => x.id === value);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={disabled}
          className="w-full justify-between font-normal"
        >
          <span className="truncate">
            {selected?.name || label || t("p1.choose")}
          </span>
          <ChevronsUpDown className="ml-2 size-3.5 shrink-0 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-[min(380px,calc(100vw-32px))] p-0"
      >
        {prompt && (
          <p role="status" className="border-b px-3 py-2 text-sm">
            {prompt}
          </p>
        )}
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t("p1.search")}
            value={q}
            onValueChange={setQ}
          />
          <CommandList>
            <ErrorNotice error={query.error} />
            {query.isPending ? (
              <p className="p-4 text-sm text-muted-foreground">
                {t("p1.loading")}
              </p>
            ) : (
              <CommandEmpty>
                {!q && query.isSuccess && emptyLabel
                  ? emptyLabel
                  : t("p1.noResults")}
              </CommandEmpty>
            )}
            {items.map((x) => (
              <CommandItem
                key={x.id}
                value={x.id}
                onSelect={() => {
                  onChange(x.id, x.name);
                  setOpen(false);
                }}
              >
                <Check
                  className={x.id === value ? "opacity-100" : "opacity-0"}
                />
                <span className="truncate">{x.name}</span>
              </CommandItem>
            ))}
            {query.hasNextPage && (
              <Button
                variant="ghost"
                size="sm"
                className="w-full"
                disabled={query.isFetchingNextPage}
                onClick={() => void query.fetchNextPage()}
              >
                {t("p1.next")}
              </Button>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
