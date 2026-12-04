export interface ShortcutChord {
  key: string;
  code: string;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}

export type ShortcutAction =
  | { kind: "split"; direction: "vertical" | "horizontal" }
  | { kind: "openEditor" };

export function matchShortcut(chord: ShortcutChord): ShortcutAction | null {
  if (chord.ctrlKey) return null;

  if (chord.metaKey && !chord.altKey) {
    if (chord.code === "KeyD") {
      return { kind: "split", direction: chord.shiftKey ? "horizontal" : "vertical" };
    }
    if (chord.code === "KeyO" && !chord.shiftKey) {
      return { kind: "openEditor" };
    }
    return null;
  }

  return null;
}
