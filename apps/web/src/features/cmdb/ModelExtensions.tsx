import { useState, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { Field, ErrorNotice } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
export function ModelExtensions({
  schemaId,
  value,
  onSchema,
  onValue,
}: {
  schemaId: string;
  value: string;
  onSchema: (s: string) => void;
  onValue: (s: string) => void;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const scope = useCatalogScope();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [version, setVersion] = useState("");
  const [source, setSource] = useState("");
  const [definition, setDefinition] = useState(
    '{"type":"object","additionalProperties":false,"properties":{}}',
  );
  const schemas = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "extension-schemas"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/model-extension-schemas", {
          params: { query: { cursor: pageParam, limit: 50 } },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const attempt = useRef<{ body: string; key: string } | null>(null);
  const create = useMutation({
    mutationFn: async () => {
      let parsed: Record<string, unknown>;
      try {
        parsed = JSON.parse(definition);
      } catch {
        throw new APIError("EXTENSION_SCHEMA_INVALID");
      }
      const signature = JSON.stringify([name, version, source, parsed]);
      if (attempt.current?.body !== signature)
        attempt.current = { body: signature, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/cmdb/model-extension-schemas", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": attempt.current!.key,
            },
          },
          body: {
            name,
            version,
            source_ref: source,
            catalog_scope: "tenant",
            definition: parsed,
          },
        }),
      );
    },
    onSuccess: async (v) => {
      await schemas.refetch();
      onSchema(v.data.schema_id);
      setOpen(false);
    },
  });
  return (
    <section className="space-y-3 border-t pt-5">
      <div className="flex flex-wrap justify-between gap-2">
        <h3 className="font-semibold">
          {en ? "Versioned specification extensions" : "版本化扩展规格"}
        </h3>
        <Button type="button" variant="outline" onClick={() => setOpen(true)}>
          {en ? "Register custom schema" : "注册自定义规格模板"}
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">
        {en
          ? "Add low-frequency model data under an immutable JSON Schema. Core identity, observed facts and project configuration stay in their domains."
          : "通过不可变 JSON Schema 逐步扩展低频型号数据；核心身份、实测事实和项目配置仍由对应领域管理。"}
      </p>
      <ErrorNotice error={schemas.error} />
      <Select
        value={schemaId || "none"}
        onValueChange={(v) => onSchema(v === "none" ? "" : v)}
      >
        <SelectTrigger aria-label={en ? "Extension schema" : "扩展 Schema"}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="none">
            {en ? "No extension" : "不使用扩展"}
          </SelectItem>
          {schemaId &&
            !schemas.data?.pages.some((p) =>
              p.items.some((i) => i.schema_id === schemaId),
            ) && (
              <SelectItem value={schemaId}>
                {en ? "Retained exact schema" : "保留的精确 Schema"}
              </SelectItem>
            )}
          {schemas.data?.pages
            .flatMap((p) => p.items)
            .map((s) => (
              <SelectItem key={s.schema_id} value={s.schema_id}>
                {s.name} · {s.version} · {s.catalog_scope}
              </SelectItem>
            ))}
        </SelectContent>
      </Select>
      {schemas.hasNextPage && (
        <Button
          type="button"
          variant="ghost"
          onClick={() => void schemas.fetchNextPage()}
        >
          {en ? "Load more" : "加载更多"}
        </Button>
      )}
      {schemaId && (
        <Field label={en ? "Extension values (JSON)" : "扩展数据（JSON）"}>
          <Textarea
            value={value}
            onChange={(e) => onValue(e.target.value)}
            className="min-h-32 font-mono"
          />
        </Field>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {en
                ? "Register custom specification schema"
                : "注册自定义规格模板"}
            </DialogTitle>
            <DialogDescription>
              {en
                ? "A schema version is immutable. New fields use a new version. It cannot replace typed core facts."
                : "Schema 版本不可修改；新增字段注册新版本，不能替代核心类型化事实。"}
            </DialogDescription>
          </DialogHeader>
          <Field label={en ? "Name" : "名称"}>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field label={en ? "Version" : "版本"}>
            <Input
              value={version}
              onChange={(e) => setVersion(e.target.value)}
            />
          </Field>
          <Field label={en ? "Source reference" : "来源引用"}>
            <Input value={source} onChange={(e) => setSource(e.target.value)} />
          </Field>
          <Field label="JSON Schema">
            <Textarea
              className="min-h-40 font-mono"
              value={definition}
              onChange={(e) => setDefinition(e.target.value)}
            />
          </Field>
          <ErrorNotice error={create.error} />
          <Button
            type="button"
            disabled={
              !name.trim() ||
              !version.trim() ||
              !source.trim() ||
              create.isPending
            }
            onClick={() => create.mutate()}
          >
            {en ? "Register immutable version" : "注册不可变版本"}
          </Button>
        </DialogContent>
      </Dialog>
    </section>
  );
}
