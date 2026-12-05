import { useEffect } from "react";
import type { ResolvedTheme } from "@/hooks/use-resolved-theme";

function applyTheme(resolved: ResolvedTheme): void {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.dataset.theme = resolved;
  const background = getComputedStyle(root).getPropertyValue("--background").trim();
  if (background) {
    for (const meta of document.querySelectorAll('meta[name="theme-color"]')) {
      meta.setAttribute("content", background);
    }
  }
}

export function useDocumentTheme(resolved: ResolvedTheme): void {
  useEffect(() => {
    applyTheme(resolved);
  }, [resolved]);
}
