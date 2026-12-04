export const ESC = "\x1b";

export const TAB = "\t";

export const ENTER = "\r";

export const CLEAR_COMMAND = "/clear";

export const ARROW_UP = "\x1b[A";
export const ARROW_DOWN = "\x1b[B";
export const ARROW_RIGHT = "\x1b[C";
export const ARROW_LEFT = "\x1b[D";

export function controlByte(char: string): string | null {
  if (char.length !== 1) return null;
  if (char === "?") return "\x7f";
  const code = char.toUpperCase().charCodeAt(0);
  if (code >= 0x40 && code <= 0x5f) return String.fromCharCode(code - 0x40);
  return null;
}

export const CTRL_SHORTCUT_LETTERS = ["c", "s"] as const;
