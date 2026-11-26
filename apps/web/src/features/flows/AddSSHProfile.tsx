import { useId, useState, type FormEvent } from "react";
import { KeyRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Textarea } from "@keel/ui/components/textarea";
import { ErrorNotice } from "../admin/common";

export function AddSSHProfile({
  project,
  onCreated,
}: {
  project: string;
  onCreated: (ref: string) => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const id = useId();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(null);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const fields = new FormData(event.currentTarget);
    setPending(true);
    setError(null);
    try {
      const profile = unwrap(
        await api.POST("/flows/script-batches/ssh-profiles", {
          params: {
            header: { ...csrfHeaders(), "X-Project-ID": project },
          },
          body: {
            name: String(fields.get("name") ?? ""),
            private_key: String(fields.get("private_key") ?? ""),
            known_hosts: String(fields.get("known_hosts") ?? ""),
          },
        }),
      );
      setOpen(false);
      onCreated(profile.credential_ref);
    } catch (error) {
      setError(error);
    } finally {
      setPending(false);
    }
  }

  if (!open)
    return (
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={() => {
          setError(null);
          setOpen(true);
        }}
      >
        <KeyRound aria-hidden="true" className="size-4" />
        {w("添加 SSH 执行配置", "Add SSH execution profile")}
      </Button>
    );

  return (
    <form
      className="space-y-3 rounded-lg border bg-background p-3"
      onSubmit={save}
    >
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-name`}>{w("配置名称", "Profile name")}</Label>
        <Input id={`${id}-name`} name="name" required maxLength={120} />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-key`}>{w("SSH 私钥", "SSH private key")}</Label>
        <Textarea
          id={`${id}-key`}
          name="private_key"
          required
          rows={3}
          maxLength={32768}
          autoComplete="off"
          spellCheck={false}
          className="font-mono text-xs"
          placeholder={w(
            "粘贴未设置口令的私钥",
            "Paste a private key without a passphrase",
          )}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-hosts`}>
          {w("可信主机公钥", "Trusted host keys")}
        </Label>
        <Textarea
          id={`${id}-hosts`}
          name="known_hosts"
          required
          rows={3}
          maxLength={262144}
          spellCheck={false}
          className="font-mono text-xs"
          placeholder={w(
            "粘贴已核对的 known_hosts 条目，每台设备一行",
            "Paste verified known_hosts entries, one per host",
          )}
        />
      </div>
      <ErrorNotice error={error} />
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={pending}
          onClick={() => setOpen(false)}
        >
          {w("取消", "Cancel")}
        </Button>
        <Button type="submit" size="sm" disabled={pending}>
          {pending
            ? w("正在保存", "Saving")
            : w("保存 SSH 配置", "Save SSH profile")}
        </Button>
      </div>
    </form>
  );
}
