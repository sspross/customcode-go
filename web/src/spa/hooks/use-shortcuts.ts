import { useEffect, useRef } from "react";

function isInsideFormField(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  const tag = target.tagName;
  if (tag !== "INPUT" && tag !== "TEXTAREA" && !target.isContentEditable) return false;
  return !target.closest("[data-testid='terminal-pane']");
}

export function useShortcuts<Action>(
  match: (event: KeyboardEvent) => Action | null,
  onAction: (action: Action) => void,
): void {
  const ref = useRef({ match, onAction });
  ref.current = { match, onAction };

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (isInsideFormField(event.target)) return;
      const action = ref.current.match(event);
      if (action == null) return;
      event.preventDefault();
      event.stopPropagation();
      ref.current.onAction(action);
    };
    window.addEventListener("keydown", onKeyDown, { capture: true });
    return () => window.removeEventListener("keydown", onKeyDown, { capture: true });
  }, []);
}
