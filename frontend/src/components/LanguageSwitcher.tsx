"use client";

import { Globe } from "lucide-react";
import { useLocale, type Locale } from "@/lib/i18n";

const localeLabels: Record<Locale, string> = {
  "zh-CN": "中文",
  en: "English",
};

interface LanguageSwitcherProps {
  /** "button" = 独立圆角按钮（默认）；"inline" = 菜单内纯文本样式 */
  variant?: "button" | "inline";
}

export default function LanguageSwitcher({ variant = "button" }: LanguageSwitcherProps) {
  const { locale, setLocale } = useLocale();
  const nextLocale = locale === "zh-CN" ? "en" : "zh-CN";
  const label = locale === "zh-CN" ? "切换到英语" : "Switch to Chinese";

  const inline = variant === "inline";
  const displayedLocale = inline ? locale : nextLocale;

  return (
    <button
      type="button"
      onClick={() => setLocale(nextLocale)}
      className={inline
        ? "flex-1 text-left text-sm text-muted hover:text-foreground transition-colors"
        : "inline-flex min-h-11 items-center gap-2 rounded-xl border border-border bg-card px-3 text-sm font-medium text-foreground transition-colors hover:bg-card-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"}
      title={label}
    >
      {!inline && <Globe aria-hidden="true" className="h-4 w-4" />}
      {!inline && <span className="sr-only">{locale === "zh-CN" ? "切换语言为 " : "Switch language to "}</span>}
      <span lang={displayedLocale}>{localeLabels[displayedLocale]}</span>
    </button>
  );
}
