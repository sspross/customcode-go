import { useMediaQuery } from "@/hooks/use-media-query";

export function usePrefersDark(): boolean {
  return useMediaQuery("(prefers-color-scheme: dark)", false);
}
