"use client";

import { useState, useRef, useEffect } from "react";
import { Globe, Check, ChevronDown } from "lucide-react";
import { useLocale, useTranslation, SUPPORTED_LOCALES, type Locale } from "@/lib/i18n";

interface LanguageSwitcherProps {
  /** "button" = 独立圆角下拉按钮（默认）；"inline" = 菜单内嵌四语切换器 */
  variant?: "button" | "inline";
  /** 切换后回调（例如关闭外层菜单） */
  onSelect?: (locale: Locale) => void;
}

export default function LanguageSwitcher({ variant = "button", onSelect }: LanguageSwitcherProps) {
  const { locale, setLocale } = useLocale();
  const t = useTranslation();
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  const currentOption = SUPPORTED_LOCALES.find((o) => o.code === locale) ?? SUPPORTED_LOCALES[0];

  useEffect(() => {
    if (!open) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [open]);

  const handleChoose = (next: Locale) => {
    setLocale(next);
    setOpen(false);
    onSelect?.(next);
  };

  if (variant === "inline") {
    return (
      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between gap-2 text-xs text-muted mb-1.5">
          <span>{t.navigation.language}</span>
          <span lang={currentOption.code} className="font-medium text-foreground">
            {currentOption.label}
          </span>
        </div>
        <div className="grid grid-cols-2 gap-1" role="group" aria-label={t.navigation.switchLanguage}>
          {SUPPORTED_LOCALES.map((opt) => {
            const active = opt.code === locale;
            return (
              <button
                key={opt.code}
                type="button"
                lang={opt.code}
                aria-pressed={active}
                onClick={() => handleChoose(opt.code)}
                className={`rounded-md px-2 py-1 text-xs font-medium transition-colors text-center truncate ${
                  active
                    ? "bg-accent/15 text-accent border border-accent/30"
                    : "bg-card/60 text-muted border border-border/40 hover:bg-card-hover hover:text-foreground"
                }`}
              >
                {opt.label}
              </button>
            );
          })}
        </div>
      </div>
    );
  }

  return (
    <div ref={containerRef} className="relative inline-block">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t.navigation.switchLanguage}
        title={t.navigation.switchLanguage}
        className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-border bg-card px-3 text-sm font-medium text-foreground transition-colors hover:bg-card-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
      >
        <Globe aria-hidden="true" className="h-4 w-4 text-muted" />
        <span lang={currentOption.code}>{currentOption.label}</span>
        <ChevronDown
          aria-hidden="true"
          className={`h-3.5 w-3.5 text-muted transition-transform ${open ? "rotate-180" : ""}`}
        />
      </button>

      {open && (
        <div
          role="menu"
          aria-label={t.navigation.switchLanguage}
          className="absolute right-0 top-full z-50 mt-1.5 min-w-[148px] rounded-xl border border-border bg-elevated/95 py-1 shadow-xl backdrop-blur-xl animate-modal-in"
        >
          {SUPPORTED_LOCALES.map((opt) => {
            const active = opt.code === locale;
            return (
              <button
                key={opt.code}
                type="button"
                role="menuitemradio"
                aria-checked={active}
                lang={opt.code}
                onClick={() => handleChoose(opt.code)}
                className={`flex w-full items-center justify-between gap-3 px-3.5 py-2 text-sm transition-colors ${
                  active
                    ? "bg-accent/10 text-accent font-medium"
                    : "text-foreground hover:bg-card-hover"
                }`}
              >
                <span>{opt.label}</span>
                {active && <Check aria-hidden="true" className="h-3.5 w-3.5 shrink-0" />}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
