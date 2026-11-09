import {
  Eye,
  EyeOff,
  ArrowRight,
  Languages,
  Loader2,
  AlertCircle,
} from "lucide-react";
import { Alert, AlertDescription } from "@keel/ui/components/alert";
import { BrandPanel } from "./BrandPanel";
import { useState } from "react";
import { Navigate, useNavigate, useLocation } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { useTranslation } from "react-i18next";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@keel/ui/components/card";
import { Field, FieldGroup, FieldLabel } from "@keel/ui/components/field";
import { useSession } from "./session";
const schema = z.object({
  username: z.string().min(1).max(254),
  password: z.string().min(1).max(1024),
});
// 保留 RHF/Zod 和原有会话流程；布局组合沿用官方双栏登录 Block。
export function Login() {
  const { t, i18n } = useTranslation();
  const { session, replace } = useSession();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [visible, setVisible] = useState(false);
  const form = useForm({
    resolver: zodResolver(schema),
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
      <BrandPanel />
      <div className="login-content">
        <div className="flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            aria-label={t("language")}
            onClick={() =>
              void i18n.changeLanguage(
                i18n.language === "zh-CN" ? "en-US" : "zh-CN",
              )
            }
          >
            <Languages />
            {i18n.language === "zh-CN" ? "English" : "简体中文"}
          </Button>
        </div>
        <main className="flex flex-1 items-center justify-center py-12">
          <div className="w-full max-w-[400px]">
            <div className="mb-9">
              <h1 className="login-heading">{t("design.welcome")}</h1>
              <p className="mt-3 text-muted-foreground">
                {t("design.loginIntro")}
              </p>
            </div>
            <form
              onSubmit={form.handleSubmit(async (values) => {
                setError("");
                try {
                  const data = unwrap(
                    await api.POST("/auth/login", { body: values }),
                  );
                  await replace(data);
                  navigate(
                    data.user.must_change_password ? "/change-password" : "/",
                  );
                } catch (error) {
                  const code = error instanceof APIError ? error.code : "";
                  setError(
                    t(
                      code === "FORBIDDEN"
                        ? "loginDenied"
                        : code === "RATE_LIMITED"
                          ? "loginRateLimited"
                          : "loginFailed",
                    ),
                  );
                }
              })}
            >
              <FieldGroup className="gap-5">
                <Field>
                  <FieldLabel htmlFor="username">{t("username")}</FieldLabel>
                  <Input
                    className="login-input"
                    id="username"
                    autoComplete="username"
                    placeholder={t("design.usernamePlaceholder")}
                    {...form.register("username")}
                    required
                    aria-invalid={!!form.formState.errors.username}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="password">{t("password")}</FieldLabel>
                  <div className="relative">
                    <Input
                      className="login-input pr-12"
                      id="password"
                      type={visible ? "text" : "password"}
                      autoComplete="current-password"
                      placeholder={t("design.passwordPlaceholder")}
                      {...form.register("password")}
                      required
                      aria-describedby={error ? "login-error" : undefined}
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="absolute top-1 right-1 text-muted-foreground"
                      aria-pressed={visible}
                      aria-label={t(
                        visible ? "design.hidePassword" : "design.showPassword",
                      )}
                      onClick={() => setVisible(!visible)}
                    >
                      {visible ? <EyeOff /> : <Eye />}
                    </Button>
                  </div>
                </Field>
                {error && (
                  <Alert variant="destructive" id="login-error">
                    <AlertCircle />
                    <AlertDescription>{error}</AlertDescription>
                  </Alert>
                )}
                <Button
                  className="mt-2 h-12 w-full gap-3 text-sm"
                  type="submit"
                  disabled={form.formState.isSubmitting}
                >
                  {form.formState.isSubmitting ? (
                    <Loader2 className="animate-spin" />
                  ) : null}
                  {t(
                    form.formState.isSubmitting ? "design.signingIn" : "signIn",
                  )}
                  {!form.formState.isSubmitting && (
                    <ArrowRight className="size-4" />
                  )}
                </Button>
              </FieldGroup>
            </form>
            {!!methods.data?.providers.length && (
              <div className="mt-6">
                <div className="mb-5 flex items-center gap-4 text-xs text-muted-foreground">
                  <div className="h-px flex-1 bg-border" />
                  {t("design.orSSO")}
                  <div className="h-px flex-1 bg-border" />
                </div>
                {methods.data.providers.map((p) => (
                  <Button
                    key={p.provider_id}
                    variant="outline"
                    className="mt-3 h-11 w-full"
                    asChild
                  >
                    <a href={`/api/v1/auth/oidc/${p.provider_id}/start`}>
                      {t("ssoWith", { name: p.display_name })}
                    </a>
                  </Button>
                ))}
              </div>
            )}
            {methods.isError && (
              <p role="status" className="mt-4 text-xs text-muted-foreground">
                {t("design.providerError")}
              </p>
            )}
            <p className="mt-8 text-center text-xs leading-6 text-muted-foreground">
              {t("design.accessHelp")}
            </p>
          </div>
        </main>
        <footer className="flex justify-between gap-4 border-t pt-5 text-xs text-muted-foreground">
          <span>{t("design.loginFooter")}</span>
          <span>Keel V2</span>
        </footer>
      </div>
    </div>
  );
}
export function CredentialPage({
  invitation = false,
}: {
  invitation?: boolean;
}) {
  const { t } = useTranslation();
  const { session, replace } = useSession();
  const navigate = useNavigate();
  const location = useLocation();
  const [token] = useState(() => location.hash.slice(1));
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: { current_password: "", new_password: "" },
  });
  if (!invitation && !session) return <Navigate to="/login" replace />;
  return (
    <div className="mx-auto mt-24 max-w-sm">
      <Card>
        <CardHeader>
          <CardTitle>
            {t(invitation ? "acceptInvitation" : "changePassword")}
          </CardTitle>
          <CardDescription>{t("passwordPolicy")}</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="space-y-4"
            onSubmit={form.handleSubmit(async (values) => {
              setError("");
              try {
                if (invitation)
                  unwrap(
                    await api.POST("/auth/invitations/accept", {
                      body: { token, password: values.new_password },
                    }),
                  );
                else
                  unwrap(
                    await api.POST("/auth/password/change", {
                      body: values,
                      params: {
                        header: { "X-CSRF-Token": session?.csrf_token || "" },
                      },
                    }),
                  );
                await replace();
                navigate("/login", { replace: true });
              } catch {
                setError(t("saveFailed"));
              }
            })}
          >
            {!invitation && (
              <Field>
                <FieldLabel htmlFor="current-password">
                  {t("currentPassword")}
                </FieldLabel>
                <Input
                  id="current-password"
                  type="password"
                  autoComplete="current-password"
                  {...form.register("current_password")}
                  required
                />
              </Field>
            )}
            <Field>
              <FieldLabel htmlFor="new-password">{t("newPassword")}</FieldLabel>
              <Input
                id="new-password"
                type="password"
                autoComplete="new-password"
                minLength={12}
                maxLength={1024}
                {...form.register("new_password")}
                required
              />
            </Field>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
