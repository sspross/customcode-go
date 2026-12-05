export interface TerminalHandle {
  sendText(data: string): void;
  paste(text: string): void;
  focus(): void;
  isFocused(): boolean;
}

const handles = new Map<number, TerminalHandle>();

export function registerTerminal(
  terminalId: number,
  handle: TerminalHandle,
): () => void {
  handles.set(terminalId, handle);
  return () => {
    if (handles.get(terminalId) === handle) handles.delete(terminalId);
  };
}

export function getTerminalHandle(terminalId: number): TerminalHandle | undefined {
  return handles.get(terminalId);
}
