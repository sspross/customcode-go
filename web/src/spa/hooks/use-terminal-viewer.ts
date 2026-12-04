import { FitAddon, Ghostty, init, Terminal } from "ghostty-web";
import { type RefObject, useCallback, useEffect, useRef, useState } from "react";
import {
  createTerminalSocket,
  type TerminalControlMessage,
  type TerminalSocket,
} from "@/hooks/terminal-socket";
import type { ResolvedTheme } from "@/hooks/use-resolved-theme";

export type TerminalViewerPhase =
  | "connecting"
  | "live"
  | "reconnecting"
  | "exited"
  | "spawn-failed";

export interface TerminalViewerColors {
  background: string;
  foreground: string;
  selectionBackground: string;
  selectionForeground: string;
}

export type TerminalViewerLink = Pick<TerminalSocket, "sendInput" | "dropConnection">;

export interface TerminalViewerWiring {
  scanOutput: (output: Uint8Array) => void;
  detach: () => void;
}

export interface TerminalViewerOptions {
  socketUrl: string;
  containerRef: RefObject<HTMLElement | null>;
  theme: ResolvedTheme;
  colorsOf: (theme: ResolvedTheme) => TerminalViewerColors;
  themeNotification: (theme: ResolvedTheme) => string | null;
  wire: (terminal: Terminal, link: TerminalViewerLink) => TerminalViewerWiring;
}

export interface TerminalViewer {
  phase: TerminalViewerPhase;
  exitCode: number | null;
  spawnError: string | null;
  unreachable: boolean;
  termRef: RefObject<Terminal | undefined>;
  respawn: () => void;
}

function resetScreenAndViewport(term: Terminal): void {
  term.reset();
  term.scrollToBottom();
}

function removeTheCanvasDisposeLeavesBehind(container: HTMLElement): void {
  container.replaceChildren();
}

export function useTerminalViewer({
  socketUrl,
  containerRef,
  theme,
  colorsOf,
  themeNotification,
  wire,
}: TerminalViewerOptions): TerminalViewer {
  const [phase, setPhase] = useState<TerminalViewerPhase>("connecting");
  const [exitCode, setExitCode] = useState<number | null>(null);
  const [spawnError, setSpawnError] = useState<string | null>(null);
  const [unreachable, setUnreachable] = useState(false);
  const termRef = useRef<Terminal | undefined>(undefined);
  const socketRef = useRef<TerminalSocket | undefined>(undefined);
  const notifiedThemeRef = useRef(theme);
  const latestCallbacksRef = useRef({ colorsOf, themeNotification, wire });
  latestCallbacksRef.current = { colorsOf, themeNotification, wire };

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    let disposed = false;
    let term: Terminal | undefined;
    let fitAddon: FitAddon | undefined;
    let wiring: TerminalViewerWiring | undefined;
    let shellDown = false;

    const sendSize = (cols: number, rows: number): void =>
      socket.sendControl({ type: "resize", cols, rows });

    const onControl = (message: TerminalControlMessage): void => {
      if (!term) return;
      if (message.type === "exit") {
        shellDown = true;
        setExitCode(message.exitCode ?? null);
        setPhase("exited");
      } else if (message.type === "spawn_error") {
        shellDown = true;
        setSpawnError(
          typeof message.error === "string" && message.error ? message.error : null,
        );
        setPhase("spawn-failed");
      } else if (message.type === "unreachable") {
        setUnreachable(true);
      } else if (message.type === "reachable") {
        setUnreachable(false);
      } else if (message.type === "respawned") {
        resetScreenAndViewport(term);
        shellDown = false;
        setSpawnError(null);
        setPhase("live");
        sendSize(term.cols, term.rows);
        term.focus();
      }
    };

    const socket = createTerminalSocket(socketUrl, {
      onOpen: (replaysOverAnEarlierConnection) => {
        if (!term || !fitAddon) return;
        if (replaysOverAnEarlierConnection) resetScreenAndViewport(term);
        shellDown = false;
        setPhase("live");
        setUnreachable(false);
        fitAddon.fit();
        sendSize(term.cols, term.rows);
        term.focus();
      },
      onOutput: (output) => {
        if (!term) return;
        wiring?.scanOutput(output);
        term.write(output);
      },
      onControl,
      onClose: () => {
        if (!shellDown) setPhase("reconnecting");
      },
    });
    socketRef.current = socket;

    if (notifiedThemeRef.current !== theme) {
      notifiedThemeRef.current = theme;
      const notification = latestCallbacksRef.current.themeNotification(theme);
      if (notification) socket.sendInput(notification);
    }

    (async () => {
      await init();
      const ghostty = await Ghostty.load();
      if (disposed) return;

      const colors = latestCallbacksRef.current.colorsOf(theme);
      const terminal = new Terminal({
        ghostty,
        fontSize: 12,
        fontFamily:
          'ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, monospace',
        convertEol: false,
        scrollback: 5000,
        theme: {
          ...colors,
          cursor: colors.foreground,
          cursorAccent: colors.background,
        },
      });
      term = terminal;
      termRef.current = terminal;
      fitAddon = new FitAddon();
      terminal.loadAddon(fitAddon);
      terminal.open(container);

      wiring = latestCallbacksRef.current.wire(terminal, {
        sendInput: socket.sendInput,
        dropConnection: socket.dropConnection,
      });
      terminal.onResize(({ cols, rows }) => sendSize(cols, rows));

      socket.connect();
      fitAddon.fit();
      fitAddon.observeResize();
    })();

    return () => {
      disposed = true;
      wiring?.detach();
      socket.close();
      termRef.current = undefined;
      term?.dispose();
      removeTheCanvasDisposeLeavesBehind(container);
    };
  }, [socketUrl, theme, containerRef]);

  const respawn = useCallback(() => {
    socketRef.current?.sendControl({ type: "respawn" });
  }, []);

  return { phase, exitCode, spawnError, unreachable, termRef, respawn };
}
