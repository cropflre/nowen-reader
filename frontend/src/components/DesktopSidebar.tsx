"use client";

import { useEffect, useMemo, useRef, useState, type SyntheticEvent } from "react";
import Link from "next/link";
import { useLocation } from "react-router-dom";
import {
  LayoutDashboard,
  BookMarked,
  Heart,
  Layers,
  Clock,
  Settings,
  BarChart3,
  Globe,
  Wrench,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import { useSiteSettings } from "@/hooks/useSiteSettings";
import { useTranslation } from "@/lib/i18n";

import { apiPath, appPath } from "@/lib/base-path";
import { isManagementPath } from "@/lib/management-navigation";
import "./desktop-dock.css";

export default function DesktopSidebar() {
  const location = useLocation();
  const pathname = location.pathname;
  const t = useTranslation();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const { siteName, siteIcon, iconVersion } = useSiteSettings();
  const defaultBrandName = t.auth?.defaultSiteName || "NowenReader";
  const displaySiteName =
    !siteName?.trim() ||
    siteName.trim().toLowerCase() === "nowenreader" ||
    siteName.trim().toLowerCase() === "nowen reader"
      ? defaultBrandName
      : siteName.trim();
  const siteIconSrc = useMemo(
    () => apiPath(`/api/site-settings/icon?t=${iconVersion ?? Date.now()}`),
    [siteIcon, iconVersion]
  );
  const defaultIconSrc = useMemo(() => appPath("/icons/icon-192.png"), []);
  const [customIconFailed, setCustomIconFailed] = useState(false);

  useEffect(() => {
    setCustomIconFailed(false);
  }, [siteIcon, iconVersion]);
  const [tooltip, setTooltip] = useState<{ label: string; top: number } | null>(null);
  const dockRef = useRef<HTMLElement>(null);
  const isActive = (href: string) => pathname === href || (href !== "/" && pathname.startsWith(`${href}/`));

  useEffect(() => {
    setTooltip(null);
  }, [pathname, isAdmin]);

  const tooltipEvents = (label: string) => {
    const show = (event: SyntheticEvent<HTMLElement>) => {
      const rect = event.currentTarget.getBoundingClientRect();
      const dockTop = dockRef.current?.getBoundingClientRect().top || 0;
      setTooltip({ label, top: rect.top + rect.height / 2 - dockTop });
    };
    return { onMouseEnter: show, onFocus: show, onMouseLeave: () => setTooltip(null), onBlur: () => setTooltip(null) };
  };

  const primaryItems = [
    { href: "/", icon: LayoutDashboard, label: t.navigation.home },
    { href: "/books", icon: BookMarked, label: t.navigation.library },
    { href: "/favorites", icon: Heart, label: t.navigation.favorites },
    { href: "/collections", icon: Layers, label: t.navigation.collections, adminOnly: true },
    { href: "/recommendations", icon: Globe, label: t.navigation.recommendations },
    { href: "/history", icon: Clock, label: t.navigation.history },
    { href: "/stats", icon: BarChart3, label: t.navigation.stats },
  ];

  const visiblePrimaryItems = primaryItems.filter(
    (item) => !item.adminOnly || isAdmin
  );
  const renderItem = (item: (typeof primaryItems)[number]) => {
    const Icon = item.icon;
    return (
      <Link
        key={item.href}
        href={item.href}
        aria-label={item.label}
        aria-current={isActive(item.href) ? "page" : undefined}
        className="dock-control"
        {...tooltipEvents(item.label)}
        onClick={() => setTooltip(null)}
      >
        <Icon aria-hidden="true" />
        <span className="dock-label" aria-hidden="true">{item.label}</span>
      </Link>
    );
  };

  return (
    <>
      <Link href="/" className="desktop-brand" aria-label={`${displaySiteName} ${t.navigation.home}`}
        title={displaySiteName}
        onClick={() => setTooltip(null)}>
        <span className={`desktop-brand-icon${siteIcon && !customIconFailed ? " has-custom-icon" : ""}`}>
          <img
            src={siteIcon && !customIconFailed ? siteIconSrc : defaultIconSrc}
            alt=""
            onError={siteIcon && !customIconFailed ? () => setCustomIconFailed(true) : undefined}
          />
        </span>
        <span className="desktop-brand-name">{displaySiteName}</span>
      </Link>
    <aside ref={dockRef} className="desktop-dock" aria-label={t.navigation.desktopNav}>
      <nav aria-label={t.navigation.primaryNav} className="dock-primary" onScroll={() => setTooltip(null)}>
        {visiblePrimaryItems.map(renderItem)}
      </nav>
      <div className="dock-footer">
        <div className="dock-divider" />
        {isAdmin && (
          <Link href="/tag-manager" className="dock-control"
            aria-label={t.navigation.management} aria-current={isManagementPath(pathname) ? "page" : undefined}
            {...tooltipEvents(t.navigation.management)}
            onClick={() => setTooltip(null)}>
            <Wrench aria-hidden="true" />
            <span className="dock-label" aria-hidden="true">{t.navigation.management}</span>
          </Link>
        )}
        {renderItem({ href: "/settings", icon: Settings, label: t.navigation.settings })}
      </div>
      {tooltip && <span role="tooltip" className="dock-tooltip" style={{ top: tooltip.top }}>{tooltip.label}</span>}
    </aside>
    </>
  );
}
