import { useEffect, useState } from "react";

const KEYBOARD_MIN_HEIGHT_PX = 150;

export interface ShellHeightInputs {
  visualViewportHeight: number;
  layoutHeight: number;
}

export function shellHeight({
  visualViewportHeight,
  layoutHeight,
}: ShellHeightInputs): number | null {
  const keyboardOpen = layoutHeight - visualViewportHeight >= KEYBOARD_MIN_HEIGHT_PX;
  return keyboardOpen ? visualViewportHeight : null;
}

export interface ShellMetrics {
  height: number | null;
  offsetTop: number;
  keyboardOpen: boolean;
}

const CLOSED: ShellMetrics = { height: null, offsetTop: 0, keyboardOpen: false };

export function useShellHeight(enabled: boolean): ShellMetrics {
  const [metrics, setMetrics] = useState<ShellMetrics>(CLOSED);

  useEffect(() => {
    const vv = typeof window !== "undefined" ? window.visualViewport : null;
    if (!enabled || !vv) {
      setMetrics(CLOSED);
      return;
    }
    const update = () => {
      const height = shellHeight({
        visualViewportHeight: vv.height,
        layoutHeight: document.documentElement.clientHeight,
      });
      setMetrics({ height, offsetTop: vv.offsetTop, keyboardOpen: height != null });
    };
    update();
    vv.addEventListener("resize", update);
    vv.addEventListener("scroll", update);
    return () => {
      vv.removeEventListener("resize", update);
      vv.removeEventListener("scroll", update);
    };
  }, [enabled]);

  return metrics;
}
