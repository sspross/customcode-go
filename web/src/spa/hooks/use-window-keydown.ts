import { useEffect, useRef } from "react";

export function useWindowKeydown(
  onKeydown: (event: KeyboardEvent) => void,
  { capture = false, enabled = true }: { capture?: boolean; enabled?: boolean } = {},
): void {
  const latest = useRef(onKeydown);
  latest.current = onKeydown;

  useEffect(() => {
    if (!enabled) return;
    const listener = (event: KeyboardEvent) => latest.current(event);
    window.addEventListener("keydown", listener, { capture });
    return () => window.removeEventListener("keydown", listener, { capture });
  }, [capture, enabled]);
}
