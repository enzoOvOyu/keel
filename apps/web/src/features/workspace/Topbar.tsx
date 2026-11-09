import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  Search,
  Bell,
  Languages,
  LogOut,
  KeyRound,
  ChevronDown,
  ArrowUpRight,
} from "lucide-react";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { SidebarTrigger } from "@keel/ui/components/sidebar";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuItem,
} from "@keel/ui/components/dropdown-menu";
import { ContextControls } from "../auth/ContextControls";
import { useSession } from "../auth/session";
import { adminNavigation } from "../admin/Admin";
export function Topbar() {
  const { t, i18n } = useTranslation();
  const { session, replace } = useSession();
  const navigate = useNavigate();
  const [search, setSearch] = useState(false);
  const [q, setQ] = useState("");
  const [notice, setNotice] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "k") {
        e.preventDefault();
        setSearch((v) => !v);
      }
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, []);
  const pages: [[string, string], ...[string, string][]] = [
    ["overview", "/"],
    ...adminNavigation
      .filter((n) => session?.permissions.includes(n[2]))
      .map((n) => [n[0], n[1]] as [string, string]),
  ];
  if (
    session?.tenant_id &&
    session.permissions.includes("tenant.settings.read") &&
    !session.permissions.includes("platform.tenants.read")
  )
    pages.push(["tenants", `/admin/tenants/${session.tenant_id}`]);
  return (
    <>
      <header className="sticky top-0 z-20 flex h-16 shrink-0 items-center justify-between gap-2 border-b bg-surface px-3 md:px-6">
        <div className="flex min-w-0 items-center gap-2 md:gap-4">
          <SidebarTrigger
            aria-label={t("navigation")}
            title={t("navigation")}
          />
          <ContextControls />
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <Button
            variant="ghost"
            size="sm"
            aria-label={t("design.searchTitle")}
            onClick={() => setSearch(true)}
            className="gap-2 px-2 text-muted-foreground xl:w-48 xl:justify-start xl:border xl:bg-background xl:px-3"
          >
            <Search />
            <span className="hidden text-xs xl:inline">
              {t("design.search")}
            </span>
            <kbd className="ml-auto hidden rounded border bg-surface px-1 text-[10px] xl:inline">
              ⌘K
            </kbd>
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("language")}
            title={t("language")}
            onClick={() =>
              void i18n.changeLanguage(
                i18n.language === "zh-CN" ? "en-US" : "zh-CN",
              )
            }
          >
            <Languages className="size-4 text-muted-foreground" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("design.notifications")}
            onClick={() => setNotice(true)}
          >
            <Bell className="size-4 text-muted-foreground" />
          </Button>
          <div className="ml-1 border-l pl-2">
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  className="gap-2 px-1.5"
                  aria-label={t("design.userMenu")}
                >
                  <span className="flex size-8 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
                    {(
                      session?.user.display_name ||
                      session?.user.username ||
                      "K"
                    )
                      .slice(0, 2)
                      .toUpperCase()}
                  </span>
                  <ChevronDown className="hidden size-3 text-muted-foreground sm:block" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-60">
                <DropdownMenuLabel>
                  <p className="truncate font-medium">
                    {session?.user.display_name}
                  </p>
                  <p className="mt-1 truncate text-xs font-normal text-muted-foreground">
                    {session?.user.username}
                  </p>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                  <Link to="/change-password">
                    <KeyRound />
                    {t("changePassword")}
                  </Link>
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  disabled={busy}
                  onSelect={async () => {
                    setBusy(true);
                    setError("");
                    try {
                      unwrap(
                        await api.POST("/auth/logout", {
                          params: { header: csrfHeaders() },
                        }),
                      );
                      await replace();
                    } catch (e) {
                      if (
                        e instanceof APIError &&
                        e.code === "INVALID_CREDENTIALS"
                      )
                        await replace();
                      else setError(t("saveFailed"));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  <LogOut />
                  {t("logout")}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </header>
      {error && (
        <p
          role="alert"
          className="border-b bg-surface px-6 py-2 text-sm text-destructive"
        >
          {error}
        </p>
      )}
      <Dialog open={search} onOpenChange={setSearch}>
        <DialogContent className="overflow-hidden p-0 sm:max-w-xl">
          <DialogHeader className="px-6 pt-6">
            <DialogTitle>{t("design.searchTitle")}</DialogTitle>
            <DialogDescription>
              {t("design.searchDescription")}
            </DialogDescription>
          </DialogHeader>
          <div className="px-6">
            <Input
              autoFocus
              aria-label={t("design.searchTitle")}
              placeholder={t("design.search")}
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
          </div>
          <div className="max-h-80 overflow-auto px-3 pb-3">
            {pages
              .filter(([key]) =>
                t(key).toLocaleLowerCase().includes(q.toLocaleLowerCase()),
              )
              .map(([key, path]) => (
                <Button
                  key={path}
                  variant="ghost"
                  className="h-11 w-full justify-between"
                  onClick={() => {
                    navigate(path);
                    setSearch(false);
                    setQ("");
                  }}
                >
                  {t(key)}
                  <ArrowUpRight className="text-muted-foreground" />
                </Button>
              ))}
            {!pages.some(([key]) =>
              t(key).toLocaleLowerCase().includes(q.toLocaleLowerCase()),
            ) && (
              <p className="p-6 text-center text-sm text-muted-foreground">
                {t("design.noPages")}
              </p>
            )}
          </div>
        </DialogContent>
      </Dialog>
      <Dialog open={notice} onOpenChange={setNotice}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <span className="mb-3 flex size-11 items-center justify-center rounded-xl border bg-muted">
              <Bell className="size-5 text-muted-foreground" />
            </span>
            <DialogTitle>{t("design.notificationTitle")}</DialogTitle>
            <DialogDescription className="pt-2 leading-6">
              {t("design.notificationBody")}
            </DialogDescription>
          </DialogHeader>
          <Button
            variant="outline"
            onClick={() => {
              navigate("/");
              setNotice(false);
            }}
          >
            {t("home")}
          </Button>
        </DialogContent>
      </Dialog>
    </>
  );
}
