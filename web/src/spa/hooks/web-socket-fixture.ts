import { vi } from "vitest";

const CONNECTING = 0;
const OPEN = 1;
const CLOSED = 3;

export class FakeWebSocket {
  static readonly CONNECTING = CONNECTING;
  static readonly OPEN = OPEN;
  static readonly CLOSED = CLOSED;

  readonly url: string;
  binaryType = "blob";
  readyState = CONNECTING;
  readonly sent: (string | Uint8Array)[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  closeCalls = 0;

  constructor(url: string, onCreated: (socket: FakeWebSocket) => void) {
    this.url = url;
    onCreated(this);
  }

  send(data: string | Uint8Array): void {
    this.sent.push(data);
  }

  close(): void {
    this.closeCalls += 1;
    if (this.readyState === CLOSED) return;
    this.readyState = CLOSED;
    this.onclose?.();
  }

  serverAccepts(): void {
    this.readyState = OPEN;
    this.onopen?.();
  }

  serverSendsOutput(text: string): void {
    this.onmessage?.({ data: new TextEncoder().encode(text).buffer });
  }

  serverSendsControl(message: object): void {
    this.onmessage?.({ data: JSON.stringify(message) });
  }

  serverSendsText(text: string): void {
    this.onmessage?.({ data: text });
  }

  serverDrops(): void {
    if (this.readyState === CLOSED) return;
    this.readyState = CLOSED;
    this.onclose?.();
  }

  sentText(): string[] {
    return this.sent.map((data) =>
      typeof data === "string" ? data : new TextDecoder().decode(data),
    );
  }
}

export interface WebSocketFixture {
  sockets: FakeWebSocket[];
  latest: () => FakeWebSocket;
}

export function installWebSocket(): WebSocketFixture {
  const sockets: FakeWebSocket[] = [];
  class RecordedWebSocket extends FakeWebSocket {
    constructor(url: string) {
      super(url, (socket) => sockets.push(socket));
    }
  }
  vi.stubGlobal("WebSocket", RecordedWebSocket);
  return {
    sockets,
    latest: () => {
      const socket = sockets.at(-1);
      if (!socket) throw new Error("no WebSocket was opened");
      return socket;
    },
  };
}
