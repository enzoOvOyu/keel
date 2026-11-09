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
// 官方 login-03 的 Card/Field 结构，移除示例社交登录，绑定真实已启用 Provider。
export function Login() {
  const { t, i18n } = useTranslation();
  const { session, replace } = useSession();
  const navigate = useNavigate();
  const [error, setError] = useState("");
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
    <div className="flex min-h-screen items-center justify-center p-6">
      <div className="w-full max-w-sm">
        <Card>
          <CardHeader className="text-center">
            <CardTitle>{t("signIn")}</CardTitle>
            <CardDescription>{t("loginDescription")}</CardDescription>
          </CardHeader>
          <CardContent>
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
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="username">{t("username")}</FieldLabel>
                  <Input
                    id="username"
                    autoComplete="username"
                    {...form.register("username")}
                    required
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="password">{t("password")}</FieldLabel>
                  <Input
                    id="password"
                    type="password"
                    autoComplete="current-password"
                    {...form.register("password")}
                    required
                  />
                </Field>
                {error && (
                  <p role="alert" className="text-destructive">
                    {error}
                  </p>
                )}
                <Button disabled={form.formState.isSubmitting} type="submit">
                  {t("signIn")}
                </Button>
              </FieldGroup>
            </form>
            {methods.data?.providers.map((p) => (
              <Button
                key={p.provider_id}
                variant="outline"
                className="mt-3 w-full"
                asChild
              >
                <a href={`/api/v1/auth/oidc/${p.provider_id}/start`}>
                  {t("ssoWith", { name: p.display_name })}
                </a>
              </Button>
            ))}
          </CardContent>
        </Card>
        <Button
          className="mt-3"
          variant="ghost"
          onClick={() =>
            void i18n.changeLanguage(
              i18n.language === "zh-CN" ? "en-US" : "zh-CN",
            )
          }
        >
          {t("language")}
        </Button>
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
