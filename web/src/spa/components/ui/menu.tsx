import { type ReactNode, useCallback, useState } from "react";
import {
  MENU_MIN_WIDTH_PX,
  type MenuSize,
  menuPosition,
} from "@/components/ui/menu-position";
import { useScrimDismiss } from "@/components/ui/scrim-dismiss";
import { useEscapeKey } from "@/hooks/use-escape-key";
import { cn } from "@/lib/utils";

export interface MenuItem {
  label: string;
  danger?: boolean;
  onPick: () => void;
  testId?: string;
}

export function menuAnchorOf(rect: DOMRect): { x: number; y: number } {
  return { x: rect.left, y: rect.bottom + 4 };
}

export function Menu({
  x,
  y,
  items,
  children,
  onClose,
  testId,
}: {
  x: number;
  y: number;
  items: readonly MenuItem[];
  children?: ReactNode;
  onClose: () => void;
  testId?: string;
}) {
  const scrim = useScrimDismiss(onClose);
  const [size, setSize] = useState<MenuSize | null>(null);
  const measureOnMount = useCallback((el: HTMLDivElement | null) => {
    if (el == null) return;
    setSize({ width: el.offsetWidth, height: el.offsetHeight });
  }, []);
  useEscapeKey(onClose);

  const { left, top } = menuPosition(
    x,
    y,
    typeof window === "undefined" ? 0 : window.innerWidth,
    typeof window === "undefined" ? 0 : window.innerHeight,
    size,
  );

  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: transparent scrim; click-to-close only when it is itself the target. Escape (above) is the keyboard path.
    <div
      // z-[60] stacks above the mobile drawers (z-50).
      className="fixed inset-0 z-[60]"
      onPointerDown={scrim.onPointerDown}
      onClick={scrim.onClick}
      onContextMenu={(event) => {
        event.preventDefault();
        onClose();
      }}
      role="presentation"
    >
      <div
        ref={measureOnMount}
        role="menu"
        data-testid={testId}
        style={{ left, top, minWidth: MENU_MIN_WIDTH_PX }}
        className="fixed z-50 rounded-lg border border-edge bg-surface p-1 shadow-[0_12px_32px_rgba(0,0,0,.5)]"
      >
        {items.map((item) => (
          <button
            key={item.label}
            type="button"
            role="menuitem"
            data-testid={item.testId}
            onClick={item.onPick}
            className={cn(
              "w-full rounded-md px-2.5 py-1.5 text-left text-xs hover:bg-hover",
              item.danger ? "text-danger" : "text-foreground",
            )}
          >
            {item.label}
          </button>
        ))}
        {children}
      </div>
    </div>
  );
}
