"use client";

import { useEffect, useState, useRef, useCallback } from "react";
import Link from "next/link";
import { useLocation } from "react-router-dom";
import { LayoutDashboard, BookMarked, Settings, Layers, Tag, Heart } from "lucide-react";
import { useTranslation, useLocale } from "@/lib/i18n";
import { useAuth } from "@/lib/auth-context";

/**
 * 移动端底部导航栏
 * 仅在屏幕宽度 < 640px 时显示
 * 非管理员仅显示书库和设置
 */
export default function MobileBottomNav() {
  const location = useLocation();
  const pathname = location.pathname;
  const searchParams = new URLSearchParams(location.search);
  const t = useTranslation();
  const { locale } = useLocale();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  const [isMobile, setIsMobile] = useState(false);
  const navRef = useRef<HTMLDivElement>(null);
  const [indicatorStyle, setIndicatorStyle] = useState<{ left: number; width: number }>({ left: 0, width: 0 });

  useEffect(() => {
    const check = () => setIsMobile(window.innerWidth < 640);
    check();
    window.addEventListener("resize", check);
    return () => window.removeEventListener("resize", check);
  }, []);

  // 在阅读器页面、漫画详情页以及未登录时不显示底部导航
  const isReaderPage = pathname?.startsWith("/reader/") || pathname?.startsWith("/novel/");
  const isComicDetailPage = pathname?.startsWith("/comic/");

  const currentTab = searchParams.get("tab");

  const shouldHide = !isMobile || isReaderPage || isComicDetailPage || !user;

  const navItems = [
    {
      href: "/",
      icon: LayoutDashboard,
      label: t.dashboard?.title || "首页",
      active: pathname === "/",
    },
    {
      href: "/books",
      icon: BookMarked,
      label: locale === "en" ? "Library" : "书库",
      active: pathname === "/books",
    },
    {
      href: "/favorites",
      icon: Heart,
      label: t.home.favorites,
      active: pathname === "/favorites",
    },
    // 合集——仅管理员可见
    ...(isAdmin ? [{
      href: "/collections",
      icon: Layers,
      label: (t as any).collections?.navTitle || "合集",
      active: pathname === "/collections",
    }] : []),
    {
      href: "/settings",
      icon: Settings,
      label: t.settings?.title || "设置",
      active: pathname === "/settings" && !currentTab,
    },
  ];

  const activeIndex = navItems.findIndex((item) => item.active);

  // 计算指示器位置
  const updateIndicator = useCallback(() => {
    if (!navRef.current || activeIndex < 0) return;
    const buttons = navRef.current.querySelectorAll<HTMLElement>("[data-nav-item]");
    const activeBtn = buttons[activeIndex];
    if (activeBtn) {
      const containerRect = navRef.current.getBoundingClientRect();
      const btnRect = activeBtn.getBoundingClientRect();
      setIndicatorStyle({
        left: btnRect.left - containerRect.left + btnRect.width / 2 - 12,
        width: 24,
      });
    }
  }, [activeIndex]);

  useEffect(() => {
    updateIndicator();
  }, [updateIndicator, pathname, currentTab]);

  // resize 时重新计算
  useEffect(() => {
    window.addEventListener("resize", updateIndicator);
    return () => window.removeEventListener("resize", updateIndicator);
  }, [updateIndicator]);

  if (shouldHide) return null;

  return (
    <nav
      aria-label={locale === "en" ? "Mobile navigation" : "移动导航"}
      className="fixed bottom-0 left-0 right-0 z-50 border-t border-border/50 bg-surface/90 backdrop-blur-2xl sm:hidden safe-bottom overflow-hidden"
    >
      <div ref={navRef} className="relative flex h-14 items-center justify-around px-2">
        {/* 滑动指示器 */}
        <div
          aria-hidden="true"
          className="nav-indicator absolute top-0 h-[2px] rounded-full bg-gradient-to-r from-accent to-accent-purple"
          style={{
            transform: `translateX(${indicatorStyle.left}px)`,
            width: `${indicatorStyle.width}px`,
          }}
        />

        {navItems.map((item) => {
          const Icon = item.icon;
          return (
            <Link
              key={item.href}
              href={item.href}
              data-nav-item
              aria-current={item.active ? "page" : undefined}
              className={`flex flex-1 flex-col items-center gap-0.5 py-1 transition-all duration-200 ${
                item.active
                  ? "text-accent -translate-y-0.5"
                  : "text-muted hover:text-foreground translate-y-0"
              }`}
            >
              <Icon aria-hidden="true" className={`h-5 w-5 transition-transform duration-200 ${item.active ? "scale-110" : "scale-100"}`} />
              <span className={`text-[10px] font-medium transition-opacity duration-200 ${item.active ? "opacity-100" : "opacity-70"}`}>{item.label}</span>
            </Link>
          );
        })}
      </div>
    </nav>
  );
}
