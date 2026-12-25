"use client";

import { useState, useEffect } from "react";
import { apiPath, appPath } from "@/lib/base-path";
import { useTranslation } from "@/lib/i18n";

const DEFAULT_SITE_NAMES = new Set(["nowenreader", "nowen reader"]);

export function resolveDisplaySiteName(
  siteName: string | undefined,
  defaultSiteName: string,
): string {
  const trimmed = siteName?.trim() || "";
  if (!trimmed || DEFAULT_SITE_NAMES.has(trimmed.toLowerCase())) {
    return defaultSiteName;
  }
  return trimmed;
}

interface SiteSettings {
  siteName: string;
  siteIcon: string;
  scraperEnabled: boolean;
  iconVersion: number;
}

// 模块级图标版本号：仅在会话初始化或站点设置失效时更新，避免重渲染反复请求图标
let iconVersion = Date.now();

const defaultSettings: SiteSettings = {
  siteName: "NowenReader",
  siteIcon: "",
  scraperEnabled: false,
  iconVersion,
};

// 模块级缓存，避免每个组件都重复请求
let cachedSettings: SiteSettings | null = null;
let fetchPromise: Promise<SiteSettings> | null = null;
const listeners = new Set<(settings: SiteSettings) => void>();

async function fetchSiteSettings(): Promise<SiteSettings> {
  const version = iconVersion;
  try {
    const res = await fetch(apiPath("/api/site-settings"));
    if (!res.ok) return { ...defaultSettings, iconVersion: version };
    const data = await res.json();
    return {
      siteName: data.siteName || "NowenReader",
      siteIcon: data.siteIcon || "",
      scraperEnabled: data.scraperEnabled ?? false,
      iconVersion: version,
    };
  } catch {
    return { ...defaultSettings, iconVersion: version };
  }
}

function loadSiteSettings(): Promise<SiteSettings> {
  if (!fetchPromise) {
    const requestVersion = iconVersion;
    const pending = fetchSiteSettings().then((s) => {
      if (requestVersion === iconVersion) {
        cachedSettings = s;
      }
      if (fetchPromise === pending) {
        fetchPromise = null;
      }
      return s;
    });
    fetchPromise = pending;
  }
  return fetchPromise;
}

/**
 * 获取站点设置的 hook，主要用于获取 scraperEnabled 等全局开关状态。
 * 使用模块级缓存，多个组件共享同一份数据。
 * 同时自动同步浏览器 favicon 为用户上传的站点图标。
 */
export function useSiteSettings(): SiteSettings {
  const t = useTranslation();
  const [settings, setSettings] = useState<SiteSettings>(
    () => cachedSettings || { ...defaultSettings, iconVersion }
  );

  useEffect(() => {
    let cancelled = false;
    listeners.add(setSettings);
    if (cachedSettings) {
      setSettings(cachedSettings);
    } else {
      loadSiteSettings().then((s) => {
        if (!cancelled && s.iconVersion === iconVersion) {
          setSettings(s);
        }
      });
    }
    return () => {
      cancelled = true;
      listeners.delete(setSettings);
    };
  }, []);

  // 同步浏览器 favicon
  useEffect(() => {
    const link = document.querySelector("link[rel~='icon']") as HTMLLinkElement;
    if (!link) return;

    if (settings.siteIcon) {
      link.href = apiPath(`/api/site-settings/icon?t=${settings.iconVersion}`);
    } else {
      link.href = appPath("/icons/icon-192.png");
    }
  }, [settings.siteIcon, settings.iconVersion]);

  return {
    ...settings,
    siteName: resolveDisplaySiteName(settings.siteName, t.auth.defaultSiteName),
  };
}

/**
 * 使缓存失效，下次调用 useSiteSettings 时会重新请求，并刷新图标版本号。
 */
export function invalidateSiteSettings() {
  cachedSettings = null;
  fetchPromise = null;
  iconVersion = Math.max(iconVersion + 1, Date.now());
  const version = iconVersion;
  if (listeners.size > 0) {
    loadSiteSettings().then((s) => {
      if (version === iconVersion) {
        listeners.forEach((listener) => listener(s));
      }
    });
  }
}
