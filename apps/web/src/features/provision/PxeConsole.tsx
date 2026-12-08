import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { Disc3, Layers3, Server } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Link, useSearchParams } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { Skeleton } from "@keel/ui/components/skeleton";
import { cn } from "@keel/ui/lib/utils";
import { useState } from "react";
import type { S } from "./ExecutionShared";

export type PxeTab = "targets" | "batches" | "images";

export function PxeConsole({
  tab,
  children,
}: {
  tab: PxeTab;
  children: ReactNode;
}) {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [params] = useSearchParams();
  const tabs = [
    {
      id: "batches",
      label: zh ? "装机批次" : "Installation batches",
      icon: Layers3,
    },
    {
      id: "targets",
      label: zh ? "装机输入" : "Installation inputs",
      icon: Server,
    },
    {
      id: "images",
      label: zh ? "镜像与装机配置" : "Images & profiles",
      icon: Disc3,
    },
  ] as const;
  return (
    <main className="mx-auto max-w-[100rem] space-y-4">
      <header className="border-b">
        <h1 className="mb-4 text-2xl font-semibold tracking-tight">
          {zh ? "PXE 装机工作台" : "PXE installation workspace"}
        </h1>
        <nav
          className="flex gap-4 overflow-x-auto"
          aria-label={zh ? "装机工作区" : "Installation workspace"}
        >
          {tabs.map((item) => {
            const q = new URLSearchParams({ view: item.id });
            for (const key of [
              "deployment_id",
              "batch_id",
              "q",
              "state",
              "page",
            ]) {
              const value = params.get(key);
              if (value) q.set(key, value);
            }
            return (
              <Link
                key={item.id}
                to={"/provision/pxe?" + q}
                aria-current={tab === item.id ? "page" : undefined}
                className={cn(
                  "flex shrink-0 items-center gap-2 border-b-2 px-1 pb-3 text-sm font-medium",
                  tab === item.id
                    ? "border-primary text-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                <item.icon className="size-4" />
                {item.label}
              </Link>
            );
          })}
        </nav>
      </header>
      {children}
    </main>
  );
}

export function ImageLibrary({
  cacheKey,
  canEdit,
}: {
  cacheKey: unknown[];
  canEdit: boolean;
}) {
  const { i18n } = useTranslation(),
    zh = i18n.language.startsWith("zh");
  const [params] = useSearchParams();
  const [selected, setSelected] = useState<string>();
  const load = useQuery({
    queryKey: [...cacheKey, "workspace", undefined],
    queryFn: ({ signal }) =>
      api.GET("/provision/workspace", { signal }).then(unwrap),
  });
  if (load.error)
    return <ErrorNotice error={load.error} retry={() => load.refetch()} />;
  if (!load.data) return <Skeleton className="h-40" />;
  const images = new Map<string, S["ProvisionProfileOption"][]>();
  for (const p of load.data.profiles) {
    const key = p.image_digest ?? p.revision_id;
    const group = images.get(key) ?? [];
    group.push(p);
    images.set(key, group);
  }
  const active =
    selected && images.has(selected) ? selected : images.keys().next().value;
  const profiles = active ? images.get(active) : undefined;
  if (!profiles?.length)
    return (
      <section className="rounded-lg border p-6">
        <h2 className="font-semibold">
          {zh
            ? "当前项目尚未登记可用镜像"
            : "No images registered for this project"}
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {zh
            ? "请在部署装机目录中关联本项目、镜像和适用型号。"
            : "Associate this project, image and compatible models in the deployment catalog."}
        </p>
      </section>
    );
  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(13rem,1fr)_3fr]">
      <aside className="space-y-1 border-r pr-3">
        {Array.from(images, ([key, [p]]) => (
          <Button
            className="w-full justify-start"
            variant={active === key ? "secondary" : "ghost"}
            key={key}
            onClick={() => setSelected(key)}
          >
            <Disc3 />
            {p.image_name ?? p.name}
          </Button>
        ))}
      </aside>
      <section className="min-w-0 space-y-4">
        <header>
          <h2 className="text-lg font-semibold">
            {profiles[0].image_name ?? profiles[0].name}
          </h2>
          {profiles[0].image_digest && (
            <p className="break-all font-mono text-xs text-muted-foreground">
              SHA-256 · {profiles[0].image_digest}
            </p>
          )}
        </header>
        {profiles.map((p) => (
          <article key={p.revision_id} className="border-t py-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h3 className="font-semibold">{p.name}</h3>
              {canEdit && (
                <Button size="sm" variant="outline" asChild>
                  <Link
                    to={
                      "/provision/pxe?" +
                      new URLSearchParams({
                        view: "targets",
                        input: "1",
                        profile: p.revision_id,
                        ...(params.get("deployment_id")
                          ? { deployment_id: params.get("deployment_id")! }
                          : {}),
                      })
                    }
                  >
                    {zh ? "用于装机输入" : "Use for installation"}
                  </Link>
                </Button>
              )}
            </div>
            <dl className="mt-3 grid gap-3 text-sm sm:grid-cols-3">
              {[
                [zh ? "架构" : "Architecture", p.architecture],
                [zh ? "引导方式" : "Boot method", p.boot_method],
                [zh ? "启动网络" : "Boot network", p.boot_network],
                [zh ? "目标盘" : "Target disk", p.target_disk],
                [
                  zh ? "适用型号版本" : "Compatible model revisions",
                  p.model_revision_ids.length,
                ],
                [
                  zh ? "软件基线" : "Software baseline",
                  Object.entries(p.baseline ?? {})
                    .map(([k, v]) => k + " " + v)
                    .join(" · "),
                ],
              ].map(([label, value]) => (
                <div key={label}>
                  <dt className="text-muted-foreground">{label}</dt>
                  <dd className="break-words">{value || "—"}</dd>
                </div>
              ))}
            </dl>
          </article>
        ))}
      </section>
    </div>
  );
}
