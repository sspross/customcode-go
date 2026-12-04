import { useWindowKeydown } from "@/hooks/use-window-keydown";

export function useEscapeKey(onEscape: () => void): void {
  useWindowKeydown(
    (event) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      onEscape();
    },
    { capture: true },
  );
}
