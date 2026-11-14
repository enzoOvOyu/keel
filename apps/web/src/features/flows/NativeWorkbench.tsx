import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Loader2 } from "lucide-react";
import { useSession } from "../auth/session";
import { ErrorNotice } from "../admin/common";
import type { components } from "@keel/api-client/schema";
import { APIError } from "@keel/api-client/index";
import "./native.css";

type NativeInstance = {
  setPermissions: (permissions: string[]) => void;
  navigate: (path: string) => Promise<unknown>;
  unmount: () => void;
};
type NativeModule = {
  mount: (
    node: HTMLElement,
    host: {
      project: string;
      namespace: string;
      base: string;
      csrf: string;
      permissions: string[];
    },
  ) => Promise<NativeInstance>;
};
let modulePromise: Promise<NativeModule> | undefined;
const styles = new Set<string>();
async function loadWorkbench() {
  const response = await fetch("/flows-workbench/manifest.json");
  if (!response.ok) throw new Error("Flows workbench build is not installed");
  const manifest = (await response.json()) as {
    entry: string;
    host:string;
    styles: string[];
  };
  await Promise.all(
    manifest.styles.map(
      (href) =>
        new Promise<void>((resolve, reject) => {
          if (styles.has(href)) {
            resolve();
            return;
          }
          const link = document.createElement("link");
          link.rel = "stylesheet";
          link.href = "/flows-workbench/" + href;
          link.onload = () => {
            styles.add(href);
            resolve();
          };
          link.onerror = () => {
            link.remove();
            reject(new Error("Workbench stylesheet failed to load"));
          };
          document.head.append(link);
        }),
    ),
  );
  return new Promise<NativeModule>((resolve, reject) => {
    const script = document.createElement("script");
    script.type = "module";
    script.src = "/flows-workbench/"+manifest.host;
    script.onload = () =>
      resolve(
        (window as unknown as Window & { __keelFlowWorkbench: NativeModule })
          .__keelFlowWorkbench,
      );
    script.onerror = () => {
      script.remove();
      reject(new Error("Flows workbench module failed to load"));
    };
    document.head.append(script);
  });
}
export function NativeWorkbench({
  context,
  permissions,
}: {
  context: components["schemas"]["FlowsContext"];
  permissions: string[];
}) {
  const { t } = useTranslation();
  const { session } = useSession();
  const location = useLocation();
  const permissionsRef = useRef(permissions);
  const root = useRef<HTMLDivElement>(null),
    instance = useRef<NativeInstance | null>(null);
  useEffect(() => {
    permissionsRef.current = permissions;
    instance.current?.setPermissions(permissions);
  }, [permissions]);
  const [error, setError] = useState<unknown>(),
    [loading, setLoading] = useState(true);
  const route =
    location.pathname.replace("/flows/workbench", "") + location.search;
  useEffect(() => {
    let disposed = false;
    const timer = setTimeout(() => {
      void (async () => {
        const native = await (modulePromise ??= loadWorkbench().catch((e) => {
          modulePromise = undefined;
          throw e;
        }));
        if (disposed || !root.current) return;
        const mounted = await native.mount(root.current, {
          project: context.project_id,
          namespace: context.namespace,
          base: context.native_base,
          csrf: session?.csrf_token || "",
          permissions: permissionsRef.current,
        });
        if (disposed) {
          mounted.unmount();
          return;
        }
        instance.current = mounted;
        setLoading(false);
      })().catch((e) => {
        if (!disposed) {
          console.error("Workbench initialization", e);
          setError(
            new APIError(
              "FLOWS_WORKBENCH_LOAD",
              e instanceof Error ? e.message : String(e),
            ),
          );
          setLoading(false);
        }
      });
    }, 0);
    return () => {
      disposed = true;
      clearTimeout(timer);
      instance.current?.unmount();
      instance.current = null;
    };
  }, [
    context.project_id,
    context.namespace,
    context.native_base,
    session?.csrf_token,
  ]);
  useEffect(() => {
    if (instance.current) void instance.current.navigate(route);
  }, [route]);
  return (
    <>
      <nav aria-label="Flows" className="mb-3 flex gap-2">
        {[
          ["nativeFlows", "flows"],
          ["nativeRuns", "executions"],
          ["nativeLogs", "logs"],
        ].map(([key, path]) => (
          <Button
            key={key}
            size="sm"
            variant="outline"
            onClick={() => {
              void instance.current?.navigate("/main/" + path);
            }}
          >
            {t("flows." + key)}
          </Button>
        ))}
      </nav>
      <section
        id="kestra-workbench"
        className="keel-native-workbench light"
        aria-label={t("flows.native")}
      >
        {error ? (
          <ErrorNotice
            error={error}
            retry={() => location && window.location.reload()}
          />
        ) : null}
        {loading && !error ? (
          <div className="flex h-80 items-center justify-center gap-3 text-muted-foreground">
            <Loader2 className="size-5 animate-spin" />
            {t("flows.loadNative")}
          </div>
        ) : null}
        <div id="app-container">
          <div id="app" ref={root} />
        </div>
      </section>
    </>
  );
}
