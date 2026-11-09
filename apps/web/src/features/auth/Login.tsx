import { useState } from "react";
import { Navigate, useNavigate, useLocation, Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Eye, EyeOff, ArrowRight, Languages, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Brand } from "@keel/ui/brand";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Field, ErrorNotice } from "../admin/common";
import { useSession } from "./session";
const loginSchema = z.object({
  username: z.string().min(1).max(254),
  password: z.string().min(1).max(1024),
});
export function Language({ compact = false }: { compact?: boolean }) {
  const { t, i18n } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="sm"
      aria-label={t("language")}
      onClick={() =>
        void i18n.changeLanguage(i18n.language === "zh-CN" ? "en-US" : "zh-CN")
      }
    >
      <Languages className="size-4" />
      <span className={compact ? "hidden sm:inline" : undefined}>
        {i18n.language === "zh-CN" ? "English" : "简体中文"}
      </span>
    </Button>
  );
}
export function Login() {
  const { t } = useTranslation();
  const { session, replace } = useSession();
  const navigate = useNavigate();
  const [visible, setVisible] = useState(false);
  const [error, setError] = useState<unknown>();
  const form = useForm({
    resolver: zodResolver(loginSchema),
    defaultValues: { username: "", password: "" },
  });
  const methods = useQuery({
    queryKey: ["auth-methods"],
    queryFn: async () => unwrap(await api.GET("/auth/providers")),
    retry: false,
  });
  if (session)
    return (
      <Navigate
        to={session.user.must_change_password ? "/change-password" : "/"}
        replace
      />
    );
  return (
    <div className="login-layout">
      <aside className="login-brand">
        <Brand dark />
        <div className="login-brand-story flex flex-1 flex-col justify-center py-16">
          <p className="mb-6 flex items-center gap-3 text-xs tracking-wider text-brand-highlight">
            <span className="h-px w-7 bg-current" />
            GPU DATA CENTER ENGINEERING
          </p>
          <h2 className="login-brand-heading">{t("p1.brandTitle")}</h2>
          <p className="mt-6 max-w-sm text-sm leading-7 text-sidebar-foreground">
            {t("p1.brandHelp")}
          </p>
          <svg
            viewBox="0 0 520 180"
            className="mt-12 w-full max-w-lg text-brand-highlight"
            fill="none"
            aria-hidden="true"
          >
            <defs>
              <linearGradient
                id="topology-line"
                x1="0"
                y1="0"
                x2="520"
                y2="180"
                gradientUnits="userSpaceOnUse"
              >
                <stop stopColor="currentColor" stopOpacity=".15" />
                <stop offset=".5" stopColor="currentColor" stopOpacity=".65" />
                <stop offset="1" stopColor="currentColor" stopOpacity=".15" />
              </linearGradient>
            </defs>
            <g stroke="url(#topology-line)" strokeWidth="1">
              {[100, 260, 420].map((x) =>
                [50, 155, 260, 365, 470].map((y) => (
                  <path
                    key={`${x}-${y}`}
                    d={`M${x} 40 C${x} 90 ${y} 85 ${y} 125`}
                  />
                )),
              )}
            </g>
            {[100, 260, 420].map((x) => (
              <g key={x}>
                <rect
                  x={x - 32}
                  y="21"
                  width="64"
                  height="36"
                  rx="7"
                  fill="var(--sidebar)"
                  stroke="currentColor"
                  strokeOpacity=".4"
                />
                <path
                  d={`M${x - 18} 39h23`}
                  stroke="currentColor"
                  strokeOpacity=".7"
                />
                <circle cx={x + 17} cy="39" r="2" fill="currentColor" />
              </g>
            ))}
            {[50, 155, 260, 365, 470].map((x) => (
              <g key={x}>
                <rect
                  x={x - 22}
                  y="125"
                  width="44"
                  height="32"
                  rx="6"
                  fill="var(--sidebar)"
                  stroke="currentColor"
                  strokeOpacity=".35"
                />
                <path
                  d={`M${x - 10} 136h20 M${x - 10} 146h20`}
                  stroke="currentColor"
                  strokeOpacity=".5"
                />
              </g>
            ))}
          </svg>
        </div>
        <p className="login-brand-story text-xs text-sidebar-muted">
          Keel · Engineering Workspace
        </p>
      </aside>
      <div className="login-content">
        <div className="flex justify-end">
          <Language />
        </div>
        <main className="flex flex-1 items-center justify-center py-12">
          <div className="w-full max-w-[400px]">
            <div className="mb-9">
              <h1 className="login-heading">{t("p1.welcome")}</h1>
              <p className="mt-3 text-sm text-muted-foreground">
                {t("p1.loginHelp")}
              </p>
            </div>
            <form
              className="space-y-5"
              onSubmit={form.handleSubmit(async (values) => {
                setError(undefined);
                try {
                  const next = unwrap(
                    await api.POST("/auth/login", { body: values }),
                  );
                  replace(next);
                  navigate(
                    next.user.must_change_password ? "/change-password" : "/",
                  );
                } catch (e) {
                  setError(e);
                }
              })}
            >
              <Field label={t("p1.username")}>
                <Input
                  className="login-input"
                  autoComplete="username"
                  required
                  {...form.register("username")}
                />
              </Field>
              <div className="space-y-2">
                <label htmlFor="login-password" className="text-sm font-medium">
                  {t("p1.password")}
                </label>
                <div className="relative">
                  <Input
                    id="login-password"
                    className="login-input pr-12"
                    autoComplete="current-password"
                    type={visible ? "text" : "password"}
                    required
                    {...form.register("password")}
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="absolute top-1 right-1"
                    aria-label={t(
                      visible ? "p1.hidePassword" : "p1.showPassword",
                    )}
                    aria-pressed={visible}
                    onClick={() => setVisible(!visible)}
                  >
                    {visible ? <EyeOff /> : <Eye />}
                  </Button>
                </div>
              </div>
              <ErrorNotice error={error} />
              <Button
                type="submit"
                className="h-12 w-full gap-3"
                disabled={form.formState.isSubmitting}
              >
                {form.formState.isSubmitting ? (
                  <Loader2 className="animate-spin" />
                ) : null}
                {t(form.formState.isSubmitting ? "p1.signingIn" : "p1.signIn")}
                <ArrowRight className="size-4" />
              </Button>
            </form>
            {methods.data?.providers.map((p) => (
              <Button
                key={p.provider_id}
                asChild
                variant="outline"
                className="mt-4 h-11 w-full"
              >
                <a href={`/api/v1/auth/oidc/${p.provider_id}/start`}>
                  {p.display_name}
                </a>
              </Button>
            ))}
            <ErrorNotice
              error={methods.error}
              retry={() => void methods.refetch()}
            />
            <p className="mt-8 text-center text-xs leading-6 text-muted-foreground">
              {t("p1.accessHelp")}
            </p>
          </div>
        </main>
        <footer className="flex justify-between border-t pt-5 text-xs text-muted-foreground">
          <span>GPU Data Center Engineering Platform</span>
          <span>V2</span>
        </footer>
      </div>
    </div>
  );
}
const passwordSchema = z.object({
  current: z.string(),
  password: z.string().min(12).max(1024),
});
export function CredentialPage() {
  const { t } = useTranslation();
  const location = useLocation();
  const invitation = location.pathname === "/accept-invitation";
  const token = location.hash.slice(1);
  const navigate = useNavigate();
  const { session, replace } = useSession();
  const [error, setError] = useState<unknown>();
  const form = useForm({
    resolver: zodResolver(passwordSchema),
    defaultValues: { current: "", password: "" },
  });
  return (
    <div className="min-h-svh bg-surface">
      <header className="flex h-16 items-center justify-between border-b px-6">
        <Brand />
        <Language />
      </header>
      <main className="mx-auto max-w-lg px-6 py-16">
        <h1>{t(invitation ? "p1.acceptInvitation" : "p1.changePassword")}</h1>
        <p className="mt-3 mb-8 text-sm text-muted-foreground">
          {t(invitation ? "p1.inviteHelp" : "p1.passwordHelp")}
        </p>
        <form
          className="space-y-5"
          onSubmit={form.handleSubmit(async (v) => {
            setError(undefined);
            try {
              if (invitation) {
                unwrap(
                  await api.POST("/auth/invitations/accept", {
                    body: { token, password: v.password },
                  }),
                );
                navigate("/login", { replace: true });
              } else {
                unwrap(
                  await api.POST("/auth/password/change", {
                    params: { header: csrfHeaders() },
                    body: {
                      current_password: v.current,
                      new_password: v.password,
                    },
                  }),
                );
                if (session)
                  replace({
                    ...session,
                    user: { ...session.user, must_change_password: false },
                  });
                navigate("/");
              }
            } catch (e) {
              setError(e);
            }
          })}
        >
          {!invitation && (
            <Field label={t("p1.currentPassword")}>
              <Input
                type="password"
                autoComplete="current-password"
                required
                {...form.register("current")}
              />
            </Field>
          )}
          <Field
            label={t("p1.newPassword")}
            error={!!form.formState.errors.password}
          >
            <Input
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              {...form.register("password")}
            />
          </Field>
          <ErrorNotice error={error} />
          <Button type="submit" disabled={form.formState.isSubmitting}>
            {form.formState.isSubmitting && (
              <Loader2 className="animate-spin" />
            )}
            {t(invitation ? "p1.acceptInvitation" : "p1.save")}
          </Button>
          {!session?.user.must_change_password && (
            <Button variant="ghost" asChild>
              <Link to={invitation ? "/login" : "/"}>{t("p1.back")}</Link>
            </Button>
          )}
        </form>
      </main>
    </div>
  );
}
