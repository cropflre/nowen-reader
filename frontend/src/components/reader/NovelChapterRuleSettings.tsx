"use client";

import { useEffect, useMemo, useState } from "react";
import { useParams } from "next/navigation";
import { List, Loader2, Pencil, Plus, Trash2, X } from "lucide-react";
import { apiPath } from "@/lib/base-path";
import { useLocale, pickLocaleText } from "@/lib/i18n";

type ChapterRule = {
  id: string;
  name: string;
  pattern: string;
  system: boolean;
};

type BookRuleInfo = {
  comicId: string;
  ruleId: string;
  rule: ChapterRule | null;
  isTxt: boolean;
  canManage: boolean;
  canEditGlobalRules: boolean;
};

type PreviewResult = {
  matchCount: number;
  chapters: string[];
  warning?: string;
};

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (init?.body) headers.set("Content-Type", "application/json");
  const res = await fetch(apiPath(path), { ...init, headers });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body?.error || `HTTP ${res.status}`);
  }
  return body as T;
}

export default function NovelChapterRuleSettings() {
  const params = useParams();
  const comicId = String(params?.id || "");
  const { locale } = useLocale();
  const ui = pickLocaleText(locale, {
    "zh-CN": {
      enterRegex: "请先填写正则表达式",
      deleteConfirm: (name: string) => `删除规则“${name}”？使用它的书籍会恢复自动识别。`,
      btnTitle: "TXT 分章规则",
      btnLabel: "分章",
      dialogTitle: "TXT 章节识别规则",
      dialogDesc: "只影响当前 TXT 小说，不修改原始文件。EPUB/MOBI 仍使用电子书目录。",
      ruleLabel: "当前书籍分章规则",
      builtIn: " · 内置",
      checking: "检测中...",
      preview: "预览匹配结果",
      apply: "应用到本书",
      customRules: "自定义规则",
      customRulesHint: "使用 Go/RE2 正则语法，保存前建议先预览。",
      add: "新增",
      edit: "编辑",
      del: "删除",
      emptyCustom: "还没有自定义规则",
      namePlaceholder: "规则名称，例如：方括号章节",
      testRegex: "测试正则",
      saveChanges: "保存修改",
      saveRule: "保存规则",
      cancel: "取消",
      adminOnlyHint: "你可以为本书选择已有规则；新增、编辑或删除全局自定义规则仅限管理员。",
      matchedCount: (n: number) => `匹配到 ${n} 个章节标题`,
      fewMatchesWarn: "匹配少于 2 个章节，实际阅读时会回退为固定字数分页。",
    },
    "zh-TW": {
      enterRegex: "請先填寫正規表示式",
      deleteConfirm: (name: string) => `刪除規則「${name}」？使用它的書籍會恢復自動辨識。`,
      btnTitle: "TXT 分章規則",
      btnLabel: "分章",
      dialogTitle: "TXT 章節辨識規則",
      dialogDesc: "只影響目前 TXT 小說，不修改原始檔案。EPUB/MOBI 仍使用電子書目錄。",
      ruleLabel: "目前書籍分章規則",
      builtIn: " · 內建",
      checking: "偵測中...",
      preview: "預覽比對結果",
      apply: "套用到本書",
      customRules: "自訂規則",
      customRulesHint: "使用 Go/RE2 正規表示式語法，儲存前建議先預覽。",
      add: "新增",
      edit: "編輯",
      del: "刪除",
      emptyCustom: "還沒有自訂規則",
      namePlaceholder: "規則名稱，例如：方括號章節",
      testRegex: "測試正規",
      saveChanges: "儲存修改",
      saveRule: "儲存規則",
      cancel: "取消",
      adminOnlyHint: "你可以為本書選擇已有規則；新增、編輯或刪除全域自訂規則僅限管理員。",
      matchedCount: (n: number) => `比對到 ${n} 個章節標題`,
      fewMatchesWarn: "比對少於 2 個章節，實際閱讀時會改採固定字數分頁。",
    },
    ja: {
      enterRegex: "先に正規表現を入力してください",
      deleteConfirm: (name: string) => `ルール「${name}」を削除しますか？使用中の書籍は自動検出に戻ります。`,
      btnTitle: "TXT 章分割ルール",
      btnLabel: "章分割",
      dialogTitle: "TXT 章検出ルール",
      dialogDesc: "現在の TXT 小説にのみ適用され、元ファイルは変更しません。EPUB/MOBI は引き続き埋め込み目次を使用します。",
      ruleLabel: "この本の章分割ルール",
      builtIn: " · 標準",
      checking: "確認中...",
      preview: "一致結果をプレビュー",
      apply: "この本に適用",
      customRules: "カスタムルール",
      customRulesHint: "Go/RE2 正規表現構文を使用します。保存前にプレビューをおすすめします。",
      add: "追加",
      edit: "編集",
      del: "削除",
      emptyCustom: "カスタムルールはまだありません",
      namePlaceholder: "ルール名（例：角括弧の章見出し）",
      testRegex: "正規表現をテスト",
      saveChanges: "変更を保存",
      saveRule: "ルールを保存",
      cancel: "キャンセル",
      adminOnlyHint: "この本に既存ルールを適用できます。グローバルカスタムルールの作成・編集・削除は管理者専用です。",
      matchedCount: (n: number) => `${n} 件の章見出しが一致しました`,
      fewMatchesWarn: "一致した章が 2 件未満のため、閲覧時は固定文字数で分割されます。",
    },
    en: {
      enterRegex: "Enter a regular expression first",
      deleteConfirm: (name: string) => `Delete "${name}"? Books using it will return to automatic detection.`,
      btnTitle: "TXT chapter rules",
      btnLabel: "Chapters",
      dialogTitle: "TXT chapter detection",
      dialogDesc: "Only affects this TXT book. EPUB/MOBI continue using their embedded table of contents.",
      ruleLabel: "Chapter rule for this book",
      builtIn: " · built-in",
      checking: "Checking...",
      preview: "Preview matches",
      apply: "Apply to this book",
      customRules: "Custom rules",
      customRulesHint: "Uses Go/RE2 regex syntax. Preview before saving.",
      add: "Add",
      edit: "Edit",
      del: "Delete",
      emptyCustom: "No custom rules yet",
      namePlaceholder: "Rule name",
      testRegex: "Test regex",
      saveChanges: "Save changes",
      saveRule: "Save rule",
      cancel: "Cancel",
      adminOnlyHint: "You can select an existing rule for this book. Creating, editing, or deleting global custom rules is admin-only.",
      matchedCount: (n: number) => `${n} chapter headings matched`,
      fewMatchesWarn: "Fewer than 2 chapters matched; reading will fall back to fixed-size pagination.",
    },
  });

  const [info, setInfo] = useState<BookRuleInfo | null>(null);
  const [rules, setRules] = useState<ChapterRule[]>([]);
  const [open, setOpen] = useState(false);
  const [selectedRuleId, setSelectedRuleId] = useState("auto");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const [editingRuleId, setEditingRuleId] = useState<string | null>(null);
  const [ruleName, setRuleName] = useState("");
  const [rulePattern, setRulePattern] = useState("");
  const [preview, setPreview] = useState<PreviewResult | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);

  const customRules = useMemo(() => rules.filter((r) => !r.system), [rules]);
  const selectedRule = useMemo(
    () => rules.find((rule) => rule.id === selectedRuleId) || null,
    [rules, selectedRuleId]
  );

  const refresh = async () => {
    if (!comicId) return;
    const [book, list] = await Promise.all([
      requestJSON<BookRuleInfo>(`/api/comics/${comicId}/chapter-rule`),
      requestJSON<{ rules: ChapterRule[] }>("/api/novel/chapter-rules"),
    ]);
    setInfo(book);
    setRules(list.rules || []);
    setSelectedRuleId(book.ruleId || "auto");
  };

  useEffect(() => {
    let cancelled = false;
    if (!comicId) return;
    setLoading(true);
    Promise.all([
      requestJSON<BookRuleInfo>(`/api/comics/${comicId}/chapter-rule`),
      requestJSON<{ rules: ChapterRule[] }>("/api/novel/chapter-rules"),
    ])
      .then(([book, list]) => {
        if (cancelled) return;
        setInfo(book);
        setRules(list.rules || []);
        setSelectedRuleId(book.ruleId || "auto");
      })
      .catch((e) => {
        if (!cancelled) setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [comicId]);

  const notifyApplied = () => {
    window.dispatchEvent(
      new CustomEvent("novel-chapter-rule-applied", { detail: { comicId } })
    );
  };

  const previewPattern = async (pattern: string) => {
    if (!pattern.trim()) {
      setError(ui.enterRegex);
      return;
    }
    setPreviewLoading(true);
    setPreview(null);
    setError("");
    try {
      const result = await requestJSON<PreviewResult>("/api/novel/chapter-rules/preview", {
        method: "POST",
        body: JSON.stringify({ comicId, regex: pattern }),
      });
      setPreview(result);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setPreviewLoading(false);
    }
  };

  const previewSelected = async () => {
    if (!selectedRule || selectedRule.id === "auto") return;
    await previewPattern(selectedRule.pattern);
  };

  const applyRule = async () => {
    if (!info?.canManage) return;
    setSaving(true);
    setError("");
    try {
      await requestJSON(`/api/comics/${comicId}/chapter-rule`, {
        method: "PUT",
        body: JSON.stringify({ ruleId: selectedRuleId }),
      });
      await refresh();
      notifyApplied();
      setPreview(null);
      setOpen(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const resetEditor = () => {
    setEditingRuleId(null);
    setRuleName("");
    setRulePattern("");
    setPreview(null);
  };

  const startEdit = (rule: ChapterRule) => {
    if (!info?.canEditGlobalRules) return;
    setEditingRuleId(rule.id);
    setRuleName(rule.name);
    setRulePattern(rule.pattern);
    setPreview(null);
    setError("");
  };

  const saveCustomRule = async () => {
    if (!info?.canEditGlobalRules) return;
    setSaving(true);
    setError("");
    try {
      const path = editingRuleId
        ? `/api/novel/chapter-rules/${editingRuleId}`
        : "/api/novel/chapter-rules";
      const method = editingRuleId ? "PUT" : "POST";
      const result = await requestJSON<{ rule: ChapterRule }>(path, {
        method,
        body: JSON.stringify({ name: ruleName, pattern: rulePattern }),
      });
      const changedCurrentRule = !!editingRuleId && info?.ruleId === editingRuleId;
      await refresh();
      if (!editingRuleId && result.rule?.id) {
        setSelectedRuleId(result.rule.id);
      }
      resetEditor();
      if (changedCurrentRule) notifyApplied();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const deleteRule = async (rule: ChapterRule) => {
    if (!info?.canEditGlobalRules) return;
    if (!window.confirm(ui.deleteConfirm(rule.name))) {
      return;
    }
    setSaving(true);
    setError("");
    const changedCurrentRule = info?.ruleId === rule.id;
    try {
      await requestJSON(`/api/novel/chapter-rules/${rule.id}`, { method: "DELETE" });
      await refresh();
      resetEditor();
      if (changedCurrentRule) notifyApplied();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  if (loading || !info?.isTxt || !info.canManage) return null;

  return (
    <>
      <button
        onClick={() => {
          setOpen(true);
          setError("");
          setPreview(null);
        }}
        className="flex items-center gap-1 sm:gap-1.5 rounded-lg px-1.5 sm:px-3 py-1.5 text-xs font-medium text-white/60 transition-all duration-200 hover:text-white hover:bg-white/10 shrink-0"
        title={ui.btnTitle}
      >
        <List className="h-4 w-4" />
        <span className="hidden sm:inline">{ui.btnLabel}</span>
      </button>

      {open && (
        <div className="fixed inset-0 z-[90] flex items-end sm:items-center justify-center bg-black/65 p-0 sm:p-4" onClick={() => setOpen(false)}>
          <div
            className="max-h-[88vh] w-full sm:max-w-2xl overflow-y-auto rounded-t-2xl sm:rounded-2xl border border-white/10 bg-zinc-900 p-4 sm:p-6 text-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="mb-5 flex items-start justify-between gap-4">
              <div>
                <h3 className="text-base font-semibold">{ui.dialogTitle}</h3>
                <p className="mt-1 text-xs text-white/45">
                  {ui.dialogDesc}
                </p>
              </div>
              <button className="rounded-lg p-1.5 text-white/50 hover:bg-white/10 hover:text-white" onClick={() => setOpen(false)}>
                <X className="h-4 w-4" />
              </button>
            </div>

            {error && (
              <div className="mb-4 rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-2 text-xs text-red-300">
                {error}
              </div>
            )}

            <section className="rounded-xl border border-white/10 bg-white/[0.03] p-4">
              <label className="mb-2 block text-xs font-medium text-white/60">
                {ui.ruleLabel}
              </label>
              <select
                value={selectedRuleId}
                onChange={(e) => {
                  setSelectedRuleId(e.target.value);
                  setPreview(null);
                }}
                className="w-full rounded-lg border border-white/10 bg-zinc-950 px-3 py-2 text-sm text-white outline-none focus:border-accent/60"
              >
                {rules.map((rule) => (
                  <option key={rule.id} value={rule.id}>
                    {rule.name}{rule.system && rule.id !== "auto" ? ui.builtIn : ""}
                  </option>
                ))}
              </select>

              {selectedRule?.pattern && (
                <code className="mt-3 block break-all rounded-lg bg-black/30 p-2 text-[11px] leading-relaxed text-white/55">
                  {selectedRule.pattern}
                </code>
              )}

              <div className="mt-3 flex flex-wrap gap-2">
                {selectedRuleId !== "auto" && (
                  <button
                    onClick={previewSelected}
                    disabled={previewLoading}
                    className="rounded-lg bg-white/10 px-3 py-2 text-xs text-white/70 hover:bg-white/15 disabled:opacity-50"
                  >
                    {previewLoading ? ui.checking : ui.preview}
                  </button>
                )}
                <button
                  onClick={applyRule}
                  disabled={saving}
                  className="rounded-lg bg-accent px-4 py-2 text-xs font-medium text-white disabled:opacity-50"
                >
                  {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : ui.apply}
                </button>
              </div>

              {preview && (
                <PreviewBlock preview={preview} matchedLabel={ui.matchedCount(preview.matchCount)} fewWarn={ui.fewMatchesWarn} />
              )}
            </section>

            {info.canEditGlobalRules ? (
              <section className="mt-4 rounded-xl border border-white/10 bg-white/[0.03] p-4">
                <div className="mb-3 flex items-center justify-between">
                  <div>
                    <h4 className="text-sm font-medium">{ui.customRules}</h4>
                    <p className="mt-0.5 text-[11px] text-white/40">{ui.customRulesHint}</p>
                  </div>
                  {editingRuleId === null && (
                    <button
                      onClick={() => {
                        setEditingRuleId("");
                        setRuleName("");
                        setRulePattern("");
                        setPreview(null);
                      }}
                      className="flex items-center gap-1 rounded-lg bg-white/10 px-2.5 py-1.5 text-xs text-white/70 hover:bg-white/15"
                    >
                      <Plus className="h-3.5 w-3.5" /> {ui.add}
                    </button>
                  )}
                </div>

                {customRules.length > 0 && editingRuleId === null && (
                  <div className="space-y-2">
                    {customRules.map((rule) => (
                      <div key={rule.id} className="flex items-start gap-2 rounded-lg border border-white/[0.06] bg-black/20 p-3">
                        <div className="min-w-0 flex-1">
                          <div className="text-xs font-medium text-white/80">{rule.name}</div>
                          <code className="mt-1 block truncate text-[10px] text-white/40">{rule.pattern}</code>
                        </div>
                        <button onClick={() => startEdit(rule)} className="rounded-md p-1.5 text-white/45 hover:bg-white/10 hover:text-white" title={ui.edit}>
                          <Pencil className="h-3.5 w-3.5" />
                        </button>
                        <button onClick={() => deleteRule(rule)} className="rounded-md p-1.5 text-white/45 hover:bg-red-500/10 hover:text-red-400" title={ui.del}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}

                {customRules.length === 0 && editingRuleId === null && (
                  <p className="rounded-lg border border-dashed border-white/10 px-3 py-5 text-center text-xs text-white/35">
                    {ui.emptyCustom}
                  </p>
                )}

                {editingRuleId !== null && (
                  <div className="space-y-3">
                    <input
                      value={ruleName}
                      onChange={(e) => setRuleName(e.target.value)}
                      placeholder={ui.namePlaceholder}
                      className="w-full rounded-lg border border-white/10 bg-zinc-950 px-3 py-2 text-sm outline-none focus:border-accent/60"
                    />
                    <textarea
                      value={rulePattern}
                      onChange={(e) => {
                        setRulePattern(e.target.value);
                        setPreview(null);
                      }}
                      rows={4}
                      placeholder="^【\\d+】.+$"
                      className="w-full resize-y rounded-lg border border-white/10 bg-zinc-950 px-3 py-2 font-mono text-xs leading-relaxed outline-none focus:border-accent/60"
                    />
                    <div className="flex flex-wrap gap-2">
                      <button
                        onClick={() => previewPattern(rulePattern)}
                        disabled={previewLoading}
                        className="rounded-lg bg-white/10 px-3 py-2 text-xs text-white/70 hover:bg-white/15 disabled:opacity-50"
                      >
                        {previewLoading ? ui.checking : ui.testRegex}
                      </button>
                      <button
                        onClick={saveCustomRule}
                        disabled={saving || !ruleName.trim() || !rulePattern.trim()}
                        className="rounded-lg bg-accent px-3 py-2 text-xs font-medium text-white disabled:opacity-40"
                      >
                        {editingRuleId ? ui.saveChanges : ui.saveRule}
                      </button>
                      <button onClick={resetEditor} className="rounded-lg px-3 py-2 text-xs text-white/50 hover:bg-white/10">
                        {ui.cancel}
                      </button>
                    </div>
                    {preview && <PreviewBlock preview={preview} matchedLabel={ui.matchedCount(preview.matchCount)} fewWarn={ui.fewMatchesWarn} />}
                  </div>
                )}
              </section>
            ) : (
              <section className="mt-4 rounded-xl border border-white/10 bg-white/[0.03] p-4">
                <h4 className="text-sm font-medium">{ui.customRules}</h4>
                <p className="mt-1 text-[11px] leading-relaxed text-white/40">
                  {ui.adminOnlyHint}
                </p>
              </section>
            )}
          </div>
        </div>
      )}
    </>
  );
}

function PreviewBlock({ preview, matchedLabel, fewWarn }: { preview: PreviewResult; matchedLabel: string; fewWarn: string }) {
  return (
    <div className="mt-3 rounded-lg border border-emerald-500/15 bg-emerald-500/[0.06] p-3">
      <div className="text-xs font-medium text-emerald-300">
        {matchedLabel}
      </div>
      {preview.warning && (
        <p className="mt-1 text-[11px] text-amber-300/80">{fewWarn}</p>
      )}
      {preview.chapters?.length > 0 && (
        <ol className="mt-2 max-h-40 space-y-1 overflow-y-auto text-[11px] text-white/55">
          {preview.chapters.map((chapter, index) => (
            <li key={`${chapter}-${index}`} className="truncate">{index + 1}. {chapter}</li>
          ))}
        </ol>
      )}
    </div>
  );
}
