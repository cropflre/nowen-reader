import { useState } from "react";
import {
  ArrowUpRight,
  Bookmark,
  Clapperboard,
  Copy,
  Github,
  Globe,
  NotebookPen,
  Smartphone,
  X,
  ZoomIn,
} from "lucide-react";
import miniProgramQr from "@/assets/about/nowen-miniprogram.png";
import ModalDialog from "@/components/ModalDialog";
import { copyText } from "@/lib/clipboard";
import { useTranslation } from "@/lib/i18n";

const miniProgramName = "NOWEN弄文";

const products = [
  {
    id: "note",
    icon: NotebookPen,
    tone: "bg-violet-500/10 text-violet-700 dark:text-violet-300",
    website: "https://nowen.cn/#/note",
    repository: "https://github.com/cropflre/nowen-note",
  },
  {
    id: "video",
    icon: Clapperboard,
    tone: "bg-rose-500/10 text-rose-700 dark:text-rose-300",
    website: "http://video.nowen.cn/",
    repository: "https://github.com/cropflre/nowen-video",
  },
  {
    id: "bookmarks",
    icon: Bookmark,
    tone: "bg-sky-500/10 text-sky-700 dark:text-sky-300",
    website: "http://nowen.nowen.cn/",
    repository: "https://github.com/cropflre/NOWEN",
  },
] as const;

const cardClass = "flex min-w-0 flex-col gap-3 rounded-2xl border border-border bg-card p-4";
const iconClass = "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl";
const actionClass = "inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-border px-2.5 py-1.5 text-xs font-medium text-foreground transition-colors hover:border-accent/40 hover:bg-card-hover hover:text-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

export function NowenEcosystemPanel() {
  const { ecosystem: t, common } = useTranslation();
  const [qrOpen, setQrOpen] = useState(false);
  const [copyStatus, setCopyStatus] = useState<"idle" | "copied" | "failed">("idle");

  async function copyMiniProgramName() {
    try {
      await copyText(miniProgramName);
      setCopyStatus("copied");
    } catch {
      setCopyStatus("failed");
    }
  }

  return (
    <div className="@container space-y-5">
      <header>
        <h2 className="hidden text-xl font-bold text-foreground sm:block">{t.title}</h2>
        <p className="text-sm leading-relaxed text-muted sm:mt-1">{t.introduction}</p>
      </header>

      <div className="grid grid-cols-1 gap-4 @min-[32rem]:grid-cols-2">
        {products.map(({ id, icon: Icon, tone, website, repository }) => (
          <article key={id} className={cardClass}>
            <div className="flex items-center gap-3">
              <span className={`${iconClass} ${tone}`}><Icon size={20} aria-hidden /></span>
              <h3 className="text-base font-semibold text-foreground">{t[id].name}</h3>
            </div>
            <p className="text-sm leading-relaxed text-muted">{t[id].description}</p>
            <div className="mt-auto flex flex-wrap gap-2 pt-1">
              <a href={website} target="_blank" rel="noopener noreferrer" className={actionClass}
                aria-label={`${t[id].name} · ${t.website}`}>
                <Globe size={14} aria-hidden /> {t.website} <ArrowUpRight size={12} aria-hidden />
              </a>
              <a href={repository} target="_blank" rel="noopener noreferrer" className={actionClass}
                aria-label={`${t[id].name} · ${t.repository}`}>
                <Github size={14} aria-hidden /> {t.repository}
              </a>
            </div>
          </article>
        ))}

        <article className={cardClass}>
          <div className="flex items-center gap-3">
            <span className={`${iconClass} bg-emerald-500/10 text-emerald-700 dark:text-emerald-300`}>
              <Smartphone size={20} aria-hidden />
            </span>
            <h3 className="text-base font-semibold text-foreground">{t.miniProgram.title}</h3>
          </div>
          <div className="flex flex-wrap items-start gap-3">
            <div className="min-w-32 flex-1">
              <p className="select-text text-sm font-medium text-foreground">{miniProgramName}</p>
              <p className="mt-1 text-sm leading-relaxed text-muted">{t.miniProgram.instructions}</p>
              <button type="button" onClick={copyMiniProgramName} className={`${actionClass} mt-2`}>
                <Copy size={14} aria-hidden /> {t.miniProgram.copy}
              </button>
              <p role="status" className="text-xs text-muted not-empty:mt-1">
                {copyStatus === "copied" && t.miniProgram.copied}
                {copyStatus === "failed" && t.miniProgram.copyFailed}
              </p>
            </div>
            <button type="button" aria-label={t.miniProgram.zoom} title={t.miniProgram.zoom}
              aria-haspopup="dialog" onClick={() => setQrOpen(true)}
              className="relative shrink-0 cursor-zoom-in rounded-xl border border-border bg-white p-1 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
              <img src={miniProgramQr} alt={t.miniProgram.qrLabel} className="h-24 w-24 rounded-lg object-contain" />
              <span className="absolute right-1.5 bottom-1.5 rounded bg-white p-0.5 text-slate-600">
                <ZoomIn size={13} aria-hidden />
              </span>
            </button>
          </div>
        </article>
      </div>

      <ModalDialog open={qrOpen} ariaLabel={t.miniProgram.qrLabel} onClose={() => setQrOpen(false)}
        className="w-80 max-w-[calc(100vw-2rem)]">
        <div className="rounded-2xl border border-border bg-card p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <p className="font-semibold text-foreground">{miniProgramName}</p>
            <button type="button" aria-label={common.close} onClick={() => setQrOpen(false)}
              className="inline-flex h-9 w-9 items-center justify-center rounded-lg text-muted hover:bg-card-hover hover:text-foreground">
              <X size={18} aria-hidden />
            </button>
          </div>
          <img src={miniProgramQr} alt={t.miniProgram.qrLabel} className="aspect-square w-full rounded-xl bg-white object-contain" />
          <p className="mt-3 text-sm text-muted">{t.miniProgram.instructions}</p>
        </div>
      </ModalDialog>
    </div>
  );
}
