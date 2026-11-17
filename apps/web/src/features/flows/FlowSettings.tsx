import { ComplexField } from "./TaskFields";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Field } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
import { flowDocument, type YAMLPath } from "./document";
import { buildInputDefinitions, type InputRow } from "./studioInputs";
type Entry = Record<string, unknown>;
const types = ["STRING", "INT", "FLOAT", "BOOLEAN", "JSON", "ARRAY", "FILE"];
function Choice({
  id,
  value,
  values,
  disabled,
  onChange,
}: {
  id?: string;
  value: string;
  values: string[];
  disabled: boolean;
  onChange: (v: string) => void;
}) {
  return (
    <Select value={value} disabled={disabled} onValueChange={onChange}>
      <SelectTrigger id={id}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {[...new Set([value, ...values])].map((v) => (
          <SelectItem key={v} value={v}>
            {v}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
export function FlowSettings({
  source,
  project,
  namespace,
  disabled,
  patch,
  onCode,
}: {
  source: string;
  project: string;
  namespace: string;
  disabled: boolean;
  patch: (path: YAMLPath, value: unknown) => void;
  onCode: () => void;
}) {
  const { t } = useTranslation();
  const root = flowDocument(source).doc.toJS() || {};
  const encodedInputs = JSON.stringify(root.inputs || []),
    encodedTriggers = JSON.stringify(root.triggers || []);
  const [inputs, setInputs] = useState<InputRow[]>([]),
    [triggers, setTriggers] = useState<Entry[]>([]);
  const [inputError, setInputError] = useState(false),
    [triggerError, setTriggerError] = useState(false);
  const schedule = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "plugin",
      "io.kestra.plugin.core.trigger.Schedule",
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/plugins/{plugin_type}", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { plugin_type: "io.kestra.plugin.core.trigger.Schedule" },
          },
        }),
      ),
    retry: false,
    staleTime: 300000,
  });
  useEffect(() => {
    const rows = JSON.parse(encodedInputs);
    setInputs(
      Array.isArray(rows)
        ? rows.map((entry: Entry) => ({
            entry,
            defaultText:
              entry.defaults === undefined
                ? ""
                : typeof entry.defaults === "string"
                  ? entry.defaults
                  : JSON.stringify(entry.defaults),
          }))
        : [],
    );
    setInputError(false);
  }, [encodedInputs]);
  useEffect(() => {
    const rows = JSON.parse(encodedTriggers);
    setTriggers(Array.isArray(rows) ? rows : []);
    setTriggerError(false);
  }, [encodedTriggers]);
  const editInput = (i: number, key: string, value: unknown) =>
    setInputs((old) =>
      old.map((r, j) =>
        j === i ? { ...r, entry: { ...r.entry, [key]: value } } : r,
      ),
    );
  const editTrigger = (i: number, key: string, value: unknown) =>
    setTriggers((old) =>
      old.map((r, j) => (j === i ? { ...r, [key]: value } : r)),
    );
  return (
    <div className="space-y-6">
      <section className="space-y-3">
        <h3 className="text-sm font-semibold">{t("wb.flowInputs")}</h3>
        <p className="text-xs leading-5 text-muted-foreground">
          {t("wb.flowInputHint")}
        </p>
        {!inputs.length && (
          <p className="text-xs text-muted-foreground">{t("wb.noInputs")}</p>
        )}
        {inputs.map((row, i) => (
          <div key={i} className="space-y-3 rounded-md border p-3">
            <Field label={t("wb.inputId")}>
              <Input
                disabled={disabled}
                value={String(row.entry.id || "")}
                onChange={(e) => editInput(i, "id", e.target.value)}
              />
            </Field>
            <Field label={t("wb.inputType")}>
              <Choice
                disabled={disabled}
                value={String(row.entry.type || "STRING")}
                values={types}
                onChange={(v) => editInput(i, "type", v)}
              />
            </Field>
            {types.includes(String(row.entry.type)) ? (
              <>
                {row.entry.type === "ARRAY" && (
                  <Field label={t("wb.inputItemType")}>
                    <Choice
                      disabled={disabled}
                      value={String(row.entry.itemType || "STRING")}
                      values={["STRING", "INT", "FLOAT", "BOOLEAN", "JSON"]}
                      onChange={(v) => editInput(i, "itemType", v)}
                    />
                  </Field>
                )}
                <Field label={t("wb.inputDescription")}>
                  <Input
                    disabled={disabled}
                    value={String(row.entry.description || "")}
                    onChange={(e) =>
                      editInput(i, "description", e.target.value)
                    }
                  />
                </Field>
                <label className="flex items-center gap-2 text-xs">
                  <Checkbox
                    disabled={disabled}
                    checked={row.entry.required !== false}
                    onCheckedChange={(v) =>
                      editInput(i, "required", v === true)
                    }
                  />
                  {t("wb.inputRequired")}
                </label>
                {row.entry.type !== "FILE" && (
                  <Field label={t("wb.inputDefault")}>
                    <Input
                      disabled={disabled}
                      value={row.defaultText}
                      onChange={(e) =>
                        setInputs((old) =>
                          old.map((r, j) =>
                            j === i ? { ...r, defaultText: e.target.value } : r,
                          ),
                        )
                      }
                    />
                  </Field>
                )}
              </>
            ) : (
              <Button size="sm" variant="link" onClick={onCode}>
                {t("wb.advancedFlowSource")}
              </Button>
            )}
            <Button
              size="sm"
              variant="ghost"
              disabled={disabled}
              onClick={() => setInputs((old) => old.filter((_, j) => j !== i))}
            >
              {t("wb.deleteRow")}
            </Button>
          </div>
        ))}
        {inputError && (
          <p role="alert" className="text-xs text-destructive">
            {t("wb.inputInvalid")}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={disabled}
            onClick={() =>
              setInputs((old) => [
                ...old,
                {
                  entry: { id: "", type: "STRING", required: true },
                  defaultText: "",
                },
              ])
            }
          >
            {t("wb.addInput")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={disabled}
            onClick={() => {
              try {
                patch(["inputs"], buildInputDefinitions(inputs));
                setInputError(false);
              } catch {
                setInputError(true);
              }
            }}
          >
            {t("wb.applyInputs")}
          </Button>
        </div>
      </section>
      <section className="space-y-3 border-t pt-4">
        <h3 className="text-sm font-semibold">{t("wb.flowTriggers")}</h3>
        <p className="text-xs leading-5 text-muted-foreground">
          {t("wb.triggerHint")}
        </p>
        {!triggers.length && (
          <p className="text-xs text-muted-foreground">{t("wb.manualOnly")}</p>
        )}
        {triggers.map((entry, i) => (
          <div key={i} className="space-y-3 rounded-md border p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="break-all text-xs font-medium">
                {String(entry.id || "Schedule")}
              </span>
              <span className="text-xs">
                {t(entry.disabled ? "wb.disabled" : "wb.enabled")}
              </span>
            </div>
            {entry.type === "io.kestra.plugin.core.trigger.Schedule" ? (
              <>
                <Field label={t("wb.triggerId")}>
                  <Input
                    disabled={disabled}
                    value={String(entry.id || "")}
                    onChange={(e) => editTrigger(i, "id", e.target.value)}
                  />
                </Field>
                <Field label={t("wb.cron")} help={t("wb.cronHint")}>
                  <Input
                    disabled={disabled}
                    value={String(entry.cron || "")}
                    onChange={(e) => editTrigger(i, "cron", e.target.value)}
                  />
                </Field>
                <Field label={t("wb.timezone")}>
                  <Input
                    disabled={disabled}
                    value={String(entry.timezone || "")}
                    placeholder="UTC"
                    onChange={(e) => editTrigger(i, "timezone", e.target.value)}
                  />
                </Field>
                <label className="flex items-center gap-2 text-xs">
                  <Checkbox
                    disabled={disabled}
                    checked={!entry.disabled}
                    onCheckedChange={(v) =>
                      editTrigger(i, "disabled", v !== true)
                    }
                  />
                  {t("wb.enabled")}
                </label>
                {(inputs.length > 0 || entry.inputs !== undefined) && (
                  <details>
                    <summary className="cursor-pointer text-xs font-medium">
                      {t("wb.triggerInputs")}
                    </summary>
                    <div className="mt-3">
                      <ComplexField
                        name={t("wb.triggerInputs")}
                        value={entry.inputs}
                        disabled={disabled}
                        patch={(v) => {
                          const next = { ...entry };
                          if (v === undefined) delete next.inputs;
                          else next.inputs = v;
                          setTriggers((old) =>
                            old.map((r, j) => (j === i ? next : r)),
                          );
                        }}
                        help={t("wb.triggerInputsHint")}
                      />
                    </div>
                  </details>
                )}
              </>
            ) : (
              <>
                <p className="text-xs text-muted-foreground">
                  {t("wb.advancedTrigger")}
                </p>
                <Button variant="link" size="sm" onClick={onCode}>
                  {t("wb.advancedFlowSource")}
                </Button>
              </>
            )}
            <Button
              variant="ghost"
              size="sm"
              disabled={disabled}
              onClick={() =>
                setTriggers((old) => old.filter((_, j) => j !== i))
              }
            >
              {t("wb.deleteRow")}
            </Button>
          </div>
        ))}
        {triggerError && (
          <p role="alert" className="text-xs text-destructive">
            {t("wb.triggerInvalid")}
          </p>
        )}
        <FlowErrorNotice
          error={schedule.error}
          retry={() => void schedule.refetch()}
        />
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={disabled || !schedule.data}
            onClick={() => {
              let n = 1;
              while (triggers.some((r) => r.id === "schedule_" + n)) n++;
              setTriggers((old) => [
                ...old,
                {
                  id: "schedule_" + n,
                  type: "io.kestra.plugin.core.trigger.Schedule",
                  cron: "0 2 * * *",
                  timezone: "UTC",
                  disabled: true,
                },
              ]);
            }}
          >
            {t("wb.addSchedule")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={disabled}
            onClick={() => {
              const ids = triggers.map((r) => r.id);
              if (
                new Set(ids).size !== ids.length ||
                triggers.some(
                  (r) =>
                    !r.id ||
                    (r.type === "io.kestra.plugin.core.trigger.Schedule" &&
                      !r.cron),
                )
              ) {
                setTriggerError(true);
                return;
              }
              patch(["triggers"], triggers);
              setTriggerError(false);
            }}
          >
            {t("wb.applyTrigger")}
          </Button>
        </div>
      </section>
      <p className="break-all text-xs text-muted-foreground">{namespace}</p>
    </div>
  );
}
