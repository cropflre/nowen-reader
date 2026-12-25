"use client";

import { useEffect, useMemo, useState } from "react";
import {
  Check,
  Container,
  Copy,
  Download,
  ExternalLink,
  HardDrive,
  Info,
  Laptop,
  Monitor,
  RefreshCw,
  Smartphone,
  Sparkles,
  Terminal,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { fetchLatestRelease, type ReleaseAsset } from "@/api/releases";
import { copyText } from "@/lib/clipboard";
import { useTranslation } from "@/lib/i18n";
import {
  DOCKER_RUN_COMMAND,
  GITHUB_RELEASE_URL,
  MIRROR_SOURCES,
  detectCurrentPlatform,
  formatFileSize,
  groupReleaseAssets,
  orderPlatforms,
  resolveDownloadUrl,
  type MirrorSource,
  type PlatformCategory,
} from "@/lib/release-downloads";

const PLATFORM_META: Record<
  PlatformCategory,
  {
    icon: LucideIcon;
    iconTone: string;
    accentBorder: string;
  }
> = {
  android: {
    icon: Smartphone,
    iconTone: "bg-emerald-500/15 text-emerald-500",
    accentBorder: "border-emerald-500/35",
  },
  ios: {
    icon: Smartphone,
    iconTone: "bg-fuchsia-500/15 text-fuchsia-500",
    accentBorder: "border-fuchsia-500/35",
  },
  windows: {
    icon: Monitor,
    iconTone: "bg-sky-500/15 text-sky-500",
    accentBorder: "border-sky-500/35",
  },
  macos: {
    icon: Laptop,
    iconTone: "bg-indigo-500/15 text-indigo-500",
    accentBorder: "border-indigo-500/35",
  },
  linux: {
    icon: Terminal,
    iconTone: "bg-amber-500/15 text-amber-500",
    accentBorder: "border-amber-500/35",
  },
  nas: {
    icon: HardDrive,
    iconTone: "bg-cyan-500/15 text-cyan-500",
    accentBorder: "border-cyan-500/35",
  },
  other: {
    icon: HardDrive,
    iconTone: "bg-accent/15 text-accent",
    accentBorder: "border-accent/35",
  },
};

export function DownloadPanel() {
  const { download: t } = useTranslation();
  const currentPlatform = useMemo(() => detectCurrentPlatform(), []);

  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState<string | null>(null);
  const [version, setVersion] = useState("");
  const [htmlUrl, setHtmlUrl] = useState("");
  const [assets, setAssets] = useState<ReleaseAsset[]>([]);
  const [reloadTick, setReloadTick] = useState(0);

  const [activeMirror, setActiveMirror] = useState<string>("");
  const [selectedPlatform, setSelectedPlatform] = useState<PlatformCategory | "all">("all");
  const [copiedDocker, setCopiedDocker] = useState(false);
  const [copiedLink, setCopiedLink] = useState<string | null>(null);
  const [copyStatusMsg, setCopyStatusMsg] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setErrMsg(null);

    fetchLatestRelease(controller.signal)
      .then((res) => {
        if (controller.signal.aborted) return;
        if (!res.available) {
          setErrMsg(res.reason || "unavailable");
          setAssets([]);
          return;
        }
        setVersion(res.version);
        setHtmlUrl(res.htmlUrl);
        setAssets(res.assets || []);
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        const message =
          err instanceof Error
            ? err.message
            : typeof err === "object" && err !== null && "message" in err
              ? String((err as { message?: unknown }).message)
              : String(err);
        setErrMsg(message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });

    return () => {
      controller.abort();
    };
  }, [reloadTick]);

  const grouped = useMemo(() => groupReleaseAssets(assets), [assets]);
  const orderedPlatforms = useMemo(() => orderPlatforms(grouped, currentPlatform), [grouped, currentPlatform]);
  const visiblePlatforms = useMemo(
    () => (selectedPlatform === "all" ? orderedPlatforms : orderedPlatforms.filter((p) => p === selectedPlatform)),
    [orderedPlatforms, selectedPlatform],
  );

  useEffect(() => {
    if (selectedPlatform !== "all" && !orderedPlatforms.includes(selectedPlatform)) {
      setSelectedPlatform("all");
    }
  }, [orderedPlatforms, selectedPlatform]);

  const releaseUrl = htmlUrl || GITHUB_RELEASE_URL;
  const activeMirrorSource = useMemo<MirrorSource | null>(
    () => MIRROR_SOURCES.find((m) => m.id === activeMirror) ?? null,
    [activeMirror],
  );

  const handleCopyLink = async (url: string) => {
    try {
      await copyText(url);
      setCopiedLink(url);
      setCopyStatusMsg("");
      window.setTimeout(() => {
        setCopiedLink((current) => (current === url ? null : current));
      }, 1500);
    } catch {
      setCopyStatusMsg(t.copyFailed);
    }
  };

  const handleCopyDocker = async () => {
    try {
      await copyText(DOCKER_RUN_COMMAND);
      setCopiedDocker(true);
      setCopyStatusMsg("");
      window.setTimeout(() => setCopiedDocker(false), 1500);
    } catch {
      setCopyStatusMsg(t.copyFailed);
    }
  };

  const pillClass = (active: boolean) =>
    `inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${
      active
        ? "bg-accent text-white shadow-xs"
        : "border border-border bg-background/70 text-muted hover:border-accent/40 hover:bg-card-hover hover:text-foreground"
    }`;

  return (
    <div className="space-y-5 pb-2">
      {/* 1. 下载中心 Hero + 下载源切换 */}
      <section className="rounded-2xl border border-border bg-card p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 items-start gap-3">
            <span
              aria-hidden="true"
              className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-accent/15 text-accent"
            >
              <Download className="h-5 w-5" />
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-base font-semibold text-foreground">{t.title}</h2>
                <span
                  className="inline-flex items-center rounded-full bg-accent/12 px-2.5 py-0.5 font-mono text-[11px] font-semibold tabular-nums text-accent"
                  title={t.latestVersion}
                >
                  {loading ? "…" : version ? `v${version}` : "—"}
                </span>
              </div>
              <p className="mt-1 text-xs leading-relaxed text-muted">{t.subtitle}</p>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            <a
              href={releaseUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border bg-background/60 px-2.5 text-xs font-medium text-foreground transition-colors hover:border-accent/40 hover:bg-card-hover hover:text-accent"
              title={t.viewOnGithub}
            >
              <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              GitHub
            </a>
            <button
              type="button"
              onClick={() => setReloadTick((tick) => tick + 1)}
              disabled={loading}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border bg-background/60 px-2.5 text-xs font-medium text-foreground transition-colors hover:border-accent/40 hover:bg-card-hover hover:text-accent disabled:opacity-50"
              title={t.refresh}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} aria-hidden="true" />
              {t.refresh}
            </button>
          </div>
        </div>

        {/* 加速下载源切换条 */}
        <div className="mt-4 space-y-2 border-t border-border/60 pt-3.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="mr-1 inline-flex items-center gap-1 text-xs font-medium text-muted">
              <Info className="h-3.5 w-3.5 text-accent" aria-hidden="true" />
              {t.mirrorLabel}
            </span>
            <button
              type="button"
              aria-pressed={!activeMirror}
              onClick={() => setActiveMirror("")}
              className={pillClass(!activeMirror)}
            >
              {t.githubDirect}
            </button>
            {MIRROR_SOURCES.map((mirror) => (
              <button
                key={mirror.id}
                type="button"
                aria-pressed={activeMirror === mirror.id}
                onClick={() => setActiveMirror(mirror.id)}
                className={pillClass(activeMirror === mirror.id)}
                title={mirror.prefix}
              >
                {mirror.label}
              </button>
            ))}
          </div>
          <p className="text-[11px] leading-relaxed text-muted">{t.proxyTip}</p>
        </div>
      </section>

      {copyStatusMsg && (
        <p role="status" className="text-xs text-amber-500">
          {copyStatusMsg}
        </p>
      )}

      {/* 2. 错误降级卡片 */}
      {errMsg && !loading && (
        <div className="space-y-2 rounded-2xl border border-amber-500/35 bg-amber-500/10 p-4">
          <div className="text-sm font-medium text-foreground">{t.unavailable}</div>
          <div className="break-all text-xs text-muted">{errMsg}</div>
          <div className="select-all break-all font-mono text-xs text-muted">{releaseUrl}</div>
          <div className="flex flex-wrap items-center gap-3 pt-1">
            <a
              href={releaseUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
            >
              <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              {t.openGithubManually}
            </a>
            <button
              type="button"
              onClick={() => void handleCopyLink(releaseUrl)}
              className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
            >
              {copiedLink === releaseUrl ? (
                <Check className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Copy className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              {copiedLink === releaseUrl ? t.copied : t.copyLink}
            </button>
          </div>
        </div>
      )}

      {/* 3. 加载骨架 */}
      {loading && orderedPlatforms.length === 0 && (
        <div className="space-y-3" aria-hidden="true">
          {[0, 1].map((idx) => (
            <div key={idx} className="space-y-3 rounded-2xl border border-border bg-card p-4">
              <div className="flex items-center gap-2">
                <div className="h-7 w-7 animate-pulse rounded-lg bg-card-hover" />
                <div className="h-4 w-24 animate-pulse rounded bg-card-hover" />
              </div>
              <div className="h-12 w-full animate-pulse rounded-xl bg-background/60" />
            </div>
          ))}
        </div>
      )}

      {/* 4. 平台筛选胶囊 + 分组安装包列表 */}
      {orderedPlatforms.length > 0 && (
        <section className="space-y-3">
          {orderedPlatforms.length > 1 && (
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                aria-pressed={selectedPlatform === "all"}
                onClick={() => setSelectedPlatform("all")}
                className={pillClass(selectedPlatform === "all")}
              >
                {t.filterAll}
              </button>
              {orderedPlatforms.map((platform) => {
                const Icon = PLATFORM_META[platform].icon;
                const count = grouped.get(platform)?.length ?? 0;
                const active = selectedPlatform === platform;
                return (
                  <button
                    key={platform}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setSelectedPlatform(platform)}
                    className={pillClass(active)}
                  >
                    <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{t.platform[platform]}</span>
                    <span className={`text-[10px] tabular-nums ${active ? "text-white/80" : "text-muted"}`}>
                      {count}
                    </span>
                  </button>
                );
              })}
            </div>
          )}

          <div className="space-y-3">
            {visiblePlatforms.map((platform) => {
              const items = grouped.get(platform);
              if (!items || items.length === 0) return null;
              const meta = PLATFORM_META[platform];
              const Icon = meta.icon;
              const isCurrent = platform === currentPlatform;

              return (
                <div
                  key={platform}
                  className={`overflow-hidden rounded-2xl border bg-card ${
                    isCurrent ? meta.accentBorder : "border-border"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 border-b border-border/60 px-4 py-3">
                    <div className="flex items-center gap-2.5">
                      <span
                        aria-hidden="true"
                        className={`flex h-7 w-7 items-center justify-center rounded-lg ${meta.iconTone}`}
                      >
                        <Icon className="h-4 w-4" />
                      </span>
                      <span className="text-sm font-semibold text-foreground">{t.platform[platform]}</span>
                      {isCurrent && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-accent/15 px-2 py-0.5 text-[10px] font-semibold text-accent">
                          <Sparkles className="h-2.5 w-2.5" aria-hidden="true" />
                          {t.currentDeviceBadge}
                        </span>
                      )}
                    </div>
                    <span className="font-mono text-xs tabular-nums text-muted">{items.length}</span>
                  </div>

                  <div className="divide-y divide-border/50">
                    {items.map(({ asset, category, recommended }) => {
                      const url = resolveDownloadUrl(asset.browserDownloadUrl, activeMirrorSource);
                      const isCopied = copiedLink === url;
                      return (
                        <div
                          key={asset.name}
                          className="flex flex-col justify-between gap-3 px-4 py-3 transition-colors hover:bg-card-hover/50 sm:flex-row sm:items-center"
                        >
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="text-sm font-medium text-foreground">{t.asset[category]}</span>
                              {recommended && (
                                <span className="inline-flex items-center rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-500">
                                  {t.recommendedBadge}
                                </span>
                              )}
                              {asset.size > 0 && (
                                <span className="rounded-full bg-background/80 px-2 py-0.5 font-mono text-[10px] tabular-nums text-muted">
                                  {formatFileSize(asset.size)}
                                </span>
                              )}
                            </div>
                            <div
                              className="mt-0.5 truncate font-mono text-[11px] text-muted"
                              title={asset.name}
                            >
                              {asset.name}
                            </div>
                          </div>

                          <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                            <a
                              href={url}
                              target="_blank"
                              rel="noopener noreferrer"
                              download
                              className="inline-flex h-8 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-lg bg-accent px-3 text-xs font-medium text-white transition-colors hover:bg-accent-hover"
                            >
                              <Download className="h-3.5 w-3.5" aria-hidden="true" />
                              {activeMirrorSource ? t.btnAccelerated : t.btnDownload}
                            </a>
                            {activeMirrorSource && (
                              <a
                                href={asset.browserDownloadUrl}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-background/60 px-2.5 text-xs text-muted transition-colors hover:border-accent/40 hover:text-foreground"
                                title={asset.browserDownloadUrl}
                              >
                                <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                                {t.originalLink}
                              </a>
                            )}
                            <button
                              type="button"
                              onClick={() => void handleCopyLink(url)}
                              className={`inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-xs transition-colors ${
                                isCopied
                                  ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-500"
                                  : "border-border bg-background/60 text-muted hover:border-accent/40 hover:text-foreground"
                              }`}
                              title={url}
                            >
                              {isCopied ? (
                                <Check className="h-3.5 w-3.5" aria-hidden="true" />
                              ) : (
                                <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                              )}
                              {isCopied ? t.copied : t.copyLink}
                            </button>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* 5. 无安装包兜底 */}
      {!loading && orderedPlatforms.length === 0 && !errMsg && (
        <div className="space-y-2 rounded-2xl border border-dashed border-border p-5 text-center text-sm text-muted">
          <div>{t.noAssets}</div>
          <a
            href={releaseUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
          >
            <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
            {t.openGithubManually}
          </a>
        </div>
      )}

      {/* 6. Docker 一键部署卡片 */}
      <section className="overflow-hidden rounded-2xl border border-border bg-card">
        <div className="flex items-center justify-between gap-2 border-b border-border/60 px-4 py-3">
          <div className="flex items-center gap-2.5">
            <span
              aria-hidden="true"
              className="flex h-7 w-7 items-center justify-center rounded-lg bg-sky-500/15 text-sky-500"
            >
              <Container className="h-4 w-4" />
            </span>
            <h3 className="text-sm font-semibold text-foreground">{t.dockerTitle}</h3>
          </div>
          <button
            type="button"
            onClick={() => void handleCopyDocker()}
            className={`inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs font-medium transition-colors ${
              copiedDocker
                ? "bg-emerald-500/15 text-emerald-500"
                : "border border-border bg-background/60 text-foreground hover:border-accent/40 hover:bg-card-hover hover:text-accent"
            }`}
            title={t.copy}
          >
            {copiedDocker ? (
              <Check className="h-3.5 w-3.5" aria-hidden="true" />
            ) : (
              <Copy className="h-3.5 w-3.5" aria-hidden="true" />
            )}
            {copiedDocker ? t.copied : t.copy}
          </button>
        </div>
        <div className="space-y-2.5 p-4">
          <p className="text-xs leading-relaxed text-muted">{t.dockerDesc}</p>
          <div className="rounded-xl border border-border/60 bg-background/90 px-3.5 py-2.5">
            <code className="block whitespace-pre-wrap break-words font-mono text-xs leading-relaxed text-emerald-500">
              {DOCKER_RUN_COMMAND}
            </code>
          </div>
          <p className="text-[11px] leading-relaxed text-muted">{t.dockerCnTip}</p>
        </div>
      </section>
    </div>
  );
}
