import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Loader2 } from "lucide-react";
import { useSession } from "../auth/session";
import { ErrorNotice } from "../admin/common";
import type { components } from "@keel/api-client/schema";
import { APIError, csrfHeaders } from "@keel/api-client/index";
import "./native.css";
declare global {
  interface Window {
    KESTRA_UI_PATH: string;
    KESTRA_BASE_PATH: string;
    KESTRA_GOOGLE_ANALYTICS: null;
    __keelKestraLoaded?: boolean;
  }
}
export function NativeWorkbench({
  context,
}: {
  context: components["schemas"]["FlowsContext"];
}) {
  const { t } = useTranslation();
  const { session } = useSession();
  const [error, setError] = useState<unknown>();
  const root = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const controller = new AbortController();
    let started = false;
    const resources: HTMLElement[] = [];
    const nativeVariables = new Map<string, string>();
    const nativeURL = (value: string) => {
      const url = new URL(value, location.origin);
      if (
        url.origin === location.origin &&
        /^\/api\/v1\/(main(?:\/|$)|plugins(?:\/|$)|configs(?:\/|$)|basicAuthValidationErrors$)/.test(
          url.pathname,
        )
      )
        return (
          context.native_base.replace(/\/$/, "") + url.pathname + url.search
        );
      return value;
    };
    const originalFetch = window.fetch;
    const originalOpen = XMLHttpRequest.prototype.open;
    window.fetch = async (input, init) => {
      if (input instanceof Request) {
        const mapped = nativeURL(input.url);
        if (mapped !== input.url) {
          const body = ["GET", "HEAD"].includes(input.method)
            ? undefined
            : await input.clone().arrayBuffer();
          return originalFetch(mapped, {
            method: input.method,
            headers: input.headers,
            body,
            credentials: input.credentials,
            cache: input.cache,
            redirect: input.redirect,
            signal: input.signal,
            ...init,
          });
        }
        return originalFetch(input, init);
      }
      return originalFetch(nativeURL(String(input)), init);
    };
    XMLHttpRequest.prototype.open = function (
      method: string,
      url: string | URL,
      async: boolean = true,
      username?: string | null,
      password?: string | null,
    ) {
      return originalOpen.call(
        this,
        method,
        nativeURL(String(url)),
        async,
        username,
        password,
      );
    };

    const boot = async () => {
      const response = await fetch(context.native_base + "ui/", {
        signal: controller.signal,
        headers: csrfHeaders(),
      });
      if (!response.ok) throw new Error(`Kestra HTTP ${response.status}`);
      const html = new DOMParser().parseFromString(
        await response.text(),
        "text/html",
      );
      if (controller.signal.aborted) return;
      if (window.__keelKestraLoaded) {
        window.location.reload();
        return;
      }
      window.__keelKestraLoaded = true;
      window.KESTRA_UI_PATH = `/projects/${context.project_id}/flows/workbench/`;
      window.KESTRA_BASE_PATH = context.native_base;
      window.KESTRA_GOOGLE_ANALYTICS = null;
      // This flag bypasses the native login form only. Every HTTP request still passes Keel authorization.
      document.cookie = `kestraBasicAuthenticated=true; path=/projects/${context.project_id}/flows/; SameSite=Lax`;
      const meta = document.createElement("meta");
      meta.name = "csrf-token";
      meta.content = session?.csrf_token || "";
      document.head.append(meta);
      resources.push(meta);
      const stylesReady: Promise<void>[] = [];
      for (const source of html.querySelectorAll<HTMLLinkElement>(
        'link[rel="stylesheet"]',
      )) {
        const link = document.createElement("link");
        link.rel = "stylesheet";
        link.href = source.getAttribute("href")!;
        stylesReady.push(
          new Promise<void>((resolve, reject) => {
            link.onload = () => resolve();
            link.onerror = () =>
              reject(new Error("Kestra stylesheet failed to load"));
          }),
        );
        document.head.append(link);
        resources.push(link);
      }
      await Promise.all(stylesReady);
      if (controller.signal.aborted) return;
      // Native charts read their own prefixed tokens from documentElement. Keel tokens stay untouched.
      const style = getComputedStyle(
        root.current!.closest("#kestra-workbench")!,
      );
      for (const name of style) {
        if (/^--(?:ks|kel|kbs)-/.test(name)) {
          const value = style.getPropertyValue(name);
          if (value) {
            nativeVariables.set(
              name,
              document.documentElement.style.getPropertyValue(name),
            );
            document.documentElement.style.setProperty(name, value);
          }
        }
      }
      const source = html.querySelector<HTMLScriptElement>(
        'script[type="module"][src]',
      );
      if (!source) throw new Error("Kestra module entry is missing");
      const script = document.createElement("script");
      script.type = "module";
      script.src = source.getAttribute("src")!;
      script.onerror = () => setError(new Error(t("flows.nativeError")));
      document.head.append(script);
      resources.push(script);
      started = true;
    };
    // Defer past React StrictMode's setup/cleanup probe, so the native app mounts exactly once.
    const timer = setTimeout(
      () =>
        void boot().catch((e) => {
          if (!controller.signal.aborted)
            setError(
              new APIError(
                "NATIVE_WORKBENCH_LOAD",
                e instanceof Error ? e.message : String(e),
              ),
            );
        }),
      0,
    );
    const exit = (event: MouseEvent) => {
      const anchor = (event.target as Element)?.closest<HTMLAnchorElement>(
        "a[href]",
      );
      if (
        !anchor ||
        event.ctrlKey ||
        event.metaKey ||
        anchor.target === "_blank"
      )
        return;
      const url = new URL(anchor.href, location.origin);
      if (
        url.origin === location.origin &&
        !url.pathname.startsWith(
          `/projects/${context.project_id}/flows/workbench/`,
        )
      ) {
        event.preventDefault();
        window.location.assign(url.href);
      }
    };
    document.addEventListener("click", exit, true);
    const portals = new MutationObserver((records) => {
      const host = root.current?.closest("#kestra-workbench");
      if (!host) return;
      for (const record of records) {
        for (const node of record.addedNodes) {
          if (
            node instanceof HTMLElement &&
            node.parentElement === document.body &&
            (node.classList.contains("kel-overlay") ||
              node.classList.contains("kel-popper") ||
              node.classList.contains("kel-message") ||
              node.classList.contains("kel-notification") ||
              node.id === "ks-monaco-overflow-widgets")
          ) {
            host.append(node);
          }
        }
      }
    });
    portals.observe(document.body, { childList: true });

    return () => {
      clearTimeout(timer);
      portals.disconnect();
      window.fetch = originalFetch;
      XMLHttpRequest.prototype.open = originalOpen;
      controller.abort();
      document.removeEventListener("click", exit, true);
      if (started) {
        const mount = document.getElementById("app") as HTMLElement & {
          __vue_app__?: { unmount: () => void };
        };
        mount?.__vue_app__?.unmount();
      }
      resources.forEach((node) => node.remove());
      nativeVariables.forEach((value, name) => {
        if (value) document.documentElement.style.setProperty(name, value);
        else document.documentElement.style.removeProperty(name);
      });
    };
  }, [context.native_base, context.project_id, session?.csrf_token, t]);
  return (
    <section
      id="kestra-workbench"
      className="keel-native-workbench light"
      aria-label={t("flows.native")}
    >
      {error ? (
        <ErrorNotice error={error} retry={() => location.reload()} />
      ) : null}
      <div id="app-container">
        <div id="app" ref={root}>
          <div className="flex h-80 items-center justify-center gap-3 text-muted-foreground">
            <Loader2 className="size-5 animate-spin" />
            {t("flows.loadNative")}
          </div>
        </div>
      </div>
    </section>
  );
}
