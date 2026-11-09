import { useTranslation } from "react-i18next";
import { Brand } from "@keel/ui/brand";
export function BrandPanel() {
  const { t } = useTranslation();
  return (
    <aside className="login-brand">
      <div className="flex items-center justify-between">
        <Brand dark />
        <span className="rounded-full border border-sidebar-border px-2.5 py-1 text-[10px] font-medium tracking-widest text-sidebar-muted">
          ENGINEERING PLATFORM
        </span>
      </div>
      <div className="login-brand-story flex flex-1 flex-col justify-center pt-12">
        <p className="mb-5 flex items-center gap-3 text-[11px] font-medium tracking-wider text-brand-highlight">
          <span className="h-px w-6 bg-brand-highlight/50" />
          {t("design.platform")}
        </p>
        <h2 className="login-brand-heading">
          {t("design.brandTitle")
            .split("\n")
            .map((line, i) => (
              <span
                key={line}
                className={i ? "block text-brand-highlight" : "block"}
              >
                {line}
              </span>
            ))}
        </h2>
        <p className="mt-5 max-w-sm text-sm leading-7 text-sidebar-foreground">
          {t("design.brandDescription")}
        </p>
        <svg
          className="login-topology my-6"
          viewBox="0 0 540 310"
          fill="none"
          aria-hidden="true"
        >
          <defs>
            <linearGradient id="plane-fill" x1="0" y1="0" x2="1" y2="1">
              <stop stopColor="var(--sidebar-accent)" />
              <stop offset="1" stopColor="var(--sidebar)" />
            </linearGradient>
            <linearGradient id="edge-light">
              <stop stopColor="currentColor" stopOpacity="0" />
              <stop offset=".5" stopColor="currentColor" stopOpacity=".8" />
              <stop offset="1" stopColor="currentColor" stopOpacity="0" />
            </linearGradient>
          </defs>
          <g stroke="currentColor" strokeWidth=".7" opacity=".12">
            <path d="M0 200 270 45 540 200M0 240 270 85 540 240M0 280 270 125 540 280M0 160 270 315 540 160M0 120 270 275 540 120M0 80 270 235 540 80" />
          </g>
          {[48, 24, 0].map((y, index) => (
            <g key={y} transform={`translate(0 ${y})`}>
              <path
                d="m90 136 180-104 180 104-180 104Z"
                fill="url(#plane-fill)"
                stroke="currentColor"
                strokeOpacity={index === 2 ? ".5" : ".2"}
              />
              <path
                d="m90 136 180 104 180-104v12L270 252 90 148Z"
                fill="var(--sidebar)"
                stroke="currentColor"
                strokeOpacity=".2"
              />
              <path d="m90 148 180 104 180-104" stroke="url(#edge-light)" />
            </g>
          ))}
          <g
            transform="translate(170 94)"
            fill="none"
            stroke="currentColor"
            strokeWidth="1"
          >
            <path
              d="m0 26 100-58 100 58-100 58Z"
              fill="var(--sidebar-accent)"
              strokeOpacity=".6"
            />
            <path
              d="m0 26 100 58 100-58v18l-100 58L0 44Z"
              fill="var(--sidebar)"
              strokeOpacity=".5"
            />
            <path d="m0 26 100 58v18M100 84l100-58" strokeOpacity=".7" />
            {[0, 1, 2, 3, 4, 5, 6, 7].map((i) => (
              <path
                key={i}
                d={`m${15 + i * 9} ${44 + i * 5.2}v7`}
                strokeOpacity=".6"
              />
            ))}
            <path
              d="m60 26 40-23 40 23-40 23Z"
              fill="currentColor"
              fillOpacity=".12"
              strokeOpacity=".9"
            />
            <path
              d="m85 26 15-9 15 9-15 9Z"
              fill="currentColor"
              fillOpacity=".6"
              stroke="none"
            />
          </g>
          <g fill="currentColor">
            <circle cx="90" cy="184" r="2" />
            <circle cx="450" cy="184" r="2" />
            <circle cx="270" cy="288" r="2" />
          </g>
        </svg>
      </div>
      <div className="login-brand-story flex items-center justify-between border-t border-sidebar-border pt-6 text-[11px] text-sidebar-muted">
        <span className="tracking-widest">{t("design.evidence")}</span>
        <span>KEEL / V2</span>
      </div>
    </aside>
  );
}
