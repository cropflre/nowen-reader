"use client";

import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

interface ModalDialogProps {
  open?: boolean;
  onClose: () => void;
  /**
   * Optional interceptor for `Escape` / cancel requests.
   * Return `true` to prevent closing the dialog (e.g. closing an inner inline form first).
   */
  onCancel?: () => boolean | void;
  /** Whether Escape and clicking outside dismiss the dialog (default: true). */
  dismissible?: boolean;
  ariaLabelledBy?: string;
  ariaLabel?: string;
  className?: string;
  children: ReactNode;
}

/**
 * Native `<dialog>` modal wrapper using `showModal()`.
 * Provides browser-managed top-layer rendering, inert background, focus
 * containment/restoration, `Escape` / back-gesture dismissal, and a
 * `closedby="any"` light-dismiss fallback for browsers without native support.
 */
export default function ModalDialog({
  open = true,
  onClose,
  onCancel,
  dismissible = true,
  ariaLabelledBy,
  ariaLabel,
  className = "",
  children,
}: ModalDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const onCloseRef = useRef(onClose);
  const onCancelRef = useRef(onCancel);
  const closingFromPropRef = useRef(false);
  onCloseRef.current = onClose;
  onCancelRef.current = onCancel;

  useLayoutEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && !dialog.open) {
      closingFromPropRef.current = false;
      dialog.showModal();
      const autoFocusTarget = dialog.querySelector<HTMLElement>("[autofocus], [data-autofocus]");
      autoFocusTarget?.focus();
    } else if (!open && dialog.open) {
      closingFromPropRef.current = true;
      dialog.close();
    }
  }, [open]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    const handleCancel = (e: Event) => {
      if (!dismissible || onCancelRef.current?.() === true) {
        e.preventDefault();
      }
    };

    const handleClose = () => {
      dialog.returnValue = "";
      if (closingFromPropRef.current) {
        closingFromPropRef.current = false;
        return;
      }
      onCloseRef.current();
    };

    dialog.addEventListener("cancel", handleCancel);
    dialog.addEventListener("close", handleClose);

    // Fallback for light-dismiss (`closedby="any"`) when native support is missing
    let cleanupLightDismiss: (() => void) | undefined;
    if (
      dismissible &&
      typeof HTMLDialogElement !== "undefined" &&
      !("closedBy" in HTMLDialogElement.prototype)
    ) {
      const isOutside = (e: PointerEvent) => {
        const rect = dialog.getBoundingClientRect();
        return (
          e.clientX < rect.left ||
          e.clientX > rect.right ||
          e.clientY < rect.top ||
          e.clientY > rect.bottom
        );
      };
      let pressedOutside = false;
      const onPointerDown = (e: PointerEvent) => {
        pressedOutside = isOutside(e);
      };
      const onPointerUp = (e: PointerEvent) => {
        if (pressedOutside && isOutside(e) && dialog.open) {
          dialog.close();
        }
        pressedOutside = false;
      };
      dialog.addEventListener("pointerdown", onPointerDown);
      dialog.addEventListener("pointerup", onPointerUp);
      cleanupLightDismiss = () => {
        dialog.removeEventListener("pointerdown", onPointerDown);
        dialog.removeEventListener("pointerup", onPointerUp);
      };
    }

    return () => {
      dialog.removeEventListener("cancel", handleCancel);
      dialog.removeEventListener("close", handleClose);
      cleanupLightDismiss?.();
    };
  }, [dismissible]);

  const closedByAttr = { closedby: dismissible ? "any" : "none" } as Record<string, string>;

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={ariaLabelledBy}
      aria-label={ariaLabel}
      {...closedByAttr}
      className={`native-modal-dialog m-auto max-h-[calc(100dvh-2rem)] overflow-y-auto overscroll-contain rounded-2xl bg-transparent p-0 text-foreground shadow-2xl backdrop:bg-black/60 backdrop:backdrop-blur-sm ${className}`}
    >
      {children}
    </dialog>
  );
}
