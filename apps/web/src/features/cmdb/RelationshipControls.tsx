import { useState, useEffect } from "react";
import { Link } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery, useInfiniteQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { Search, ChevronDown, Loader2 } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Popover,
  PopoverTrigger,
  PopoverContent,
} from "@keel/ui/components/popover";
import {
  Command,
  CommandInput,
  CommandList,
  CommandItem,
  CommandEmpty,
} from "@keel/ui/components/command";
import { Field, ErrorNotice } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
import { useAsset } from "./api";
export function CIName({ id, asset = false }: { id: string; asset?: boolean }) {
  const scope = useCatalogScope();
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "ci-label", id],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}", { params: { path: { ciId: id } } }),
      ).data,
  });
  if (query.isPending) return <Skeleton className="h-4 w-32" />;
  if (query.isError)
    return (
      <Button
        variant="link"
        className="p-0 text-destructive"
        onClick={() => void query.refetch()}
      >
        {t("cmw.unknownIdentity")}
      </Button>
    );
  return asset ? (
    <Link
      className="block min-w-40 max-w-64 whitespace-normal font-medium hover:text-primary"
      to={"/cmdb/assets/" + id}
    >
      {query.data.display_name}
    </Link>
  ) : (
    <span className="block min-w-48 max-w-64 whitespace-normal break-words font-medium">
      {query.data.display_name}
    </span>
  );
}
export function AssetPicker({
  value,
  onChange,
  assetType,
  excludeTypes,
}: {
  value: string;
  onChange: (id: string) => void;
  assetType?: string;
  excludeTypes?: string[];
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [debounced, setDebounced] = useState("");
  const current = useAsset(value || undefined);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(search), 250);
    return () => clearTimeout(timer);
  }, [search]);
  const query = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "relationship-assets", debounced, assetType],
    initialPageParam: undefined as string | undefined,
    enabled: open && !!scope[1],
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              project_id: scope[1]!,
              q: debounced || undefined,
              asset_type: assetType,
              cursor: pageParam,
              limit: 25,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-label={t("cmw.choose")}
          aria-expanded={open}
          disabled={!scope[1]}
          className="w-full justify-between sm:w-80"
        >
          <span className="truncate">
            {current.data?.display_name ||
              (value
                ? current.isError
                  ? t("cmw.unknownIdentity")
                  : t("cmw.choose")
                : t("cmw.choose"))}
          </span>
          <ChevronDown className="size-4 shrink-0" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-[min(24rem,calc(100vw-2rem))] p-0"
      >
        <Command shouldFilter={false}>
          <CommandInput
            value={search}
            onValueChange={setSearch}
            placeholder={t("cmw.search")}
          />
          <CommandList>
            <ErrorNotice
              error={query.error}
              retry={() => void query.refetch()}
            />
            {query.isPending ? (
              <div className="p-3">
                <Skeleton className="h-16" />
              </div>
            ) : (
              <>
                <CommandEmpty>{t("cmw.noAssets")}</CommandEmpty>
                {query.data?.pages
                  .flatMap((p) => p.items)
                  .filter((asset) => !excludeTypes?.includes(asset.asset_type))
                  .map((asset) => (
                    <CommandItem
                      key={asset.ci_id}
                      value={asset.ci_id}
                      onSelect={() => {
                        onChange(asset.ci_id);
                        setOpen(false);
                      }}
                    >
                      <span className="min-w-0 truncate">
                        {asset.display_name}
                      </span>
                      <span className="ml-auto text-xs text-muted-foreground">
                        {t("cm." + asset.asset_type, {
                          defaultValue: asset.asset_type,
                        })}
                      </span>
                    </CommandItem>
                  ))}
              </>
            )}
          </CommandList>
          {query.hasNextPage && (
            <Button
              variant="ghost"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </Command>
      </PopoverContent>
    </Popover>
  );
}
export function RelationshipTime({
  valid,
  known,
  onSubmit,
  busy,
}: {
  valid: string;
  known: string;
  onSubmit: (valid: string, known: string) => void;
  busy: boolean;
}) {
  const { t } = useTranslation();
  const local = (value: string) => {
    if (!value || !Number.isFinite(Date.parse(value))) return "";
    const date = new Date(value);
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
      .toISOString()
      .slice(0, 16);
  };
  const form = useForm({
    defaultValues: { valid: local(valid), known: local(known) },
  });
  return (
    <form
      className="space-y-3 rounded-lg border bg-surface p-4"
      onSubmit={form.handleSubmit((v) =>
        onSubmit(
          v.valid ? new Date(v.valid).toISOString() : "",
          v.known ? new Date(v.known).toISOString() : "",
        ),
      )}
    >
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t("hw.validAt")}>
          <Input type="datetime-local" {...form.register("valid")} />
        </Field>
        <Field label={t("hw.knownAt")}>
          <Input type="datetime-local" {...form.register("known")} />
        </Field>
        <Button disabled={busy}>
          {busy ? <Loader2 className="animate-spin" /> : <Search />}
          {t("cmw.query")}
        </Button>
        {(valid || known) && (
          <Button
            type="button"
            variant="ghost"
            onClick={() => onSubmit("", "")}
          >
            {t("cmw.current")}
          </Button>
        )}
      </div>
      <p className="text-xs text-muted-foreground">{t("hw.timeHelp")}</p>
    </form>
  );
}
