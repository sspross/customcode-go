import type { ReactNode } from "react";
import { useScrimDismiss } from "@/components/ui/scrim-dismiss";
import { useEscapeKey } from "@/hooks/use-escape-key";
import { cn } from "@/lib/utils";

interface ModalProps {
  title: string;
  onClose: () => void;
  children: ReactNode;
  widthClass?: string;
}

export function Modal({ title, onClose, children, widthClass }: ModalProps) {
  const scrim = useScrimDismiss(onClose);
  useEscapeKey(onClose);

  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: overlay click-to-close (only when the overlay itself is the target, i.e. desktop — a full-screen mobile dialog covers it); the keyboard path is the Escape key claimed above.
    <div
      className="fixed inset-0 z-[60] flex items-center justify-center bg-black/70"
      onPointerDown={scrim.onPointerDown}
      onClick={scrim.onClick}
      role="presentation"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        data-testid="modal-dialog"
        className={cn(
          "flex max-h-[85vh] flex-col overflow-hidden rounded-lg border border-edge bg-surface shadow-[0_24px_64px_rgba(0,0,0,.5)]",
          "max-md:h-dvh max-md:max-h-none max-md:w-full max-md:rounded-none max-md:border-0",
          widthClass ?? "w-[440px]",
        )}
      >
        <header
          className="flex flex-none items-center justify-between gap-3 border-b border-border px-5 py-3"
          style={{ paddingTop: "calc(0.75rem + var(--safe-area-top))" }}
        >
          <span className="min-w-0 truncate text-[13px] font-semibold text-bright">
            {title}
          </span>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            data-testid="modal-close"
            className="flex h-6 w-6 flex-none items-center justify-center rounded-md text-[13px] leading-none text-dim hover:bg-hover hover:text-bright"
          >
            ✕
          </button>
        </header>
        <div
          data-testid="modal-content"
          className="flex flex-1 flex-col gap-3.5 overflow-y-auto p-5"
          style={{ paddingBottom: "calc(1.25rem + var(--safe-area-bottom))" }}
        >
          {children}
        </div>
      </div>
    </div>
  );
}
