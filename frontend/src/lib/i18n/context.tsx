"use client";

import { createContext, useContext, useState, useCallback, useEffect, type ReactNode } from "react";
import zhCN, { type Translations } from "./locales/zh-CN";
import zhTW from "./locales/zh-TW";
import ja from "./locales/ja";
import en from "./locales/en";

export type Locale = "zh-CN" | "zh-TW" | "ja" | "en";

export interface LocaleOption {
  code: Locale;
  label: string;
  shortLabel: string;
}

export const SUPPORTED_LOCALES: readonly LocaleOption[] = [
  { code: "zh-CN", label: "简体中文", shortLabel: "简中" },
  { code: "zh-TW", label: "繁體中文", shortLabel: "繁中" },
  { code: "ja", label: "日本語", shortLabel: "日本語" },
  { code: "en", label: "English", shortLabel: "EN" },
] as const;

const localeMap: Record<Locale, Translations> = {
  "zh-CN": zhCN,
  "zh-TW": zhTW,
  ja,
  en,
};

const STORAGE_KEY = "nowen-reader-locale";

export function isSupportedLocale(value: string | null | undefined): value is Locale {
  return value === "zh-CN" || value === "zh-TW" || value === "ja" || value === "en";
}

export function normalizeLocale(raw: string | null | undefined): Locale {
  if (!raw) return "zh-CN";
  const lower = raw.trim().toLowerCase().replace(/_/g, "-");
  if (lower === "zh-tw" || lower === "zh-hk" || lower === "zh-mo" || lower.includes("hant")) {
    return "zh-TW";
  }
  if (lower === "ja" || lower.startsWith("ja-")) {
    return "ja";
  }
  if (lower === "en" || lower.startsWith("en-")) {
    return "en";
  }
  if (lower === "zh" || lower.startsWith("zh-")) {
    return "zh-CN";
  }
  return "zh-CN";
}

/** 传给后端 AI / 翻译 / 分类接口的标准化语言代码 */
export function toApiLang(locale: Locale): string {
  return locale;
}

/** 供组件内散落文案做四语选择，避免遗漏繁体和日语分支 */
export function pickLocaleText<T>(locale: Locale, map: Record<Locale, T>): T {
  return map[locale] ?? map["zh-CN"];
}

function detectInitialLocale(): Locale {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved) {
      return isSupportedLocale(saved) ? saved : normalizeLocale(saved);
    }
    if (typeof navigator !== "undefined") {
      const langs = navigator.languages?.length ? navigator.languages : [navigator.language];
      for (const lang of langs) {
        if (!lang) continue;
        const lower = lang.toLowerCase().replace(/_/g, "-");
        if (lower === "zh-tw" || lower === "zh-hk" || lower === "zh-mo" || lower.includes("hant")) {
          return "zh-TW";
        }
        if (lower === "ja" || lower.startsWith("ja-")) {
          return "ja";
        }
        if (lower === "en" || lower.startsWith("en-")) {
          return "en";
        }
        if (lower === "zh" || lower.startsWith("zh-")) {
          return "zh-CN";
        }
      }
    }
  } catch {}
  return "zh-CN";
}

interface I18nContextValue {
  locale: Locale;
  t: Translations;
  setLocale: (locale: Locale) => void;
}

const I18nContext = createContext<I18nContextValue>({
  locale: "zh-CN",
  t: zhCN,
  setLocale: () => {},
});

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(detectInitialLocale);

  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  const setLocale = useCallback((newLocale: Locale) => {
    const normalized = isSupportedLocale(newLocale) ? newLocale : normalizeLocale(newLocale);
    setLocaleState(normalized);
    try {
      localStorage.setItem(STORAGE_KEY, normalized);
    } catch {}
  }, []);

  const t = localeMap[locale] ?? zhCN;

  return (
    <I18nContext.Provider value={{ locale, t, setLocale }}>
      {children}
    </I18nContext.Provider>
  );
}

export function useTranslation() {
  const { t } = useContext(I18nContext);
  return t;
}

export function useLocale() {
  const { locale, setLocale } = useContext(I18nContext);
  return { locale, setLocale };
}
