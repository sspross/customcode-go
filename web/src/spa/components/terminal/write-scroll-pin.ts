import type { Terminal } from "ghostty-web";

export function pinScrollLines(
  scrollbackBefore: number,
  scrollbackAfter: number,
): number {
  const grownLines = scrollbackAfter - scrollbackBefore;
  return grownLines > 0 ? -grownLines : 0;
}

interface PinnableTerminal {
  write(data: string | Uint8Array, callback?: () => void): void;
  viewportY: number;
  getScrollbackLength(): number;
  scrollLines(amount: number): void;
  scrollToBottom(): void;
}

const NOOP = (): void => {};

export function attachWriteScrollPin(term: Terminal): () => void {
  const pinnable = term as unknown as PinnableTerminal;
  const originalWrite = pinnable.write;
  if (
    typeof originalWrite !== "function" ||
    typeof pinnable.getScrollbackLength !== "function" ||
    typeof pinnable.scrollLines !== "function"
  ) {
    return () => {};
  }

  pinnable.write = function pinnedWrite(
    this: PinnableTerminal,
    data: string | Uint8Array,
    callback?: () => void,
  ): void {
    if (this.viewportY === 0) {
      originalWrite.call(this, data, callback);
      return;
    }
    const scrollbackBefore = this.getScrollbackLength();
    this.scrollToBottom = NOOP;
    try {
      originalWrite.call(this, data, callback);
    } finally {
      delete (this as Partial<PinnableTerminal>).scrollToBottom;
    }
    const amount = pinScrollLines(scrollbackBefore, this.getScrollbackLength());
    if (amount !== 0) this.scrollLines(amount);
  };

  return () => {
    delete (pinnable as Partial<PinnableTerminal>).write;
  };
}
