"use client";

import { useState, useEffect, useCallback } from "react";
import Image from "next/image";
import { X, FolderPlus, Layers, Plus, Search } from "lucide-react";
import { useTranslation } from "@/lib/i18n";
import { fetchGroups, addComicsToGroup, addSeriesToGroup, createGroup } from "@/api/groups";
import type { ComicGroup } from "@/hooks/useComicTypes";
import { seriesIdFromShelfId } from "@/lib/series-id";
import ModalDialog from "@/components/ModalDialog";

interface AddToGroupDialogProps {
  comicIds: string[];
  contentType?: string;
  onClose: () => void;
  onDone: () => void;
}

export default function AddToGroupDialog({
  comicIds,
  contentType,
  onClose,
  onDone,
}: AddToGroupDialogProps) {
  const t = useTranslation();
  const [groups, setGroups] = useState<ComicGroup[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");
  const [showCreate, setShowCreate] = useState(false);

  const loadGroups = useCallback(async () => {
    setLoading(true);
    const data = await fetchGroups(contentType);
    setGroups(data);
    setLoading(false);
  }, [contentType]);

  useEffect(() => {
    loadGroups();
  }, [loadGroups]);

  const filteredGroups = groups.filter(
    (g) => !search || g.name.toLowerCase().includes(search.toLowerCase())
  );

  const handleAddToGroup = useCallback(
    async (groupId: number) => {
      const realComicIds: string[] = [];
      const realSeriesIds: string[] = [];
      for (const id of comicIds) {
        const seriesId = seriesIdFromShelfId(id);
        if (seriesId) {
          realSeriesIds.push(seriesId);
        } else {
          realComicIds.push(id);
        }
      }
      let ok = true;
      if (realComicIds.length > 0) {
        ok = (await addComicsToGroup(groupId, realComicIds)) && ok;
      }
      if (realSeriesIds.length > 0) {
        ok = (await addSeriesToGroup(groupId, realSeriesIds)) && ok;
      }
      if (ok) {
        onDone();
      }
    },
    [comicIds, onDone]
  );

  const handleCreateAndAdd = useCallback(async () => {
    if (!newName.trim()) return;
    setCreating(true);
    try {
      const realComicIds: string[] = [];
      const realSeriesIds: string[] = [];
      for (const id of comicIds) {
        const seriesId = seriesIdFromShelfId(id);
        if (seriesId) {
          realSeriesIds.push(seriesId);
        } else {
          realComicIds.push(id);
        }
      }
      const result = await createGroup(newName.trim(), realComicIds, realSeriesIds);
      if (result.success) {
        onDone();
      }
    } finally {
      setCreating(false);
    }
  }, [newName, comicIds, onDone]);

  return (
    <ModalDialog
      open
      onClose={onClose}
      onCancel={showCreate ? () => { setShowCreate(false); return true; } : undefined}
      ariaLabelledBy="add-to-group-dialog-title"
      className="w-[90vw] max-w-md"
    >
      <div className="w-full rounded-2xl border border-border bg-card shadow-2xl animate-modal-in">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-border/30 px-5 py-3">
          <div className="flex items-center gap-2">
            <FolderPlus aria-hidden="true" className="h-5 w-5 text-accent" />
            <h2 id="add-to-group-dialog-title" className="text-base font-semibold text-foreground">
              {t.comicGroup?.addToGroup || "加入合集"}
            </h2>
            <span className="rounded-md bg-accent/10 px-2 py-0.5 text-[10px] font-medium text-accent">
              {comicIds.length} {t.statsBar?.unit || "本"}
            </span>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t.common.close || "关闭"}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-muted hover:bg-card-hover"
          >
            <X aria-hidden="true" className="h-4 w-4" />
          </button>
        </div>

        {/* 搜索 */}
        <div className="px-5 pt-4">
          <div className="relative">
            <Search className="absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted/50" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t.comicGroup?.searchGroupHint || "搜索合集..."}
              className="w-full rounded-xl bg-background py-2.5 pl-9 pr-4 text-sm text-foreground placeholder-muted/50 outline-none focus:ring-1 focus:ring-accent/30"
            />
          </div>
        </div>

        {/* 合集列表 */}
        <div className="max-h-72 overflow-y-auto px-5 py-3">
          {loading ? (
            <div className="flex items-center justify-center py-8">
              <div className="h-6 w-6 animate-spin rounded-full border-2 border-muted border-t-accent" />
            </div>
          ) : filteredGroups.length === 0 && !showCreate ? (
            <div className="flex flex-col items-center justify-center py-8">
              <Layers className="mb-2 h-8 w-8 text-muted/30" />
              <p className="text-xs text-muted">
                {groups.length === 0
                  ? (t.comicGroup?.noGroups || "还没有合集")
                  : (t.comicGroup?.noMatchGroup || "无匹配合集")}
              </p>
            </div>
          ) : (
            <div className="space-y-1.5">
              {filteredGroups.map((group) => (
                <button
                  key={group.id}
                  onClick={() => handleAddToGroup(group.id)}
                  className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-accent/10"
                >
                  {/* 封面 */}
                  <div className="relative h-10 w-8 flex-shrink-0 overflow-hidden rounded-md bg-muted/10">
                    {group.coverUrl ? (
                      <Image
                        src={group.coverUrl}
                        alt={group.name}
                        fill
                        unoptimized
                        className="object-cover"
                        sizes="32px"
                      />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center">
                        <Layers className="h-4 w-4 text-accent/40" />
                      </div>
                    )}
                  </div>
                  {/* 信息 */}
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium text-foreground">
                      {group.name}
                    </p>
                    <p className="text-[10px] text-muted">
                      {group.comicCount} {t.comicGroup?.volumes || "卷"}
                    </p>
                  </div>
                  <Plus className="h-4 w-4 flex-shrink-0 text-muted/40" />
                </button>
              ))}
            </div>
          )}
        </div>

        {/* 创建新合集 */}
        <div className="border-t border-border/30 px-5 py-3">
          {showCreate ? (
            <div className="flex items-center gap-2">
              <input
                type="text"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.nativeEvent.isComposing && e.keyCode !== 229 && newName.trim()) handleCreateAndAdd();
                  if (e.key === "Escape") {
                    e.preventDefault();
                    e.stopPropagation();
                    setShowCreate(false);
                  }
                }}
                placeholder={t.comicGroup?.groupNamePlaceholder || "输入合集名称..."}
                className="flex-1 rounded-lg bg-background px-3 py-2 text-sm text-foreground placeholder-muted/50 outline-none focus:ring-1 focus:ring-accent/30"
                autoFocus
              />
              <button
                type="button"
                onClick={handleCreateAndAdd}
                disabled={!newName.trim() || creating}
                className="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
              >
                {creating ? "..." : t.comicGroup?.createGroup || "创建"}
              </button>
              <button
                type="button"
                onClick={() => {
                  setShowCreate(false);
                  setNewName("");
                }}
                aria-label={t.common.cancel || "取消"}
                className="rounded-lg bg-card px-3 py-2 text-sm text-muted"
              >
                <X aria-hidden="true" className="h-3.5 w-3.5" />
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setShowCreate(true)}
              className="flex w-full items-center justify-center gap-2 rounded-xl border border-dashed border-border/60 py-2.5 text-sm text-muted transition-colors hover:border-accent/50 hover:text-accent"
            >
              <Plus aria-hidden="true" className="h-4 w-4" />
              {t.comicGroup?.createGroup || "创建新合集"}
            </button>
          )}
        </div>
      </div>
    </ModalDialog>
  );
}
