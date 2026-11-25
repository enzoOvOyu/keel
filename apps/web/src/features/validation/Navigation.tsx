import "./i18n";
import { ClipboardCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import {
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@keel/ui/components/sidebar";
import { Link, useLocation } from "@/routing";
import { useEngineering } from "../project/context";

export function ValidationNavigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { setOpenMobile } = useSidebar();
  const context = useEngineering();
  if (!context.data?.permissions.includes("validation.read")) return null;
  const active =
    pathname === "/validation" || pathname.startsWith("/validation/");
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        asChild
        isActive={active}
        tooltip={t("validation.title")}
      >
        <Link to="/validation/lifecycle" onClick={() => setOpenMobile(false)}>
          <ClipboardCheck />
          <span>{t("validation.title")}</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}
