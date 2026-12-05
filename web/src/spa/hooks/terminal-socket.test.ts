import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  createTerminalSocket,
  type TerminalSocket,
  type TerminalSocketHandlers,
} from "@/hooks/terminal-socket";
import { installWebSocket, type WebSocketFixture } from "@/hooks/web-socket-fixture";

const SOCKET_URL = "ws://customcode.test/ws/terminal/7/";

let network: WebSocketFixture;
let journal: string[];

function journalingHandlers(): TerminalSocketHandlers {
  return {
    onOpen: (replaysOverAnEarlierConnection) =>
      journal.push(replaysOverAnEarlierConnection ? "open:replay" : "open:first"),
    onOutput: (output) => journal.push(`output:${new TextDecoder().decode(output)}`),
    onControl: (message) => journal.push(`control:${message.type}`),
    onClose: () => journal.push("close"),
  };
}

function connected(): TerminalSocket {
  const socket = createTerminalSocket(SOCKET_URL, journalingHandlers());
  socket.connect();
  return socket;
}

beforeEach(() => {
  vi.useFakeTimers();
  network = installWebSocket();
  journal = [];
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("opens no connection until asked to connect", () => {
  const socket = createTerminalSocket(SOCKET_URL, journalingHandlers());
  expect(network.sockets).toHaveLength(0);

  socket.connect();

  expect(network.latest().url).toBe(SOCKET_URL);
  expect(network.latest().binaryType).toBe("arraybuffer");
});

it("holds input typed before the connection opens and sends it after the open handler", () => {
  const socket = createTerminalSocket(SOCKET_URL, {
    ...journalingHandlers(),
    onOpen: () => socket.sendControl({ type: "resize", cols: 80, rows: 24 }),
  });
  socket.sendInput("ls");
  socket.connect();
  socket.sendInput("\r");
  expect(network.latest().sent).toHaveLength(0);

  network.latest().serverAccepts();
  socket.sendInput("pwd");

  expect(network.latest().sentText()).toEqual([
    '{"type":"resize","cols":80,"rows":24}',
    "ls",
    "\r",
    "pwd",
  ]);
});

it("drops a control message while the connection is not open", () => {
  const socket = connected();

  socket.sendControl({ type: "respawn" });
  network.latest().serverAccepts();

  expect(network.latest().sent).toHaveLength(0);
});

it("hands binary frames over as output and JSON frames as control messages", () => {
  connected();
  network.latest().serverAccepts();

  network.latest().serverSendsOutput("hello");
  network.latest().serverSendsControl({ type: "exit", exitCode: 3 });

  expect(journal).toEqual(["open:first", "output:hello", "control:exit"]);
});

it("ignores a text frame that is no JSON object", () => {
  connected();
  network.latest().serverAccepts();

  network.latest().serverSendsText("not json");
  network.latest().serverSendsText("null");
  network.latest().serverSendsText("[]");

  expect(journal).toEqual(["open:first"]);
});

it("reconnects after a close and reports the next open as a replay", () => {
  connected();
  network.latest().serverAccepts();

  network.latest().serverDrops();
  expect(journal).toEqual(["open:first", "close"]);
  vi.advanceTimersByTime(399);
  expect(network.sockets).toHaveLength(1);
  vi.advanceTimersByTime(1);
  expect(network.sockets).toHaveLength(2);
  network.latest().serverAccepts();

  expect(journal).toEqual(["open:first", "close", "open:replay"]);
});

it("doubles the reconnect delay per failed attempt up to five seconds and starts over after an open", () => {
  connected();
  const expectedDelaysMs = [400, 800, 1600, 3200, 5000, 5000];

  for (const [attempt, delayMs] of expectedDelaysMs.entries()) {
    network.latest().serverDrops();
    vi.advanceTimersByTime(delayMs - 1);
    expect(network.sockets).toHaveLength(attempt + 1);
    vi.advanceTimersByTime(1);
    expect(network.sockets).toHaveLength(attempt + 2);
  }

  network.latest().serverAccepts();
  network.latest().serverDrops();
  vi.advanceTimersByTime(400);
  expect(network.sockets).toHaveLength(expectedDelaysMs.length + 2);
});

it.each([
  [
    "the 1006 a browser reports for a handshake refused with HTTP 401, 403 or 404",
    1006,
  ],
  ["an unauthenticated close code", 4401],
  ["an unknown terminal close code", 4404],
])(
  "retries a connection that never opened the same way after %s",
  (_refusal, closeCode) => {
    connected();

    network.latest().serverClosesWith(closeCode);

    expect(journal).toEqual(["close"]);
    vi.advanceTimersByTime(399);
    expect(network.sockets).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(network.sockets).toHaveLength(2);
    network.latest().serverAccepts();
    expect(journal).toEqual(["close", "open:first"]);
  },
);

it("reconnects when the connection is dropped from this side", () => {
  const socket = connected();
  network.latest().serverAccepts();

  socket.dropConnection();
  vi.advanceTimersByTime(400);

  expect(journal).toEqual(["open:first", "close"]);
  expect(network.sockets).toHaveLength(2);
});

it("stays closed after close: no close report, no reconnect, no late frame", () => {
  const socket = connected();
  const first = network.latest();
  first.serverAccepts();

  socket.close();
  first.serverSendsOutput("late");
  vi.advanceTimersByTime(10_000);

  expect(journal).toEqual(["open:first"]);
  expect(network.sockets).toHaveLength(1);
});

it("cancels a waiting reconnect on close", () => {
  const socket = connected();
  network.latest().serverDrops();

  socket.close();
  vi.advanceTimersByTime(10_000);

  expect(network.sockets).toHaveLength(1);
});
