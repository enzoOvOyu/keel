import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Field } from "../admin/common";
import type { FlowTask } from "./document";

type Spec = Record<string, unknown>;
// Resolve local plugin definitions without inventing fields absent from the runtime schema.
function fieldSpec(raw: Spec, schema: Spec, depth = 0): Spec {
  if (depth > 4) return raw;
  let result = { ...raw };
  if (typeof raw.$ref === "string" && raw.$ref.startsWith("#/")) {
    let target: unknown = schema;
    for (const part of raw.$ref.slice(2).split("/")) {
      const key = part.replace(/~1/g, "/").replace(/~0/g, "~");
      target = (target as Spec | undefined)?.[
        key === "definitions" ? "$defs" : key
      ];
    }
    if (target && typeof target === "object")
      result = { ...fieldSpec(target as Spec, schema, depth + 1), ...result };
  }
  for (const child of (raw.allOf || []) as Spec[])
    result = { ...fieldSpec(child, schema, depth + 1), ...result };
  return result;
}
function ComplexField({
  name,
  value,
  disabled,
  patch,
  help,
}: {
  name: string;
  value: unknown;
  disabled: boolean;
  patch: (value: unknown) => void;
  help: string;
}) {
  const { t } = useTranslation();
  const encoded = value === undefined ? "" : JSON.stringify(value, null, 2);
  const [draft, setDraft] = useState(encoded);
  const [error, setError] = useState("");
  useEffect(() => {
    setDraft(encoded);
    setError("");
  }, [encoded]);
  return (
    <div className="space-y-2">
      <Field label={name} help={help} error={!!error}>
        <Textarea
          className="min-h-28 font-mono text-xs"
          value={draft}
          disabled={disabled}
          onChange={(e) => {
            setDraft(e.target.value);
            setError("");
          }}
        />
      </Field>
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
      <div className="flex justify-end">
        <Button
          size="sm"
          variant="outline"
          disabled={disabled || draft === encoded}
          onClick={() => {
            try {
              patch(draft.trim() ? JSON.parse(draft) : undefined);
              setError("");
            } catch {
              setError(t("wb.configInvalidJson"));
            }
          }}
        >
          {t("wb.applyDraft")}
        </Button>
      </div>
    </div>
  );
}
export function TaskFields({
  task,
  schema,
  disabled,
  patch,
}: {
  task: FlowTask;
  schema: Spec;
  disabled: boolean;
  patch: (key: string, value: unknown) => void;
}) {
  const { t } = useTranslation();
  const [added, setAdded] = useState<string[]>([]);
  const properties = (schema.properties || {}) as Record<string, Spec>;
  const required = (schema.required || []) as string[];
  const excluded = new Set([
    "id",
    "type",
    "script",
    "commands",
    "tasks",
    "task",
    "then",
    "else",
    "errors",
    "finally",
    "branches",
    "cases",
    "assets",
  ]);
  const candidates = Object.entries(properties)
    .map(([key, raw]) => [key, fieldSpec(raw, schema)] as const)
    .filter(
      ([key, spec]) => !excluded.has(key) && !spec.$secret && !spec.readOnly,
    );
  const visible = candidates.filter(
    ([key]) =>
      key in task.value ||
      required.includes(key) ||
      added.includes(key) ||
      ["description", "timeout", "containerImage", "disabled"].includes(key),
  );
  const optional = candidates.filter(
    ([key]) => !visible.some(([name]) => name === key),
  );
  return (
    <div className="space-y-4">
      <p className="text-xs leading-5 text-muted-foreground">
        {t("wb.configDraftHint")}
      </p>
      {visible.map(([key, spec]) => {
        const value = task.value[key];
        const label =
          t(
            (
              {
                containerImage: "wb.image",
                description: "wb.description",
                timeout: "wb.timeout",
                taskRunner: "wb.runner",
              } as Record<string, string>
            )[key] || key,
            { defaultValue: key },
          ) + (required.includes(key) ? " *" : "");
        const help =
          String(spec.title || spec.description || t("wb.configAdvancedHint")) +
          (spec.default === undefined
            ? ""
            : ` · ${t("wb.configDefault")}: ${JSON.stringify(spec.default)}`);
        const values = spec.enum as unknown[] | undefined;
        const boolean = typeof value === "boolean" || spec.type === "boolean";
        if (values || boolean) {
          const options = values || [true, false];
          return (
            <Field key={key} label={label} help={help}>
              <Select
                disabled={disabled}
                value={value === undefined ? "__unset" : JSON.stringify(value)}
                onValueChange={(v) =>
                  patch(key, v === "__unset" ? undefined : JSON.parse(v))
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__unset">{t("wb.configUnset")}</SelectItem>
                  {options.map((v) => (
                    <SelectItem
                      key={JSON.stringify(v)}
                      value={JSON.stringify(v)}
                    >
                      {typeof v === "boolean"
                        ? t(v ? "wb.configTrue" : "wb.configFalse")
                        : String(v)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          );
        }
        if (
          (value !== null && typeof value === "object") ||
          ["object", "array"].includes(String(spec.type)) ||
          spec.$ref ||
          ((spec.oneOf || spec.anyOf) &&
            !((spec.oneOf || spec.anyOf) as Spec[]).some(
              (v) => v.type === "string",
            )) ||
          [
            "taskRunner",
            "env",
            "inputFiles",
            "outputFiles",
            "namespaceFiles",
          ].includes(key)
        )
          return (
            <ComplexField
              key={key}
              name={label}
              value={value}
              disabled={disabled}
              patch={(v) => patch(key, v)}
              help={help + " · " + t("wb.configJsonHint")}
            />
          );
        return (
          <Field key={key} label={label} help={help}>
            <Input
              disabled={disabled}
              value={String(value ?? "")}
              placeholder={String(spec.default ?? "")}
              onChange={(e) => {
                const text = e.target.value;
                patch(
                  key,
                  text === ""
                    ? undefined
                    : ["integer", "number"].includes(String(spec.type)) &&
                        /^-?\d+(\.\d+)?$/.test(text)
                      ? Number(text)
                      : text,
                );
              }}
            />
          </Field>
        );
      })}
      {!!optional.length && (
        <Field label={t("wb.configAdd")} help={t("wb.configAddHint")}>
          <Select
            disabled={disabled}
            value=""
            onValueChange={(key) => setAdded((old) => [...old, key])}
          >
            <SelectTrigger>
              <SelectValue placeholder={t("wb.configAdd")} />
            </SelectTrigger>
            <SelectContent>
              {optional.map(([key]) => (
                <SelectItem key={key} value={key}>
                  {key}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      )}
    </div>
  );
}
