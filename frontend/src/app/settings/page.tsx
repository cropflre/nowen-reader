"use client";

import { apiPath } from "@/lib/base-path";
import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import {
  ArrowLeft,
  Info,
  Brain,
  Globe,
  BookOpen,
  Sparkles,
  Github,
  Heart,
  ExternalLink,
  Server,
  Database,
  FileText,
  Monitor,
  HardDrive,
  Users,
  UserCog,
  Wand2,
  Shield,
  Search,
  X,
  RefreshCw,
  Eye,
  ChevronRight,
  ChevronDown,
  Mail,
  Headphones,
  Download,
  LayoutGrid,
  Settings as SettingsIcon,
  Copy,
  Check,
  ZoomIn,
} from "lucide-react";
import { useLocale, useTranslation, SUPPORTED_LOCALES, type Locale } from "@/lib/i18n";
import { useAuth } from "@/lib/auth-context";
import { formatAppVersion } from "@/lib/version";
import { useReaderOptions } from "@/hooks/useReaderOptions";
import { getReaderPreferences, saveReaderPreference } from "@/api/readerAssets";
import { isPageMode, loadWebNovelPageMode, type PageMode } from "@/components/reader/text-reader-themes";
import { defaultReaderOptions } from "@/types/reader";
import communityQr from "@/assets/about/nowen-lab-wechat.jpg";
import qqGroupQr from "@/assets/about/nowen-qq-group.png";
import wechatSponsorQr from "@/assets/about/wechat-sponsor.jpg";
import alipaySponsorQr from "@/assets/about/alipay-sponsor.png";
import dynamic from "next/dynamic";
import { appPath } from "@/lib/base-path";
import { PageHeader } from "@/components/PageHeader";
import SearchIconButton from "@/components/SearchIconButton";
import ModalDialog from "@/components/ModalDialog";
import SiteLogo from "@/components/SiteLogo";
import { copyText } from "@/lib/clipboard";
import {
  FALLBACK_CONTRIBUTORS,
  GITHUB_CONTRIBUTORS_PAGE_URL,
  fetchContributors,
  type Contributor,
} from "@/api/releases";

/* ── 懒加载面板 ── */
const LoadingSkeleton = () => (
  <div className="space-y-4 p-2">
    <div className="h-6 w-40 animate-pulse rounded-lg bg-card" />
    <div className="h-32 animate-pulse rounded-lg bg-card" />
    <div className="h-48 animate-pulse rounded-lg bg-card" />
    <div className="h-24 animate-pulse rounded-lg bg-card" />
  </div>
);

const SiteSettingsPanel = dynamic(
  () => import("@/components/SiteSettingsPanel").then((mod) => mod.SiteSettingsPanel),
  { loading: LoadingSkeleton }
);

const AISettingsPanel = dynamic(
  () => import("@/components/AISettingsPanel").then((mod) => mod.AISettingsPanel),
  { loading: LoadingSkeleton }
);

const ScanRulesPanel = dynamic(
  () => import("@/components/ScanRulesPanel").then((mod) => mod.ScanRulesPanel),
  { loading: LoadingSkeleton }
);

const UserManagementPanel = dynamic(
  () => import("@/components/UserManagementPanel").then((mod) => mod.UserManagementPanel),
  { loading: LoadingSkeleton }
);

const AccountPanel = dynamic(
  () => import("@/components/AccountPanel").then((mod) => mod.AccountPanel),
  { loading: LoadingSkeleton }
);

const LibraryManagementPanel = dynamic(
  () => import("@/components/LibraryManagementPanel").then((mod) => mod.LibraryManagementPanel),
  { loading: LoadingSkeleton }
);

const UserGroupManagementPanel = dynamic(
  () => import("@/components/UserGroupManagementPanel").then((mod) => mod.default),
  { loading: LoadingSkeleton }
);

const NASDiagnosticsPanel = dynamic(
  () => import("@/components/NASDiagnosticsPanel").then((mod) => mod.default),
  { loading: LoadingSkeleton }
);

const TtsSettingsPanel = dynamic(
  () => import("@/components/settings/TtsSettingsPanel").then((mod) => mod.TtsSettingsPanel),
  { loading: LoadingSkeleton }
);

const NowenEcosystemPanel = dynamic(
  () => import("@/components/settings/NowenEcosystemPanel").then((mod) => mod.NowenEcosystemPanel),
  { loading: LoadingSkeleton }
);

const DownloadPanel = dynamic(
  () => import("@/components/settings/DownloadPanel").then((mod) => mod.DownloadPanel),
  { loading: LoadingSkeleton }
);

/* ── 类型 ── */
type SettingsTab =
  | "account"
  | "site"
  | "ai"
  | "scan-rules"
  | "users"
  | "libraries"
  | "user-groups"
  | "diagnostics"
  | "reader"
  | "tts"
  | "download"
  | "ecosystem"
  | "about";

interface TabDef {
  id: SettingsTab;
  label: string;
  icon: React.ReactNode;
  desc?: string;
  keywords?: string[];
}

interface TabGroup {
  title: string;
  tabs: TabDef[];
}

/* ── 搜索匹配 ── */
function matchesSearch(tab: TabDef, groupTitle: string, query: string): boolean {
  const q = query.toLowerCase();
  if (tab.label.toLowerCase().includes(q)) return true;
  if (tab.desc?.toLowerCase().includes(q)) return true;
  if (groupTitle.toLowerCase().includes(q)) return true;
  if (tab.keywords?.some((k) => k.toLowerCase().includes(q))) return true;
  return false;
}

/* ── 主页面 ── */
export default function SettingsPage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const t = useTranslation();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";

  const validTabs: SettingsTab[] = [
    "account",
    "reader",
    "tts",
    ...(isAdmin
      ? ["site" as const, "ai" as const, "scan-rules" as const, "users" as const, "libraries" as const, "user-groups" as const, "diagnostics" as const]
      : []),
    "download",
    "ecosystem",
    "about",
  ];

  const tabFromUrl = searchParams.get("tab") as SettingsTab | null;
  const [activeTab, setActiveTab] = useState<SettingsTab>(
    tabFromUrl && validTabs.includes(tabFromUrl)
      ? tabFromUrl
      : "account"
  );
  const [mobileDetailOpen, setMobileDetailOpen] = useState(
    Boolean(tabFromUrl && validTabs.includes(tabFromUrl))
  );
  const [searchQuery, setSearchQuery] = useState("");
  const [contentKey, setContentKey] = useState(0);
  const [isTransitioning, setIsTransitioning] = useState(false);

  useEffect(() => {
    if (!tabFromUrl) return;
    if (validTabs.includes(tabFromUrl)) {
      setActiveTab(tabFromUrl);
      setMobileDetailOpen(true);
    }
  }, [isAdmin, router, tabFromUrl]);

  /* ── Tab 定义 ── */
  const groups: TabGroup[] = [
    {
      title: t.settings.groupPersonal,
      tabs: [
        { id: "account", label: t.settings.tabAccount, icon: <UserCog className="h-[18px] w-[18px]" />, desc: t.settings.tabAccountDesc, keywords: ["密码", "昵称", "password", "profile", "密碼", "帳號", "アカウント"] },
        { id: "reader", label: t.settings.tabReader, icon: <Eye className="h-[18px] w-[18px]" />, desc: t.settings.tabReaderDesc, keywords: ["reader", "reading", "page", "zoom", "direction", "animation", "progress", "novel", "scroll", "阅读器", "阅读", "漫画", "小说", "滚动", "长条", "方向", "缩放", "翻页", "模式", "进度", "隐私", "成人", "封面", "语言", "中文", "英文", "繁体", "日语", "繁體", "日本語", "language"] },
        { id: "tts", label: t.settings.tabTts, icon: <Headphones className="h-[18px] w-[18px]" />, desc: isAdmin ? t.settings.tabTtsDescAdmin : t.settings.tabTtsDesc, keywords: ["听书", "朗读", "语音", "配音", "音色", "多角色", "试听", "TTS", "tts", "speech", "voice", "Edge", "OpenAI", "CosyVoice", "聽書", "読み上げ"] },
      ],
    },
    {
      title: t.settings.groupSite,
      tabs: [
        ...(isAdmin
          ? [
              { id: "site" as const, label: t.settings.tabSite, icon: <Globe className="h-[18px] w-[18px]" />, desc: t.settings.tabSiteDesc, keywords: ["站点", "名称", "图标", "识别", "电子书", "缩略图", "刮削", "元数据", "默认语言", "site", "站點", "サイト"] },
            ]
          : []),
      ],
    },
    {
      title: t.settings.groupLibraryAccess,
      tabs: [
        ...(isAdmin
          ? [
              { id: "libraries" as const, label: t.settings.tabLibraries, icon: <BookOpen className="h-[18px] w-[18px]" />, desc: t.settings.tabLibrariesDesc, keywords: ["书库", "目录", "权限", "library", "書庫", "ライブラリ"] },
              { id: "users" as const, label: t.settings.tabUsers, icon: <Users className="h-[18px] w-[18px]" />, desc: t.settings.tabUsersDesc, keywords: ["用户", "账号", "角色", "user", "role", "使用者", "ユーザー"] },
              { id: "user-groups" as const, label: t.settings.tabUserGroups, icon: <Users className="h-[18px] w-[18px]" />, desc: t.settings.tabUserGroupsDesc, keywords: ["权限组", "用户组", "权限", "group", "權限群組", "グループ"] },
            ]
          : []),
      ],
    },
    {
      title: t.settings.groupAutomation,
      tabs: [
        ...(isAdmin
          ? [
              { id: "ai" as const, label: t.settings.tabAi, icon: <Brain className="h-[18px] w-[18px]" />, desc: t.settings.tabAiDesc, keywords: ["AI", "模型", "服务", "连接", "云端", "本地", "llama", "用量"] },
              { id: "scan-rules" as const, label: t.settings.tabScanRules, icon: <Wand2 className="h-[18px] w-[18px]" />, desc: t.settings.tabScanRulesDesc, keywords: ["扫描", "规则", "归类", "目录", "硬链接", "过滤", "scan", "rules", "掃描", "スキャン"] },
            ]
          : []),
      ],
    },
    {
      title: t.settings.groupSystem,
      tabs: [
        ...(isAdmin
          ? [
              { id: "diagnostics" as const, label: t.settings.tabDiagnostics, icon: <Shield className="h-[18px] w-[18px]" />, desc: t.settings.tabDiagnosticsDesc, keywords: ["诊断", "检查", "权限", "diagnostics", "診斷", "診断"] },
            ]
          : []),
        {
          id: "download",
          label: t.download?.navTitle || "客户端下载",
          icon: <Download className="h-[18px] w-[18px]" />,
          desc: t.download?.navDesc || "移动端、桌面端与 Docker 部署",
          keywords: ["下载", "客户端", "客户端下载", "安卓", "手机", "apk", "android", "ios", "windows", "macos", "linux", "fpk", "docker", "download", "client", "app", "下載", "ダウンロード"],
        },
        {
          id: "ecosystem",
          label: t.ecosystem.title,
          icon: <LayoutGrid className="h-[18px] w-[18px]" />,
          desc: t.ecosystem.navDescription,
          keywords: ["生态", "弄文笔记", "弄文影视", "弄文书签", "微信小程序", "ecosystem", "note", "video", "bookmark", "wechat", "mini program"],
        },
        { id: "about", label: t.settings?.about || "关于", icon: <Info className="h-[18px] w-[18px]" />, desc: t.settings?.aboutDesc || "版本与项目信息", keywords: ["关于", "版本", "官网", "推特", "贡献者", "貢獻者", "コントリビューター", "twitter", "x", "NowenLabs", "contributors", "about", "version", "website", "關於"] },
      ],
    },
  ];

  const allTabs = groups.flatMap((g) => g.tabs);
  const currentTab = allTabs.find((tab) => tab.id === activeTab);
  const isFullWidthTab = activeTab === "libraries";

  /* ── 搜索过滤 ── */
  const filteredGroups = useMemo(() => {
    return groups
      .map((group) => ({
        ...group,
        tabs: group.tabs.filter(
          (tab) =>
            validTabs.includes(tab.id) &&
            (!searchQuery.trim() || matchesSearch(tab, group.title, searchQuery))
        ),
      }))
      .filter((group) => group.tabs.length > 0);
  }, [groups, searchQuery, validTabs]);

  const hasSearchResults = filteredGroups.some((g) => g.tabs.length > 0);

  /* ── Tab 切换动画 ── */
  const switchTab = useCallback(
    (tabId: SettingsTab, openMobileDetail = false) => {
      router.replace(`/settings?tab=${tabId}`);
      setSearchQuery("");
      if (openMobileDetail) setMobileDetailOpen(true);
      if (tabId === activeTab) return;
      setIsTransitioning(true);
      setContentKey((k) => k + 1);
      requestAnimationFrame(() => {
        setActiveTab(tabId);
        requestAnimationFrame(() => {
          setIsTransitioning(false);
        });
      });
    },
    [activeTab, router]
  );

  const activePanel = (
    <div
      key={contentKey}
      className={`transition-all duration-200 ease-out ${
        isTransitioning ? "translate-y-1 opacity-0" : "translate-y-0 opacity-100"
      }`}
    >
      {activeTab === "account" && <AccountPanel />}
      {activeTab === "site" && <SiteSettingsPanel />}
      {activeTab === "ai" && <AISettingsPanel />}
      {activeTab === "scan-rules" && <ScanRulesPanel />}
      {activeTab === "users" && <UserManagementPanel />}
      {activeTab === "libraries" && <LibraryManagementPanel />}
      {activeTab === "user-groups" && <UserGroupManagementPanel />}
      {activeTab === "diagnostics" && <NASDiagnosticsPanel />}
      {activeTab === "reader" && <ReaderPreferencesPanel />}
      {activeTab === "tts" && <TtsSettingsPanel />}
      {activeTab === "download" && <DownloadPanel />}
      {activeTab === "ecosystem" && <NowenEcosystemPanel />}
      {activeTab === "about" && <AboutPanel />}
    </div>
  );

  const searchResultTabs = filteredGroups.flatMap((group) =>
    group.tabs.map((tab) => ({ ...tab, groupTitle: group.title }))
  );

  const displayedPanel = searchQuery.trim() ? (
    <div className="max-w-2xl space-y-4">
      <div>
        <h2 className="text-base font-semibold text-foreground">{t.settings.searchResults}</h2>
        <p className="mt-1 text-sm text-muted">
          {searchResultTabs.length > 0
            ? t.settings.searchResultCount.replace("{count}", String(searchResultTabs.length))
            : t.settings.noSearchResults}
        </p>
      </div>
      {searchResultTabs.length > 0 ? (
        <div className="overflow-hidden rounded-lg border border-border bg-card">
          {searchResultTabs.map((tab, index) => (
            <button
              key={tab.id}
              type="button"
              onClick={() => switchTab(tab.id)}
              className={`flex min-h-16 w-full items-center gap-3 px-4 text-left transition-colors hover:bg-card-hover ${index > 0 ? "border-t border-border" : ""}`}
            >
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-background text-accent">{tab.icon}</span>
              <span className="min-w-0 flex-1">
                <span className="block text-xs text-muted">{tab.groupTitle}</span>
                <span className="block text-sm font-medium text-foreground">{tab.label}</span>
                {tab.desc && <span className="block text-xs text-muted">{tab.desc}</span>}
              </span>
              <ChevronRight className="h-4 w-4 shrink-0 text-muted" />
            </button>
          ))}
        </div>
      ) : (
        <div className="rounded-lg border border-dashed border-border px-6 py-12 text-center text-sm text-muted">
          {t.common.tryDifferentKeywords}
        </div>
      )}
    </div>
  ) : activePanel;

  return (
    <>
      <PageHeader
        title={t.settings?.title || "设置"}
        description={t.settings.tabAccountDesc}
        icon={SettingsIcon}
        actions={<SearchIconButton query={searchQuery} onChange={setSearchQuery}
          label={t.settings.searchPlaceholder} inputLabel={t.settings.searchPlaceholder} placeholder={t.settings.searchPlaceholder} />}
      />

      <section className="sm:hidden">
        {!mobileDetailOpen ? (
          <div className="space-y-5 px-4 py-4">
            {filteredGroups.map((group) => (
              <section key={group.title}>
                <h2 className="mb-2 px-1 text-xs font-semibold text-muted">{group.title}</h2>
                <div className="overflow-hidden rounded-lg border border-border bg-card">
                  {group.tabs
                    .filter((tab) => validTabs.includes(tab.id))
                    .map((tab, index) => (
                      <button
                        key={tab.id}
                        type="button"
                        onClick={() => switchTab(tab.id, true)}
                        className={`flex min-h-14 w-full items-center gap-3 px-3 py-2.5 text-left transition-colors hover:bg-card-hover ${
                          index > 0 ? "border-t border-border/70" : ""
                        }`}
                      >
                        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-background text-accent">
                          {tab.icon}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block text-sm font-medium text-foreground">{tab.label}</span>
                          {tab.desc && <span className="mt-0.5 block truncate text-xs text-muted">{tab.desc}</span>}
                        </span>
                        <ChevronRight className="h-4 w-4 shrink-0 text-muted" />
                      </button>
                    ))}
                </div>
              </section>
            ))}
            {searchQuery && !hasSearchResults && (
              <div className="py-10 text-center text-sm text-muted">{t.settings.noSearchResults}</div>
            )}
          </div>
        ) : (
          <div>
            <div className="ambient-topbar sticky top-0 z-30 flex min-h-14 items-center gap-3 border-b border-border px-3">
              <button
                type="button"
                onClick={() => {
                  setMobileDetailOpen(false);
                  setSearchQuery("");
                  router.replace("/settings");
                }}
                aria-label={t.settings.backToSettings}
                className="flex h-10 w-10 items-center justify-center rounded-lg text-muted transition-colors hover:bg-card hover:text-foreground"
              >
                <ArrowLeft className="h-5 w-5" />
              </button>
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-card text-accent">
                {currentTab?.icon}
              </span>
              <h2 className="min-w-0 flex-1 truncate text-base font-semibold text-foreground">
                {currentTab?.label}
              </h2>
            </div>
            <div className="p-4">{displayedPanel}</div>
          </div>
        )}
      </section>

      <div
        className={`mx-auto hidden sm:flex ${
          isFullWidthTab ? "max-w-[1760px]" : "max-w-5xl"
        } transition-all duration-300`}
      >
        <aside className="sticky top-16 flex h-[calc(100dvh-4rem)] w-60 flex-shrink-0 flex-col gap-1 overflow-y-auto border-r border-border p-3">
          {filteredGroups.map((group, gi) => (
            <div key={gi} className={gi > 0 ? "mt-4" : ""}>
              <div className="flex items-center gap-2 px-3 mb-1.5">
                <span className="text-xs font-semibold text-muted">
                  {group.title}
                </span>
                <div className="h-px flex-1 bg-border" />
              </div>
              {group.tabs
                .filter((tab) => validTabs.includes(tab.id))
                .map((tab) => {
                  const isActive = activeTab === tab.id;
                  return (
                    <button
                      key={tab.id}
                      onClick={() => switchTab(tab.id)}
                      className={`group relative flex min-h-12 w-full items-center gap-3 rounded-lg px-3 py-2 text-left transition-colors ${
                        isActive
                          ? "bg-accent/10 text-accent"
                          : "text-muted hover:bg-card-hover hover:text-foreground"
                      }`}
                    >
                      <div
                        className={`absolute left-0 top-1/2 w-[3px] -translate-y-1/2 rounded-r-full bg-accent transition-all duration-200 ${
                          isActive ? "h-5 opacity-100" : "h-0 opacity-0"
                        }`}
                      />
                      <span
                        className={`flex h-8 w-8 items-center justify-center rounded-lg transition-colors ${
                          isActive
                            ? "bg-accent/15 text-accent"
                            : "bg-card text-muted group-hover:bg-card-hover group-hover:text-foreground"
                        }`}
                      >
                        {tab.icon}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className={`text-sm font-medium truncate ${isActive ? "text-accent" : ""}`}>
                          {tab.label}
                        </div>
                        {tab.desc && (
                          <div className="mt-0.5 truncate text-xs leading-tight text-muted">
                            {tab.desc}
                          </div>
                        )}
                      </div>
                    </button>
                  );
                })}
            </div>
          ))}
          {/* Search empty state */}
          {searchQuery && !hasSearchResults && (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <Search className="h-8 w-8 text-muted/20 mb-2" />
              <p className="text-sm text-muted/50">{t.settings.noSearchResults}</p>
              <button
                onClick={() => setSearchQuery("")}
                className="mt-2 min-h-10 text-xs text-accent transition-colors hover:underline"
              >
                {t.common.cancel}
              </button>
            </div>
          )}
        </aside>

        <main className="min-h-[calc(100dvh-4rem)] min-w-0 flex-1">
          <div className={`p-4 sm:p-8 ${isFullWidthTab ? "" : "max-w-3xl"}`}>
            {displayedPanel}
          </div>
        </main>
      </div>
    </>
  );
}
/* ── Reader Preferences Panel ── */
function ReaderPreferencesPanel() {
  const t = useTranslation();
  const { user } = useAuth();
  const { options, updateOptions, loaded } = useReaderOptions();
  const { locale, setLocale } = useLocale();
  const [resetConfirm, setResetConfirm] = useState(false);
  const remoteGlobalNovelRef = useRef<Record<string, unknown>>({});
  const [novelPageMode, setNovelPageMode] = useState<PageMode>(loadWebNovelPageMode);
  const [privacyEnabled, setPrivacyEnabled] = useState(() =>
    typeof window !== "undefined" && localStorage.getItem("privacy:enabled") === "true"
  );
  const [blurNSFW, setBlurNSFW] = useState(() => {
    if (typeof window === "undefined") return true;
    return localStorage.getItem("privacy:blurNSFW") !== "false";
  });

  useEffect(() => {
    if (!user?.id) return;
    let cancelled = false;
    void getReaderPreferences()
      .then((res) => {
        if (cancelled) return;
        const remote = res.globalNovel && typeof res.globalNovel === "object" ? res.globalNovel : {};
        remoteGlobalNovelRef.current = { ...remote };
        if (isPageMode(remote.webPageMode)) {
          setNovelPageMode(remote.webPageMode);
          try {
            localStorage.setItem("textReaderPageMode", remote.webPageMode);
            localStorage.setItem("nowen-reader:web-novel-pagemode-v2", "1");
          } catch {
            // ignore storage errors
          }
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [user?.id]);

  const handleNovelPageModeChange = (val: PageMode) => {
    setNovelPageMode(val);
    try {
      localStorage.setItem("textReaderPageMode", val);
      localStorage.setItem("nowen-reader:web-novel-pagemode-v2", "1");
    } catch {
      // ignore storage errors
    }
    if (user?.id) {
      const nextPayload = { ...remoteGlobalNovelRef.current, webPageMode: val };
      remoteGlobalNovelRef.current = nextPayload;
      void saveReaderPreference("global_novel", nextPayload).catch(() => {});
    }
  };

  // Derive UI state from real ReaderOptions
  const modeUI = options.infiniteScroll ? "webtoon" : options.mode;
  const directionUI = options.direction === "rtl" ? "rtl" : "ltr";
  const zoomUI = options.fitMode === "width" ? "fit-width" : options.fitMode === "height" ? "fit-height" : "original";

  const handleModeChange = (val: string) => {
    if (val === "webtoon") updateOptions({ mode: "webtoon", direction: "ttb", infiniteScroll: true });
    else updateOptions({ mode: val as "single" | "double", direction: options.direction === "rtl" ? "rtl" : "ltr", infiniteScroll: false });
  };

  const handleDirectionChange = (val: string) => {
    updateOptions({ direction: val === "rtl" ? "rtl" : "ltr" });
  };

  const handleZoomChange = (val: string) => {
    if (val === "fit-width") updateOptions({ fitMode: "width" });
    else if (val === "fit-height") updateOptions({ fitMode: "height" });
    else if (val === "original") updateOptions({ fitMode: "container", containerWidth: "100%" });
  };

  const handleResetDefaults = () => {
    if (!resetConfirm) {
      setResetConfirm(true);
      return;
    }
    updateOptions({ ...defaultReaderOptions });
    handleNovelPageModeChange("scroll");
    setResetConfirm(false);
  };

  const togglePrivacy = () => {
    const next = !privacyEnabled;
    setPrivacyEnabled(next);
    localStorage.setItem("privacy:enabled", String(next));
  };

  const toggleBlur = () => {
    const next = !blurNSFW;
    setBlurNSFW(next);
    localStorage.setItem("privacy:blurNSFW", String(next));
  };

  if (!loaded) {
    return (
      <div className="space-y-4 p-2">
        <div className="h-24 animate-pulse rounded-lg bg-card" />
        <div className="h-48 animate-pulse rounded-lg bg-card" />
      </div>
    );
  }

  return (
    <div className="space-y-5 max-w-2xl">
      <div className="rounded-lg border border-border bg-card p-5 sm:p-6">
        <div className="flex items-center gap-3">
          <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent/10 text-accent">
            <Eye className="h-4 w-4" />
          </span>
          <div>
            <h2 className="text-base font-semibold text-foreground">{t.settings.readerPrefsTitle}</h2>
            <p className="text-xs text-muted">{t.settings.readerPrefsDesc}</p>
          </div>
        </div>
      </div>

      <div className="overflow-hidden rounded-lg border border-border bg-card">
        <div className="divide-y divide-border/25">
          <div id="reader-mode" className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.comicMode}</div>
              <div className="text-xs text-muted">{t.settings.comicModeDesc}</div>
            </div>
            <select value={modeUI} onChange={(e) => handleModeChange(e.target.value)} className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none focus:border-accent/40 sm:w-56">
              <option value="single">{t.siteSettings.modeSingle}</option>
              <option value="double">{t.siteSettings.modeDouble}</option>
              <option value="webtoon">{t.siteSettings.modeWebtoon}</option>
            </select>
          </div>

          <div id="novel-page-mode" className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.novelMode}</div>
              <div className="text-xs text-muted">{t.settings.novelModeDesc}</div>
            </div>
            <select
              value={novelPageMode}
              onChange={(e) => {
                if (isPageMode(e.target.value)) handleNovelPageModeChange(e.target.value);
              }}
              className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none focus:border-accent/40 sm:w-56"
            >
              <option value="scroll">{t.settings.novelScroll}</option>
              <option value="swipe">{t.settings.novelSwipe}</option>
              <option value="realistic">{t.settings.novelRealistic}</option>
            </select>
          </div>

          {/* Direction */}
          <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.comicDirection}</div>
              <div className="text-xs text-muted">{t.settings.comicDirectionDesc}</div>
            </div>
            <select
              value={directionUI}
              disabled={modeUI === "webtoon"}
              onChange={(e) => handleDirectionChange(e.target.value)}
              className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none focus:border-accent/40 disabled:opacity-50 sm:w-56"
            >
              <option value="ltr">{t.readerOptions.ltr}</option>
              <option value="rtl">{t.readerOptions.rtl}</option>
            </select>
          </div>

          {/* Zoom */}
          <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.comicZoom}</div>
              <div className="text-xs text-muted">{t.settings.comicZoomDesc}</div>
            </div>
            <select
              value={zoomUI}
              onChange={(e) => handleZoomChange(e.target.value)}
              className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none focus:border-accent/40 sm:w-56"
            >
              <option value="fit-width">{t.settings.zoomFitWidth}</option>
              <option value="fit-height">{t.settings.zoomFitHeight}</option>
              <option value="original">{t.settings.zoomOriginal}</option>
            </select>
          </div>

          {/* Page flip effect */}
          <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.pageFlipEffect}</div>
              <div className="text-xs text-muted">{t.settings.pageFlipEffectDesc}</div>
            </div>
            <select
              value={options.pageFlipEffect}
              onChange={(e) => updateOptions({ pageFlipEffect: e.target.value as "none" | "realistic" })}
              className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none transition-colors focus:border-accent/50 sm:w-56"
            >
              <option value="none">{t.settings.flipOff}</option>
              <option value="realistic">{t.settings.flipRealistic}</option>
            </select>
          </div>

          {options.pageFlipEffect === "realistic" && (
            <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
              <div>
                <div className="text-sm font-medium text-foreground">{t.settings.pageFlipSound}</div>
                <div className="text-xs text-muted">{t.settings.pageFlipSoundDesc}</div>
              </div>
              <button
                type="button"
                role="switch"
                aria-label={t.settings.pageFlipSound}
                aria-checked={options.pageFlipSound ?? true}
                onClick={() => updateOptions({ pageFlipSound: !(options.pageFlipSound ?? true) })}
                className={`relative h-6 w-11 shrink-0 rounded-full transition-colors ${(options.pageFlipSound ?? true) ? "bg-accent" : "bg-muted/30"}`}
              >
                <span className={`block h-5 w-5 rounded-full bg-white shadow transition-transform ${(options.pageFlipSound ?? true) ? "translate-x-5" : "translate-x-0.5"}`} />
              </button>
            </div>
          )}

          {/* Toggle: progress tracking */}
          {[
            { label: t.settings.autoProgress, desc: t.settings.autoProgressDesc, checked: options.progressTracking, onChange: (v: boolean) => updateOptions({ progressTracking: v }) },
          ].map((item) => (
            <div key={item.label} className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
              <div>
                <div className="text-sm font-medium text-foreground">{item.label}</div>
                <div className="text-xs text-muted">{item.desc}</div>
              </div>
              <button
                type="button"
                role="switch"
                aria-label={item.label}
                aria-checked={item.checked}
                onClick={() => item.onChange(!item.checked)}
                className={`relative h-6 w-11 flex-shrink-0 rounded-full transition-colors ${item.checked ? "bg-accent" : "bg-muted/40"}`}
              >
                <span
                  aria-hidden
                  className={`absolute top-0.5 left-0.5 h-5 w-5 rounded-full bg-white shadow-sm transition-transform ${item.checked ? "translate-x-5" : "translate-x-0"}`}
                />
              </button>
            </div>
          ))}

          <div id="display-language" className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.displayLanguage}</div>
              <div className="text-xs text-muted">{t.settings.displayLanguageDesc}</div>
            </div>
            <select
              value={locale}
              onChange={(e) => setLocale(e.target.value as Locale)}
              className="h-9 w-full rounded-lg border border-border/50 bg-card/60 px-3 text-sm outline-none focus:border-accent/40 sm:w-56"
            >
              {SUPPORTED_LOCALES.map((opt) => (
                <option key={opt.code} value={opt.code}>
                  {opt.label}
                </option>
              ))}
            </select>
          </div>

          <div id="privacy-mode" className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div>
              <div className="text-sm font-medium text-foreground">{t.settings.privacyMode}</div>
              <div className="text-xs text-muted">{t.settings.privacyModeDesc}</div>
            </div>
            <button type="button" role="switch" aria-label={t.settings.privacyMode} aria-checked={privacyEnabled} onClick={togglePrivacy} className={`relative h-6 w-11 shrink-0 rounded-full transition-colors ${privacyEnabled ? "bg-accent" : "bg-muted/40"}`}>
              <span aria-hidden className={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full bg-white transition-transform ${privacyEnabled ? "translate-x-5" : "translate-x-0"}`} />
            </button>
          </div>

          {privacyEnabled && (
            <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
              <div>
                <div className="text-sm font-medium text-foreground">{t.settings.blurNsfw}</div>
                <div className="text-xs text-muted">{t.settings.blurNsfwDesc}</div>
              </div>
              <button type="button" role="switch" aria-label={t.settings.blurNsfw} aria-checked={blurNSFW} onClick={toggleBlur} className={`relative h-6 w-11 shrink-0 rounded-full transition-colors ${blurNSFW ? "bg-accent" : "bg-muted/40"}`}>
                <span aria-hidden className={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full bg-white transition-transform ${blurNSFW ? "translate-x-5" : "translate-x-0"}`} />
              </button>
            </div>
          )}

          {/* Reset button */}
          <div className="p-4 flex items-center gap-2">
            <button
              onClick={handleResetDefaults}
              className={`inline-flex min-h-10 items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-colors ${
                resetConfirm
                  ? "bg-red-500/10 text-red-500 hover:bg-red-500/20"
                  : "border border-border/40 text-muted hover:text-foreground hover:bg-card-hover"
              }`}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {resetConfirm ? t.settings.confirmResetDefaults : t.settings.resetDefaults}
            </button>
            {resetConfirm && (
              <button onClick={() => setResetConfirm(false)} className="text-xs text-muted hover:text-foreground">{t.common.cancel}</button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
/* ── About Panel ── */
/* ═══════════════════════════════════════════
   About Panel — 品牌展示卡 + 技术栈 + 社区与支持
   ═══════════════════════════════════════════ */
function formatCompactUptime(uptime: string): string {
  return uptime.replace(/(\d+)\.\d+s$/, "$1s");
}

function ContributorAvatar({ login, avatarUrl }: { login: string; avatarUrl: string }) {
  const [failed, setFailed] = useState(false);
  const src = avatarUrl ? `${avatarUrl}${avatarUrl.includes("?") ? "&" : "?"}s=64` : "";

  if (!src || failed) {
    return (
      <span
        aria-hidden="true"
        className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accent/15 text-[11px] font-semibold uppercase text-accent"
      >
        {login.slice(0, 1)}
      </span>
    );
  }

  return (
    <img
      src={src}
      alt={login}
      className="h-6 w-6 shrink-0 rounded-full bg-background object-cover"
      loading="lazy"
      draggable={false}
      onError={() => setFailed(true)}
    />
  );
}

function AboutPanel() {
  const t = useTranslation();
  const feedbackEmail = "nowenlab@qq.com";
  const feedbackQqGroupNumber = "1093473044";
  const feedbackMailto = `mailto:${feedbackEmail}?subject=${encodeURIComponent("[NowenReader 反馈]")}`;
  const releaseUrl = "https://github.com/cropflre/nowen-reader/releases";
  const [showSponsor, setShowSponsor] = useState(false);
  const [qqCopied, setQqCopied] = useState(false);
  const [qrPreview, setQrPreview] = useState<{ src: string; title: string; subtitle?: string } | null>(null);
  const [contributors, setContributors] = useState<Contributor[]>([...FALLBACK_CONTRIBUTORS]);
  const [versionInfo, setVersionInfo] = useState<{ version: string; uptime: string; runtime?: { go: string; os: string; arch: string; cpus: number; goroutines: number; memoryMB: number } } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetch(apiPath("/api/health"), { signal: controller.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`health request failed: ${res.status}`);
        return res.json();
      })
      .then((data) => setVersionInfo(data))
      .catch((error) => {
        if (controller.signal.aborted) return;
        console.error("[AboutPanel] Failed to load version info:", error);
      });

    void fetchContributors(controller.signal)
      .then((list) => {
        if (!controller.signal.aborted && list.length > 0) {
          setContributors(list);
        }
      })
      .catch(() => {});

    return () => controller.abort();
  }, []);

  const handleCopyQq = async () => {
    try {
      await copyText(feedbackQqGroupNumber);
      setQqCopied(true);
      window.setTimeout(() => setQqCopied(false), 1800);
    } catch {
      // ignore clipboard failures
    }
  };

  const techStack = [
    { icon: <Server className="h-3.5 w-3.5" />, label: "Backend", value: "Go (Gin)" },
    { icon: <Monitor className="h-3.5 w-3.5" />, label: "Frontend", value: "Vite + React 19" },
    { icon: <Database className="h-3.5 w-3.5" />, label: "Database", value: "SQLite (WAL)" },
    { icon: <Sparkles className="h-3.5 w-3.5" />, label: "AI", value: "OpenAI / 国内大模型" },
    { icon: <FileText className="h-3.5 w-3.5" />, label: "Comics", value: "ZIP/CBZ/RAR/CBR/7Z/PDF/AZW3" },
    { icon: <BookOpen className="h-3.5 w-3.5" />, label: "Novels", value: "TXT/EPUB/MOBI/AZW3" },
    { icon: <Globe className="h-3.5 w-3.5" />, label: "i18n", value: t.settings.aboutI18nLanguages, fullWidth: true },
  ];

  return (
    <div className="space-y-3.5 max-w-3xl">
      {/* 1. Brand Hero Card (compact horizontal header + unified official links bar) */}
      <div className="overflow-hidden rounded-xl border border-border bg-card p-4 sm:p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-center gap-3.5 min-w-0">
            <SiteLogo
              alt={t.auth.defaultSiteName}
              className="h-12 w-12 shrink-0 rounded-xl shadow-sm"
            />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-lg font-bold tracking-tight text-foreground">{t.auth.defaultSiteName}</h2>
                <span
                  className="inline-flex items-center gap-1 rounded-full bg-accent/12 px-2.5 py-0.5 font-mono text-[11px] font-medium text-accent"
                  title={t.settings.aboutCurrentVersion}
                >
                  <Sparkles className="h-2.5 w-2.5" />
                  {formatAppVersion(versionInfo?.version)}
                </span>
              </div>
              <p className="mt-0.5 text-xs text-muted">
                {t.settings?.aboutSlogan || "高性能自托管漫画 & 小说管理平台"}
              </p>
            </div>
          </div>

          {versionInfo && (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted sm:flex-col sm:items-end">
              {versionInfo.runtime && (
                <span className="font-mono text-muted">
                  {versionInfo.runtime.go} · {versionInfo.runtime.os}/{versionInfo.runtime.arch}
                </span>
              )}
              <div className="flex items-center gap-2.5 text-muted/80">
                <span className="inline-flex items-center gap-1 tabular-nums">
                  <Server className="h-3 w-3" />
                  {t.settings.aboutUptime}: {formatCompactUptime(versionInfo.uptime)}
                </span>
                {versionInfo.runtime && (
                  <span className="inline-flex items-center gap-1 tabular-nums">
                    <HardDrive className="h-3 w-3" />
                    {versionInfo.runtime.memoryMB} MB
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {/* 快捷官方直达入口条 — 与 nowen-note 保持一致，并整合 GitHub 与 API Docs */}
        <div className="mt-3.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-border/60 pt-3">
          <a
            href="https://nowen.cn/"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted transition-colors hover:text-accent"
          >
            <Globe className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            {t.settings?.aboutWebsite || "Nowen 官网"}
            <ExternalLink className="h-[11px] w-[11px] shrink-0 opacity-70" aria-hidden="true" />
          </a>
          <a
            href="https://x.com/NowenLabs"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted transition-colors hover:text-accent"
          >
            <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className="shrink-0">
              <path d="M18.901 1.153h3.68l-8.04 9.19L24 22.846h-7.406l-5.8-7.584-6.64 7.584H.47l8.6-9.835L0 1.154h7.594l5.243 6.932 6.064-6.933ZM17.61 20.644h2.039L6.488 3.24H4.3l13.31 17.403Z" />
            </svg>
            {t.settings?.aboutOfficialX || "官方 X"} · @NowenLabs
            <ExternalLink className="h-[11px] w-[11px] shrink-0 opacity-70" aria-hidden="true" />
          </a>
          <a
            href="https://github.com/cropflre/nowen-reader"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted transition-colors hover:text-accent"
          >
            <Github className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            GitHub
            <ExternalLink className="h-[11px] w-[11px] shrink-0 opacity-70" aria-hidden="true" />
          </a>
          <a
            href={appPath("/api-doc.html")}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted transition-colors hover:text-accent"
          >
            <FileText className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            API Docs
            <ExternalLink className="h-[11px] w-[11px] shrink-0 opacity-70" aria-hidden="true" />
          </a>
        </div>
      </div>

      {/* 2. Compact 2-Column Tech Stack */}
      <div className="rounded-xl border border-border bg-card p-4">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-muted">
          {t.settings?.aboutTechStack || "技术栈"}
        </h3>
        <div className="mt-2.5 grid grid-cols-1 gap-2 sm:grid-cols-2">
          {techStack.map((item) => (
            <div
              key={item.label}
              className={`flex items-center gap-2.5 rounded-lg border border-border/50 bg-background/40 px-3 py-2 ${
                item.fullWidth ? "sm:col-span-2" : ""
              }`}
            >
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-accent/10 text-accent">
                {item.icon}
              </span>
              <span className="w-16 shrink-0 text-xs text-muted">{item.label}</span>
              <span className="min-w-0 truncate text-xs font-medium text-foreground" title={item.value}>
                {item.value}
              </span>
            </div>
          ))}
        </div>
      </div>

      {/* 3. Compact Contributors Card */}
      <div className="rounded-xl border border-border bg-card px-4 py-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-muted">
              {t.settings.aboutContributors}
            </h3>
            <span className="rounded-full bg-accent/12 px-2 py-0.5 font-mono text-[10px] font-semibold tabular-nums text-accent">
              {contributors.length}
            </span>
            <span className="text-xs text-muted/80">{t.settings.aboutContributorsDesc}</span>
          </div>
          <a
            href={GITHUB_CONTRIBUTORS_PAGE_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex shrink-0 items-center gap-1 text-xs text-muted transition-colors hover:text-accent"
          >
            {t.settings.aboutContributorsViewAll}
            <ExternalLink className="h-3 w-3 opacity-70" aria-hidden="true" />
          </a>
        </div>
        <div className="mt-2.5 flex flex-wrap items-center gap-2">
          {contributors.map((contributor) => (
            <a
              key={contributor.login}
              href={contributor.htmlUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-2 rounded-full border border-border/60 bg-background/50 py-1 pl-1 pr-2.5 text-xs transition-colors hover:border-accent/40 hover:bg-card-hover"
            >
              <ContributorAvatar login={contributor.login} avatarUrl={contributor.avatarUrl} />
              <span className="font-medium text-foreground">{contributor.login}</span>
              {contributor.contributions > 0 && (
                <span className="font-mono text-[10px] tabular-nums text-muted">
                  {contributor.contributions}
                </span>
              )}
            </a>
          ))}
        </div>
      </div>

      {/* 3. Changelog & Feedback — Side by Side */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <a
          href={releaseUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="group flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-3.5 text-left transition-colors hover:border-accent/40 hover:bg-card-hover/50"
        >
          <div className="flex min-w-0 items-center gap-3">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-accent/10 text-accent">
              <Sparkles className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <div className="text-sm font-medium text-foreground">{t.settings.aboutChangelog}</div>
              <div className="mt-0.5 truncate text-xs text-muted">{t.settings.aboutChangelogDesc}</div>
            </div>
          </div>
          <span className="inline-flex shrink-0 items-center gap-1 text-xs text-muted transition-colors group-hover:text-accent">
            {t.settings.aboutViewChangelog}
            <ExternalLink className="h-3 w-3" />
          </span>
        </a>

        <a
          href={feedbackMailto}
          className="group flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-3.5 text-left transition-colors hover:border-accent/40 hover:bg-card-hover/50"
        >
          <div className="flex min-w-0 items-center gap-3">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/10 text-sky-500">
              <Mail className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <div className="text-sm font-medium text-foreground">{t.settings.aboutFeedback}</div>
              <div className="mt-0.5 truncate text-xs text-muted">{feedbackEmail}</div>
            </div>
          </div>
          <span className="shrink-0 text-xs text-muted transition-colors group-hover:text-accent">
            {t.settings.aboutSendEmail}
          </span>
        </a>
      </div>

      {/* 4. Community QR Cards — Side by Side with Click-to-Zoom */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-3.5">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <Globe className="h-3.5 w-3.5" />
              </span>
              <span className="truncate text-sm font-medium text-foreground">{t.settings.aboutCommunityName}</span>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-muted">{t.settings.aboutCommunityDesc}</p>
          </div>
          <button
            type="button"
            onClick={() =>
              setQrPreview({
                src: communityQr,
                title: t.settings.aboutCommunityName,
                subtitle: t.settings.aboutCommunityDesc,
              })
            }
            aria-label={t.settings.aboutCommunityName}
            className="group relative shrink-0 cursor-zoom-in overflow-hidden rounded-lg border border-border/60 bg-white p-1"
          >
            <img
              src={communityQr}
              alt={t.settings.aboutCommunityName}
              className="h-20 w-20 object-contain transition-transform duration-200 group-hover:scale-105"
              loading="lazy"
              draggable={false}
            />
            <span className="absolute right-1 bottom-1 rounded bg-white/90 p-0.5 text-slate-600 shadow-2xs">
              <ZoomIn className="h-3 w-3" aria-hidden="true" />
            </span>
          </button>
        </div>

        <div className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-3.5">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-sky-500/10 text-sky-500">
                <Users className="h-3.5 w-3.5" />
              </span>
              <span className="truncate text-sm font-medium text-foreground">{t.settings.aboutQqGroup}</span>
            </div>
            <p className="mt-1.5 text-xs leading-relaxed text-muted">{t.settings.aboutQqGroupDesc}</p>
            <div className="mt-1.5 flex items-center gap-1.5">
              <span className="rounded bg-sky-500/10 px-1.5 py-0.5 font-mono text-[11px] font-medium text-sky-500">
                {t.settings.aboutQqGroupLabel}{feedbackQqGroupNumber}
              </span>
              <button
                type="button"
                onClick={() => void handleCopyQq()}
                aria-label={feedbackQqGroupNumber}
                className="inline-flex h-6 w-6 items-center justify-center rounded text-muted transition-colors hover:bg-card-hover hover:text-accent"
              >
                {qqCopied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
              </button>
            </div>
          </div>
          <button
            type="button"
            onClick={() =>
              setQrPreview({
                src: qqGroupQr,
                title: t.settings.aboutQqGroup,
                subtitle: `${t.settings.aboutQqGroupLabel}${feedbackQqGroupNumber}`,
              })
            }
            aria-label={`Nowen QQ ${feedbackQqGroupNumber}`}
            className="group relative shrink-0 cursor-zoom-in overflow-hidden rounded-lg border border-border/60 bg-white p-1"
          >
            <img
              src={qqGroupQr}
              alt={`Nowen QQ ${feedbackQqGroupNumber}`}
              className="h-20 w-20 object-contain transition-transform duration-200 group-hover:scale-105"
              loading="lazy"
              draggable={false}
            />
            <span className="absolute right-1 bottom-1 rounded bg-white/90 p-0.5 text-slate-600 shadow-2xs">
              <ZoomIn className="h-3 w-3" aria-hidden="true" />
            </span>
          </button>
        </div>
      </div>

      {/* 5. Compact Collapsible Sponsor Card */}
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <button
          type="button"
          onClick={() => setShowSponsor((current) => !current)}
          aria-expanded={showSponsor}
          aria-controls="about-sponsor-codes"
          className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-card-hover/50"
        >
          <div className="flex min-w-0 items-center gap-3">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-rose-500/10 text-rose-500">
              <Heart className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <div className="text-sm font-medium text-foreground">{t.settings.aboutSponsor}</div>
              <div className="truncate text-xs text-muted">{t.settings.aboutSponsorDesc}</div>
            </div>
          </div>
          <span className="inline-flex shrink-0 items-center gap-1 text-xs text-muted">
            {showSponsor ? t.settings.aboutHideSponsor : t.settings.aboutShowSponsor}
            <ChevronDown className={`h-3.5 w-3.5 transition-transform ${showSponsor ? "rotate-180" : ""}`} />
          </span>
        </button>
        {showSponsor && (
          <div id="about-sponsor-codes" className="grid gap-3 border-t border-border/40 bg-background/30 p-4 sm:grid-cols-2">
            <button
              type="button"
              onClick={() => setQrPreview({ src: wechatSponsorQr, title: t.settings.aboutWechatSponsor })}
              className="flex flex-col items-center gap-2 rounded-lg border border-border/50 bg-card p-3 cursor-zoom-in transition-colors hover:border-accent/40"
            >
              <img
                src={wechatSponsorQr}
                alt={t.settings.aboutWechatSponsor}
                className="h-36 w-36 rounded-lg bg-white object-contain p-1"
                loading="lazy"
                draggable={false}
              />
              <span className="text-xs font-medium text-foreground">{t.settings.aboutWechatSponsor}</span>
            </button>
            <button
              type="button"
              onClick={() => setQrPreview({ src: alipaySponsorQr, title: t.settings.aboutAlipaySponsor })}
              className="flex flex-col items-center gap-2 rounded-lg border border-border/50 bg-card p-3 cursor-zoom-in transition-colors hover:border-accent/40"
            >
              <img
                src={alipaySponsorQr}
                alt={t.settings.aboutAlipaySponsor}
                className="h-36 w-36 rounded-lg bg-white object-contain p-1"
                loading="lazy"
                draggable={false}
              />
              <span className="text-xs font-medium text-foreground">{t.settings.aboutAlipaySponsor}</span>
            </button>
          </div>
        )}
      </div>

      {/* Footer */}
      <p className="flex items-center justify-center gap-1 pt-0.5 text-center text-xs text-muted/60">
        Made with <Heart className="h-3 w-3 text-rose-400/70 fill-rose-400/70" /> by Nowen
      </p>

      {/* QR Code Lightbox */}
      <ModalDialog
        open={Boolean(qrPreview)}
        ariaLabel={qrPreview?.title || "QR"}
        onClose={() => setQrPreview(null)}
        className="w-80 max-w-[calc(100vw-2rem)]"
      >
        {qrPreview && (
          <div className="rounded-2xl border border-border bg-card p-4">
            <div className="mb-3 flex items-center justify-between gap-2">
              <p className="truncate font-semibold text-foreground">{qrPreview.title}</p>
              <button
                type="button"
                aria-label={t.common.close}
                onClick={() => setQrPreview(null)}
                className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-muted hover:bg-card-hover hover:text-foreground"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </button>
            </div>
            <img
              src={qrPreview.src}
              alt={qrPreview.title}
              className="aspect-square w-full rounded-xl bg-white object-contain p-2"
            />
            {qrPreview.subtitle && (
              <p className="mt-2.5 text-center text-xs text-muted">{qrPreview.subtitle}</p>
            )}
          </div>
        )}
      </ModalDialog>
    </div>
  );
}
