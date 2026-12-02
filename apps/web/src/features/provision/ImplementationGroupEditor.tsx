import { useMemo, useRef, useState } from "react";
import { useIsMutating } from "@tanstack/react-query";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import {
  GitBranch,
  Search,
  ArrowLeft,
  ArrowRight,
  UsersRound,
  Undo2,
  Save,
} from "lucide-react";
import { useSearchParams } from "@/routing";
import { ErrorNotice } from "../admin/common";
import type { S, Scope, Target, Words } from "./ExecutionShared";
import { debianArch } from "./UbuntuBaselineSelector";
import { GroupParameters } from "./ImplementationGroupParameters";
import {
  addressPreviewKey,
  NetworkParameters,
} from "./ImplementationNetworkParameters";
import {
  PageControls,
  SegmentNav,
  type Stage,
  roleIcon,
  stageInfo,
  stages,
} from "./WorkbenchControls";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];
const kinds: ReadonlySet<string> = new Set([
  "gpuServer",
  "computeTray",
  "cpuServer",
  "managementServer",
  "storageServer",
  "server",
]);
function groupedTargets(
  targets: Source[],
  roleLabel: (s: string) => string,
): Group[] {
  const groups = new Map<string, Group>();
  for (const t of targets) {
    if (!kinds.has(t.kind)) continue;
    const arch = debianArch(t.architecture) ?? t.architecture;
    const key = JSON.stringify([
      t.kind,
      t.role ?? "",
      arch ?? "",
      t.image_os ?? "",
    ]);
    const group = groups.get(key) ?? {
      name: roleLabel(t.kind),
      kind: t.kind as Group["kind"],
      target_ids: [],
      packages: [],
      services: [],
      addresses: [],
    };
    group.target_ids.push(t.target_id);
    groups.set(key, group);
  }
  const duplicates = new Map<string, number>();
  for (const g of groups.values())
    duplicates.set(g.name, (duplicates.get(g.name) ?? 0) + 1);
  const input = new Map(targets.map((t) => [t.target_id, t]));
  for (const g of groups.values()) {
    if ((duplicates.get(g.name) ?? 0) > 1) {
      const source = input.get(g.target_ids[0])!;
      g.name = [g.name, source.role, source.architecture, source.image_os]
        .filter(Boolean)
        .join(" · ");
    }
  }
  return [...groups.values()];
}
function keepMembers(group: Group, ids: string[]): Group {
  const keep = new Set(ids);
  return {
    ...group,
    target_ids: ids,
    address_reviews: undefined,
    addresses: group.addresses.filter((a) => keep.has(a.target_id)),
    overrides: group.overrides?.filter((o) => keep.has(o.target_id)),
    port_bindings: group.port_bindings?.filter((o) => keep.has(o.target_id)),
  };
}
export function GroupEditor({
  initial,
  historical,
  targets,
  sources,
  batch,
  cacheKey,
  scope,
  roleLabel,
  w,
  busy,
  error,
  save,
}: {
  initial: Group[];
  historical: boolean;
  targets: Target[];
  sources: Source[];
  batch: S["ProvisionBatch"];
  cacheKey: unknown[];
  scope: Scope;
  roleLabel: (s: string) => string;
  w: Words;
  busy: boolean;
  error: unknown;
  save: (groups: Group[], action: "draft" | "confirm") => void;
}) {
  const [params, setParams] = useSearchParams();
  const editorRef = useRef<HTMLElement>(null);
  const seed = useMemo(
    () => (initial.length ? initial : groupedTargets(sources, roleLabel)),
    [initial, sources, roleLabel],
  );
  const [groups, setGroups] = useState(seed);
  const releasedTargets = useMemo(
    () =>
      new Set(
        sources
          .filter((t) => t.networks.some((n) => n.published_cidrs.length > 0))
          .map((t) => t.target_id),
      ),
    [sources],
  );
  const remaining = useMemo(() => {
    const used = new Set(groups.flatMap((g) => g.target_ids));
    return sources.filter((t) => kinds.has(t.kind) && !used.has(t.target_id));
  }, [groups, sources]);
  const [dirty, setDirty] = useState(false);
  const [showMembers, setShowMembers] = useState(false);
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const [checked, setChecked] = useState<string[]>([]);
  const [splitName, setSplitName] = useState("");
  const byTarget = useMemo(
    () => new Map(targets.map((t) => [t.target_id, t])),
    [targets],
  );
  const byInput = useMemo(
    () => new Map(sources.map((t) => [t.target_id, t])),
    [sources],
  );
  const queryTarget =
    params.get("target_id") ||
    targets.find(
      (t) =>
        t.asset_id === params.get("q") || t.asset_id === params.get("asset"),
    )?.target_id;
  const requested = params.get("group");
  const index = Math.max(
    0,
    groups.findIndex((g) =>
      requested
        ? g.name === requested
        : g.target_ids.includes(queryTarget ?? ""),
    ),
  );
  const group = groups[index];
  const rawStage = params.get("stage") as Stage;
  const stage = stages.includes(rawStage) ? rawStage : "os";
  const stepIndex = stages.indexOf(stage);
  const previousStage = stages[stepIndex - 1];
  const nextStage = stages[stepIndex + 1];
  const reviewingAddress =
    useIsMutating({
      mutationKey: addressPreviewKey(cacheKey, group?.name),
      predicate: (m) =>
        (m.state.variables as { p: number } | undefined)?.p === 0,
    }) > 0;
  const stepPending = busy || reviewingAddress;
  const overrideId = params.get("override");
  const override = group?.overrides?.find((t) => t.target_id === overrideId);
  const activeOverride =
    !!overrideId &&
    !!group?.target_ids.includes(overrideId) &&
    stage !== "network";
  const selectedMembers = useMemo(
    () =>
      group?.target_ids
        .map((id) => byInput.get(id))
        .filter((t): t is Source => !!t) ?? [],
    [group, byInput],
  );
  const writable =
    !historical && scope.permissions.includes("provision.plan.write");
  const select = (values: Record<string, string | null>) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        for (const [k, v] of Object.entries(values))
          if (v) next.set(k, v);
          else next.delete(k);
        return next;
      },
      { replace: true },
    );
  const update = (patch: Partial<Group>) => {
    setDirty(true);
    setGroups((gs) => gs.map((g, i) => (i === index ? { ...g, ...patch } : g)));
  };
  const moveTo = (destination: Stage) => {
    select({ stage: destination });
    editorRef.current
      ?.querySelector<HTMLButtonElement>(`nav button[value="${destination}"]`)
      ?.focus();
  };
  const patch = (p: Partial<Group>) => {
    if (!activeOverride) {
      update(p);
      return;
    }
    const old = group.overrides ?? [];
    update({
      overrides: [
        ...old.filter((o) => o.target_id !== overrideId),
        { ...override, ...p, target_id: overrideId! },
      ],
    });
  };
  const members =
    group?.target_ids.filter((id) => {
      const t = byTarget.get(id);
      const input = byInput.get(id);
      const q = search.trim().toLowerCase();
      return (
        !q ||
        [
          t?.display_name,
          t?.model_name,
          t?.asset_id,
          id,
          ...(input?.host_links ?? []).map((n) => n.unit),
        ].some((v) => v?.toLowerCase().includes(q))
      );
    }) ?? [];
  const split = () => {
    if (
      !group ||
      checked.length === 0 ||
      checked.length >= group.target_ids.length ||
      !splitName.trim() ||
      groups.some((g) => g.name === splitName.trim())
    )
      return;
    const moved = new Set(checked);
    const newGroup = { ...keepMembers(group, checked), name: splitName.trim() };
    setGroups((gs) => [
      ...gs.map((g, i) =>
        i === index
          ? keepMembers(
              g,
              g.target_ids.filter((id) => !moved.has(id)),
            )
          : g,
      ),
      newGroup,
    ]);
    setDirty(true);
    setShowMembers(false);
    select({ group: newGroup.name, override: null });
  };
  if (!group)
    return (
      <p className="py-8 text-sm text-muted-foreground">
        {w("本批次没有适用服务器。", "This batch has no eligible servers.")}
      </p>
    );
  const effective = activeOverride ? { ...group, ...override } : group;
  const memberText = (id: string) =>
    byTarget.get(id)?.display_name ?? byInput.get(id)?.label ?? id;
  return (
    <div className="space-y-3">
      <div className="grid min-w-0 gap-4 lg:grid-cols-[minmax(12rem,16rem)_minmax(0,1fr)]">
        <aside className="min-w-0 overflow-hidden rounded-xl border bg-card self-start">
          <h2 className="flex items-center gap-2 border-b px-4 py-3 text-sm font-semibold">
            <UsersRound className="size-4 text-primary" />
            {w("实施组", "Server groups")}
          </h2>
          <div className="flex overflow-auto p-1.5 lg:max-h-[62vh] lg:flex-col">
            {groups.map((g, i) => {
              const Icon = roleIcon(g.kind);
              return (
                <button
                  type="button"
                  key={g.name}
                  onClick={() => select({ group: g.name, override: null })}
                  aria-pressed={index === i}
                  className={
                    "flex shrink-0 items-center gap-3 rounded-md px-3 py-3 text-left text-sm transition-colors focus-visible:outline-ring " +
                    (index === i
                      ? "bg-primary/10 text-primary"
                      : "hover:bg-muted")
                  }
                >
                  <Icon className="size-4 shrink-0" />
                  <span className="min-w-0 flex-1 truncate font-medium">
                    {g.name}
                  </span>
                  <span className="font-mono text-xs tabular-nums">
                    {g.target_ids.length}
                  </span>
                </button>
              );
            })}
          </div>
          {remaining.length > 0 && writable && (
            <Button
              size="sm"
              variant="ghost"
              className="w-full border-t rounded-none"
              onClick={() => {
                const additions = groupedTargets(remaining, roleLabel);
                const names = new Set(groups.map((g) => g.name));
                additions.forEach((g) => {
                  const base = g.name;
                  let n = 2;
                  while (names.has(g.name)) g.name = base + " · " + n++;
                  names.add(g.name);
                });
                setGroups((gs) => [...gs, ...additions]);
                setDirty(true);
                select({ group: additions[0].name, override: null });
              }}
            >
              {w("纳入剩余服务器", "Include remaining servers")} ·{" "}
              {remaining.length}
            </Button>
          )}
        </aside>
        <section
          ref={editorRef}
          className="min-w-0 overflow-hidden rounded-xl border bg-card"
        >
          <header className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
            <div>
              <h2 className="text-lg font-semibold">{group.name}</h2>
              <p className="mt-0.5 text-xs text-muted-foreground">
                {group.target_ids.length} {w("台服务器", "servers")}{" "}
                {group.overrides?.length
                  ? " · " +
                    group.overrides.length +
                    " " +
                    w("个单机例外", "server overrides")
                  : ""}
              </p>
            </div>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setShowMembers(true);
                setChecked([]);
                setSplitName("");
                setSearch("");
                setPage(0);
              }}
            >
              <GitBranch />
              {w("成员与例外", "Members & overrides")}
            </Button>
          </header>
          <SegmentNav
            value={stage}
            select={(s) => select({ stage: s })}
            disabled={stepPending}
            w={w}
          />
          <fieldset
            disabled={(!writable && stage !== "network") || busy}
            className="min-w-0 space-y-4 p-4 sm:p-5"
          >
            {activeOverride && (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-muted px-3 py-2 text-sm">
                <span>
                  {w("单机例外", "Server override")} ·{" "}
                  <b>{memberText(overrideId!)}</b>
                </span>
                <div className="flex gap-1">
                  {override && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        update({
                          overrides: group.overrides?.filter(
                            (o) => o.target_id !== overrideId,
                          ),
                        })
                      }
                    >
                      <Undo2 />
                      {w("恢复组设置", "Restore group values")}
                    </Button>
                  )}
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => select({ override: null })}
                  >
                    {w("返回组设置", "Group settings")}
                  </Button>
                </div>
              </div>
            )}
            {stage === "network" ? (
              <NetworkParameters
                key={group.name}
                group={group}
                groups={groups}
                sources={selectedMembers}
                releasedTargets={releasedTargets}
                readOnly={historical}
                targets={targets}
                scope={scope}
                batch={batch}
                cacheKey={cacheKey}
                patch={update}
                w={w}
              />
            ) : (
              <GroupParameters
                batch={batch.batch_id}
                cacheKey={cacheKey}
                key={
                  group.name +
                  "/" +
                  stage +
                  "/" +
                  (activeOverride ? overrideId : "")
                }
                stage={stage}
                group={effective}
                sources={
                  activeOverride
                    ? selectedMembers.filter((t) => t.target_id === overrideId)
                    : selectedMembers
                }
                targets={targets}
                patch={patch}
                w={w}
              />
            )}
          </fieldset>
          <footer className="flex flex-wrap items-center justify-between gap-3 border-t bg-muted/20 px-5 py-3">
            <span className="text-xs text-muted-foreground" role="status">
              {!writable
                ? w("只读", "Read only")
                : busy
                  ? w("正在保存…", "Saving…")
                  : reviewingAddress
                    ? w("正在计算地址分配…", "Calculating address allocation…")
                    : dirty
                      ? w("有未保存的修改", "Unsaved changes")
                      : initial.length
                        ? w("已保存", "Saved")
                        : w("尚未保存", "Not saved")}
              {!nextStage && writable && groups.length > 1 && (
                <>
                  {" "}
                  ·{" "}
                  {w(
                    `本次确认全部 ${groups.length} 个实施组`,
                    `Confirming all ${groups.length} server groups`,
                  )}
                </>
              )}
            </span>
            <div className="flex flex-wrap items-center gap-2">
              {writable && (
                <Button
                  type="button"
                  variant="outline"
                  disabled={stepPending}
                  onClick={() => save(groups, "draft")}
                >
                  <Save />
                  {w("保存草稿", "Save draft")}
                </Button>
              )}
              {previousStage && (
                <Button
                  type="button"
                  variant="ghost"
                  disabled={stepPending}
                  onClick={() => moveTo(previousStage)}
                >
                  <ArrowLeft />
                  {w("上一步", "Back")}
                </Button>
              )}
              {(nextStage || writable) && (
                <Button
                  type="button"
                  disabled={stepPending}
                  onClick={() =>
                    nextStage ? moveTo(nextStage) : save(groups, "confirm")
                  }
                >
                  {nextStage
                    ? w(
                        `下一步 · ${stageInfo[nextStage].label[0]}`,
                        `Next · ${stageInfo[nextStage].label[1]}`,
                      )
                    : w("确认方案并生成命令", "Confirm & generate commands")}
                  <ArrowRight />
                </Button>
              )}
            </div>
          </footer>
        </section>
      </div>
      <ErrorNotice error={error} />
      <Dialog open={showMembers} onOpenChange={setShowMembers}>
        <DialogContent className="max-h-[85vh] overflow-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {group.name} · {w("成员与例外", "Members & overrides")}
            </DialogTitle>
          </DialogHeader>
          <label className="flex items-center gap-2">
            <Search className="size-4 text-muted-foreground" />
            <Input
              type="search"
              placeholder={w(
                "搜索服务器、型号、CI 或 SU",
                "Search server, model, CI or SU",
              )}
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(0);
              }}
            />
          </label>
          {writable && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={
                  members.length > 0 &&
                  members.every((id) => checked.includes(id))
                }
                onChange={(e) =>
                  setChecked(
                    e.target.checked
                      ? [...new Set([...checked, ...members])]
                      : checked.filter((id) => !members.includes(id)),
                  )
                }
              />
              {w("选择全部筛选结果", "Select all filtered servers")} (
              {members.length})
            </label>
          )}
          <div className="divide-y">
            {members.slice(page * 12, page * 12 + 12).map((id) => (
              <div key={id} className="flex items-center gap-3 py-2 text-sm">
                {writable && (
                  <input
                    aria-label={memberText(id)}
                    type="checkbox"
                    checked={checked.includes(id)}
                    onChange={(e) =>
                      setChecked(
                        e.target.checked
                          ? [...checked, id]
                          : checked.filter((t) => t !== id),
                      )
                    }
                  />
                )}
                <span className="min-w-0 flex-1 truncate">
                  {memberText(id)}
                  <small className="ml-2 text-muted-foreground">
                    {byTarget.get(id)?.model_name}
                  </small>
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setShowMembers(false);
                    select({
                      override: id,
                      stage: stage === "network" ? "os" : stage,
                    });
                  }}
                >
                  {w("单机参数", "Server settings")}
                  <ArrowRight />
                </Button>
              </div>
            ))}
          </div>
          <PageControls
            page={page}
            total={members.length}
            size={12}
            change={setPage}
            w={w}
          />
          {writable && (
            <div className="flex items-center gap-2 border-t pt-3">
              <Input
                aria-label={w("新组名称", "New group name")}
                placeholder={w("新组名称", "New group name")}
                value={splitName}
                onChange={(e) => setSplitName(e.target.value)}
              />
              <Button
                variant="outline"
                disabled={
                  !checked.length ||
                  checked.length >= group.target_ids.length ||
                  !splitName.trim() ||
                  groups.some((g) => g.name === splitName.trim())
                }
                onClick={split}
              >
                {w("拆分为新组", "Split into group")} ({checked.length})
              </Button>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
