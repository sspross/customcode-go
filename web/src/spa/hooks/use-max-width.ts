import { useMediaQuery } from "@/hooks/use-media-query";

export function useMaxWidth(maxWidthPx: number): boolean {
  return useMediaQuery(`(max-width: ${maxWidthPx}px)`, false);
}
