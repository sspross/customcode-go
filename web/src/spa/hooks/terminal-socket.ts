const RECONNECT_BASE_DELAY_MS = 400;
const RECONNECT_MAX_DELAY_MS = 5000;

export interface TerminalControlMessage {
  type?: string;
  exitCode?: number | null;
  error?: string;
}

export interface TerminalSocketHandlers {
  onOpen: (replaysOverAnEarlierConnection: boolean) => void;
  onOutput: (output: Uint8Array) => void;
  onControl: (message: TerminalControlMessage) => void;
  onClose: () => void;
}

export interface TerminalSocket {
  connect: () => void;
  sendInput: (data: string) => void;
  sendControl: (message: object) => void;
  dropConnection: () => void;
  close: () => void;
}

function parseControlMessage(text: string): TerminalControlMessage | null {
  try {
    const parsed: unknown = JSON.parse(text);
    const isAnObject =
      typeof parsed === "object" && parsed !== null && !Array.isArray(parsed);
    return isAnObject ? parsed : null;
  } catch {
    return null;
  }
}

export function createTerminalSocket(
  url: string,
  handlers: TerminalSocketHandlers,
): TerminalSocket {
  const encoder = new TextEncoder();
  let closed = false;
  let connection: WebSocket | undefined;
  let reconnectTimer: ReturnType<typeof setTimeout> | undefined;
  let reconnectAttempts = 0;
  let anEarlierConnectionOpened = false;
  let pending: string[] = [];

  const isOpen = (): boolean => connection?.readyState === WebSocket.OPEN;

  const connect = (): void => {
    if (closed) return;
    const ws = new WebSocket(url);
    ws.binaryType = "arraybuffer";
    connection = ws;

    ws.onopen = () => {
      if (closed) return;
      reconnectAttempts = 0;
      const replaysOverAnEarlierConnection = anEarlierConnectionOpened;
      anEarlierConnectionOpened = true;
      handlers.onOpen(replaysOverAnEarlierConnection);
      for (const data of pending) ws.send(encoder.encode(data));
      pending = [];
    };

    ws.onmessage = (event) => {
      if (closed) return;
      if (typeof event.data === "string") {
        const message = parseControlMessage(event.data);
        if (message) handlers.onControl(message);
        return;
      }
      handlers.onOutput(new Uint8Array(event.data as ArrayBuffer));
    };

    ws.onclose = () => {
      if (closed) return;
      handlers.onClose();
      const delayMs = Math.min(
        RECONNECT_BASE_DELAY_MS * 2 ** reconnectAttempts,
        RECONNECT_MAX_DELAY_MS,
      );
      reconnectAttempts += 1;
      reconnectTimer = setTimeout(connect, delayMs);
    };
  };

  return {
    connect,
    sendInput: (data) => {
      if (isOpen()) connection?.send(encoder.encode(data));
      else pending.push(data);
    },
    sendControl: (message) => {
      if (isOpen()) connection?.send(JSON.stringify(message));
    },
    dropConnection: () => connection?.close(),
    close: () => {
      closed = true;
      if (reconnectTimer !== undefined) clearTimeout(reconnectTimer);
      connection?.close();
    },
  };
}
