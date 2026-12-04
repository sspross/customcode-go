import { useEffect, useState } from "react";

export type ResolvedTheme = "light" | "dark";

export function readResolvedTheme(): ResolvedTheme {
  if (typeof document === "undefined") return "dark";
  return document.documentElement.dataset.theme === "light" ? "light" : "dark";
}

export function useResolvedTheme(): ResolvedTheme {
  const [resolved, setResolved] = useState<ResolvedTheme>(readResolvedTheme);

  useEffect(() => {
    const observer = new MutationObserver(() => setResolved(readResolvedTheme()));
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    setResolved(readResolvedTheme());
    return () => observer.disconnect();
  }, []);

  return resolved;
}
