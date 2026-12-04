// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { ResolvedTheme } from "@/hooks/use-resolved-theme";
import {
  type TerminalViewerColors,
  type TerminalViewerLink,
  useTerminalViewer,
} from "@/hooks/use-terminal-viewer";
import { installWebSocket, type WebSocketFixture } from "@/hooks/web-socket-fixture";

const ghostty = vi.hoisted(() => {
  const journal: string[] = [];
  const state: { load: Promise<void> } = { load: Promise.resolve() };

  class FakeTerminal {
    cols = 80;
    rows = 24;
    readonly options: { theme: Record<string, string> };
    private resizeListener: (size: { cols: number; rows: number }) => void = () => {};

    constructor(options: { theme: Record<string, string> }) {
      this.options = options;
      journal.push(`terminal:create:${options.theme.background}`);
    }

    loadAddon(): void {}

    open(container: HTMLElement): void {
      container.append(document.createElement("canvas"));
      journal.push("terminal:open");
    }

    onResize(listener: (size: { cols: number; rows: number }) => void): void {
      this.resizeListener = listener;
    }

    resizeTo(cols: number, rows: number): void {
      this.cols = cols;
      this.rows = rows;
      this.resizeListener({ cols, rows });
    }

    reset(): void {
      journal.push("terminal:reset");
    }

    scrollToBottom(): void {
      journal.push("terminal:scrollToBottom");
    }

    focus(): void {
      journal.push("terminal:focus");
    }

    write(output: Uint8Array): void {
      journal.push(`terminal:write:${new TextDecoder().decode(output)}`);
    }

    dispose(): void {
      journal.push("terminal:dispose");
    }
  }

  class FakeFitAddon {
    fit(): void {
      journal.push("fit");
    }

    observeResize(): void {
      journal.push("fit:observeResize");
    }
  }

  return { journal, state, FakeTerminal, FakeFitAddon };
});

vi.mock("ghostty-web", () => ({
  init: async () => {},
  Ghostty: { load: () => ghostty.state.load.then(() => ({})) },
  Terminal: ghostty.FakeTerminal,
  FitAddon: ghostty.FakeFitAddon,
}));

type FakeTerminal = InstanceType<typeof ghostty.FakeTerminal>;

const SOCKET_URL = "ws://customcode.test/ws/terminal/7/";
const RESIZE_80_BY_24 = '{"type":"resize","cols":80,"rows":24}';

const COLORS: Record<ResolvedTheme, TerminalViewerColors> = {
  dark: {
    background: "#000000",
    foreground: "#eeeeee",
    selectionBackground: "#222222",
    selectionForeground: "#ffffff",
  },
  light: {
    background: "#ffffff",
    foreground: "#111111",
    selectionBackground: "#dddddd",
    selectionForeground: "#000000",
  },
};

let network: WebSocketFixture;
let container: HTMLDivElement;
let containerRef: { current: HTMLDivElement };
let wired: { terminal: FakeTerminal; link: TerminalViewerLink }[];

function settle(): Promise<void> {
  return act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

interface ViewerProps {
  theme: ResolvedTheme;
  socketUrl: string;
}

function renderViewer(initial: Partial<ViewerProps> = {}) {
  return renderHook(
    ({ theme, socketUrl }: ViewerProps) =>
      useTerminalViewer({
        socketUrl,
        containerRef,
        theme,
        colorsOf: (resolved) => COLORS[resolved],
        themeNotification: (resolved) => `theme-is-${resolved}`,
        wire: (terminal, link) => {
          ghostty.journal.push(`wire:sockets-open=${network.sockets.length}`);
          wired.push({ terminal: terminal as unknown as FakeTerminal, link });
          return {
            scanOutput: (output) =>
              ghostty.journal.push(`scan:${new TextDecoder().decode(output)}`),
            detach: () => ghostty.journal.push("wire:detach"),
          };
        },
      }),
    { initialProps: { theme: "dark", socketUrl: SOCKET_URL, ...initial } },
  );
}

async function attachedViewer(initial: Partial<ViewerProps> = {}) {
  const viewer = renderViewer(initial);
  await settle();
  act(() => network.latest().serverAccepts());
  return viewer;
}

beforeEach(() => {
  network = installWebSocket();
  container = document.createElement("div");
  document.body.append(container);
  containerRef = { current: container };
  wired = [];
  ghostty.journal.length = 0;
  ghostty.state.load = Promise.resolve();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  document.body.replaceChildren();
});

it("opens the terminal in the container, wires it, then connects and fits", async () => {
  const { result } = renderViewer();
  expect(result.current.phase).toBe("connecting");
  expect(result.current.termRef.current).toBeUndefined();

  await settle();

  expect(ghostty.journal).toEqual([
    "terminal:create:#000000",
    "terminal:open",
    "wire:sockets-open=0",
    "fit",
    "fit:observeResize",
  ]);
  expect(network.sockets.map((socket) => socket.url)).toEqual([SOCKET_URL]);
  expect(container.querySelector("canvas")).not.toBeNull();
  expect(result.current.termRef.current).toBe(wired[0].terminal);
  expect(result.current.phase).toBe("connecting");
});

it("draws the cursor in the theme's foreground on its background", async () => {
  renderViewer();
  await settle();

  expect(wired[0].terminal.options.theme).toEqual({
    ...COLORS.dark,
    cursor: "#eeeeee",
    cursorAccent: "#000000",
  });
});

it("goes live on open: fits, reports its size, focuses, then sends what was typed while connecting", async () => {
  const { result } = renderViewer();
  await settle();
  wired[0].link.sendInput("typed-early");
  ghostty.journal.length = 0;

  act(() => network.latest().serverAccepts());

  expect(result.current.phase).toBe("live");
  expect(ghostty.journal).toEqual(["fit", "terminal:focus"]);
  expect(network.latest().sentText()).toEqual([RESIZE_80_BY_24, "typed-early"]);
});

it("lets the wiring scan output before the terminal writes it", async () => {
  await attachedViewer();
  ghostty.journal.length = 0;

  act(() => network.latest().serverSendsOutput("hello"));

  expect(ghostty.journal).toEqual(["scan:hello", "terminal:write:hello"]);
});

it("reports a resize of the terminal to the server", async () => {
  await attachedViewer();

  act(() => wired[0].terminal.resizeTo(120, 40));

  expect(network.latest().sentText().at(-1)).toBe(
    '{"type":"resize","cols":120,"rows":40}',
  );
});

it("shows reconnecting after a drop and clears the screen before the replay of the next connection", async () => {
  const { result } = await attachedViewer();
  vi.useFakeTimers();
  ghostty.journal.length = 0;

  act(() => wired[0].link.dropConnection());
  expect(result.current.phase).toBe("reconnecting");
  act(() => vi.advanceTimersByTime(400));
  expect(network.sockets).toHaveLength(2);
  act(() => network.latest().serverAccepts());

  expect(result.current.phase).toBe("live");
  expect(ghostty.journal).toEqual([
    "terminal:reset",
    "terminal:scrollToBottom",
    "fit",
    "terminal:focus",
  ]);
  expect(network.latest().sentText()).toEqual([RESIZE_80_BY_24]);
});

it("keeps the exit card over a reconnect and respawns on request", async () => {
  const { result } = await attachedViewer();
  vi.useFakeTimers();

  act(() => network.latest().serverSendsControl({ type: "exit", exitCode: 3 }));
  expect(result.current.phase).toBe("exited");
  expect(result.current.exitCode).toBe(3);

  act(() => network.latest().serverDrops());
  expect(result.current.phase).toBe("exited");
  act(() => vi.advanceTimersByTime(400));
  expect(network.sockets).toHaveLength(2);
});

it("sends a respawn and reports its size again once the shell is back", async () => {
  const { result } = await attachedViewer();
  act(() => network.latest().serverSendsControl({ type: "exit" }));
  expect(result.current.exitCode).toBeNull();
  ghostty.journal.length = 0;

  act(() => result.current.respawn());
  act(() => network.latest().serverSendsControl({ type: "respawned" }));

  expect(result.current.phase).toBe("live");
  expect(ghostty.journal).toEqual([
    "terminal:reset",
    "terminal:scrollToBottom",
    "terminal:focus",
  ]);
  expect(network.latest().sentText()).toEqual([
    RESIZE_80_BY_24,
    '{"type":"respawn"}',
    RESIZE_80_BY_24,
  ]);
});

it("shows the reason of a failed spawn and drops it once a respawn succeeds", async () => {
  const { result } = await attachedViewer();

  act(() =>
    network.latest().serverSendsControl({ type: "spawn_error", error: "no such dir" }),
  );
  expect(result.current.phase).toBe("spawn-failed");
  expect(result.current.spawnError).toBe("no such dir");

  act(() => network.latest().serverSendsControl({ type: "respawned" }));
  expect(result.current.phase).toBe("live");
  expect(result.current.spawnError).toBeNull();
});

it("reports a failed spawn without a reason as no reason", async () => {
  const { result } = await attachedViewer();

  act(() => network.latest().serverSendsControl({ type: "spawn_error", error: "" }));

  expect(result.current.phase).toBe("spawn-failed");
  expect(result.current.spawnError).toBeNull();
});

it("follows the Machine going unreachable and coming back, and clears it on a fresh open", async () => {
  const { result } = await attachedViewer();
  vi.useFakeTimers();

  act(() => network.latest().serverSendsControl({ type: "unreachable" }));
  expect(result.current.unreachable).toBe(true);
  act(() => network.latest().serverSendsControl({ type: "reachable" }));
  expect(result.current.unreachable).toBe(false);

  act(() => network.latest().serverSendsControl({ type: "unreachable" }));
  act(() => network.latest().serverDrops());
  expect(result.current.unreachable).toBe(true);
  act(() => vi.advanceTimersByTime(400));
  act(() => network.latest().serverAccepts());
  expect(result.current.unreachable).toBe(false);
});

it("rebuilds the terminal and its connection on a theme change and reports the theme over the new connection", async () => {
  const { result, rerender } = await attachedViewer();
  const first = network.latest();
  ghostty.journal.length = 0;

  rerender({ theme: "light", socketUrl: SOCKET_URL });
  expect(ghostty.journal).toEqual(["wire:detach", "terminal:dispose"]);
  expect(first.readyState).toBe(WebSocket.CLOSED);
  expect(container.childElementCount).toBe(0);
  expect(result.current.termRef.current).toBeUndefined();

  await settle();
  expect(ghostty.journal.slice(2)).toEqual([
    "terminal:create:#ffffff",
    "terminal:open",
    "wire:sockets-open=1",
    "fit",
    "fit:observeResize",
  ]);
  expect(network.sockets).toHaveLength(2);
  expect(result.current.termRef.current).toBe(wired[1].terminal);

  act(() => network.latest().serverAccepts());
  expect(network.latest().sentText()).toEqual([RESIZE_80_BY_24, "theme-is-light"]);
  expect(first.sentText()).toEqual([RESIZE_80_BY_24]);
});

it("reports no theme on the first attach and none when only the Terminal changes", async () => {
  const { rerender } = await attachedViewer();
  const otherUrl = "ws://customcode.test/ws/terminal/8/";

  rerender({ theme: "dark", socketUrl: otherUrl });
  await settle();
  act(() => network.latest().serverAccepts());

  expect(network.sockets.map((socket) => socket.url)).toEqual([SOCKET_URL, otherUrl]);
  expect(network.sockets[0].sentText()).toEqual([RESIZE_80_BY_24]);
  expect(network.sockets[1].sentText()).toEqual([RESIZE_80_BY_24]);
});

it("closes for good on unmount: detaches the wiring, disposes, empties the container, never reconnects", async () => {
  const { unmount } = await attachedViewer();
  const socket = network.latest();
  vi.useFakeTimers();
  ghostty.journal.length = 0;

  unmount();
  socket.serverSendsOutput("late");
  vi.advanceTimersByTime(10_000);

  expect(ghostty.journal).toEqual(["wire:detach", "terminal:dispose"]);
  expect(socket.readyState).toBe(WebSocket.CLOSED);
  expect(container.childElementCount).toBe(0);
  expect(network.sockets).toHaveLength(1);
});

it("builds nothing when it unmounts before ghostty-web has loaded", async () => {
  let finishLoading: () => void = () => {};
  ghostty.state.load = new Promise((resolve) => {
    finishLoading = resolve;
  });
  const { unmount } = renderViewer();
  await settle();

  unmount();
  finishLoading();
  await settle();

  expect(ghostty.journal).toEqual([]);
  expect(network.sockets).toHaveLength(0);
});
