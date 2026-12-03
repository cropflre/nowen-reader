"use client";

import { useState } from "react";
import { FolderPlus, X } from "lucide-react";
import { useTranslation } from "@/lib/i18n";
import ModalDialog from "@/components/ModalDialog";

interface MergeGroupDialogProps {
  selectedCount: number;
  onConfirm: (name: string) => void;
  onClose: () => void;
}

export default function MergeGroupDialog({
  selectedCount,
  onConfirm,
  onClose,
}: MergeGroupDialogProps) {
  const [name, setName] = useState("");
  const t = useTranslation();

  return (
    <ModalDialog
      open
      onClose={onClose}
      ariaLabelledBy="merge-group-dialog-title"
      className="w-[90vw] max-w-sm"
    >
      <div className="w-full rounded-2xl border border-border bg-card p-6 shadow-2xl animate-modal-in">
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-center gap-2">
            <FolderPlus aria-hidden="true" className="h-5 w-5 text-accent" />
            <h2 id="merge-group-dialog-title" className="text-lg font-semibold text-foreground">
              {t.comicGroup?.mergeSelected || "合并为合集"}
            </h2>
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

        <p className="mb-4 text-sm text-muted">
          将选中的 <span className="font-medium text-accent">{selectedCount}</span> 项作品合并为一个合集
        </p>

        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.nativeEvent.isComposing && e.keyCode !== 229 && name.trim()) {
              onConfirm(name.trim());
            }
          }}
          placeholder={t.comicGroup?.groupNamePlaceholder || "输入合集名称..."}
          className="w-full rounded-xl bg-background px-4 py-3 text-sm text-foreground placeholder-muted/50 outline-none focus:ring-2 focus:ring-accent/30"
          autoFocus
          data-autofocus=""
        />

        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg bg-card px-4 py-2 text-sm text-foreground hover:bg-card-hover"
          >
            {t.common.cancel}
          </button>
          <button
            type="button"
            onClick={() => {
              if (name.trim()) onConfirm(name.trim());
            }}
            disabled={!name.trim()}
            className="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
          >
            {t.comicGroup?.createGroup || "创建合集"}
          </button>
        </div>
      </div>
    </ModalDialog>
  );
}
