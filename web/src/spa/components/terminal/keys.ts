const SHIFT_ENTER = "\x1b\r";

const BACKTAB = "\x1b[Z";

export interface KeyChord {
  key: string;
  shiftKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  metaKey: boolean;
}

export function overrideKeySequence(chord: KeyChord): string | null {
  if (!chord.shiftKey || chord.ctrlKey || chord.altKey || chord.metaKey) {
    return null;
  }
  if (chord.key === "Enter") return SHIFT_ENTER;
  if (chord.key === "Tab") return BACKTAB;
  return null;
}
