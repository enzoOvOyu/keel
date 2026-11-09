import { useTranslation } from "react-i18next";
import { Brand } from "@keel/ui/brand";
import { Button } from "@keel/ui/components/button";
export function App() {
  const { i18n } = useTranslation();
  const chinese = i18n.language === "zh-CN";
  return (
    <div className="min-h-svh bg-background">
      <header className="flex h-16 items-center justify-between border-b bg-surface px-6">
        <Brand />
        <Button
          variant="ghost"
          onClick={() => void i18n.changeLanguage(chinese ? "en-US" : "zh-CN")}
        >
          {chinese ? "English" : "简体中文"}
        </Button>
      </header>
      <main className="mx-auto max-w-2xl px-6 py-20">
        <p className="mb-3 text-sm text-muted-foreground">Phase 1</p>
        <h1>
          {chinese
            ? "登录与管理功能正在重建"
            : "Identity and administration are being rebuilt"}
        </h1>
        <p className="mt-4 leading-7 text-muted-foreground">
          {chinese
            ? "原有实现已移除。新版将按更新后的业务契约与交互规范重新实现，当前暂不提供登录或管理操作。"
            : "The previous implementation has been removed. Login and administration are unavailable while their replacement is implemented against the updated contracts and interaction standards."}
        </p>
      </main>
    </div>
  );
}
