import { useMediaQuery } from "@/hooks/use-media-query";

export function useMinWidth(minWidthPx: number): boolean {
  return useMediaQuery(`(min-width: ${minWidthPx}px)`, true);
}
