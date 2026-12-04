import type { Terminal } from "ghostty-web";
import { useRef, useState } from "react";
import { readResolvedTheme, useResolvedTheme } from "@/hooks/use-resolved-theme";
import {
  type TerminalViewerLink,
  type TerminalViewerWiring,
  useTerminalViewer,
} from "@/hooks/use-terminal-viewer";
import { useTouchScroll } from "@/hooks/use-touch-scroll";
import { cn } from "@/lib/utils";
import { consumeCtrlArmed } from "@/workspace/ctrl-arm";
import { controlByte } from "@/workspace/mobile-keys";
import { registerTerminal } from "@/workspace/terminal-registry";
import type { ResolvedTheme } from "@/workspace/theme";
import { overrideKeySequence } from "./keys";
import { createOscColorScanner, type OscColorScanner } from "./osc-color";
import { createOsc52Scanner } from "./osc52";
import { keepsFocusOnFocusOut } from "./pane-focus";
import { attachScrollbarOverlay } from "./scrollbar-overlay";
import { attachWriteScrollPin } from "./write-scroll-pin";

interface E2eTerminalSeams {
  __terminal?: Terminal;
  __dropConnection?: () => void;
}

const KEY_HANDLED_BY_THE_PANE = true;
const KEY_LEFT_TO_GHOSTTY = false;

function terminalSocketUrl(terminalId: number): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}/ws/terminal/${terminalId}/`;
}

function cssVar(name: string, fallback: string): string {
  if (typeof document === "undefined") return fallback;
  const value = getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim();
  return value || fallback;
}

function terminalColors(theme: ResolvedTheme) {
  const dark = theme === "dark";
  return {
    background: cssVar("--pane", dark ? "#0d1015" : "#f8fafc"),
    foreground: cssVar("--foreground", dark ? "#c9d1d9" : "#1c2530"),
    selectionBackground: cssVar("--selection", dark ? "#2a4a6e" : "#b6d4f5"),
    selectionForeground: cssVar("--bright", dark ? "#e6edf3" : "#0f141a"),
  };
}

interface TerminalPaneProps {
  terminalId: number;
  dropTarget: string;
  onDropFiles: (files: File[]) => void;
  onKeyboardFocusChange?: (focused: boolean) => void;
}

export function TerminalPane({
  terminalId,
  dropTarget,
  onDropFiles,
  onKeyboardFocusChange,
}: TerminalPaneProps) {
  const paneRef = useRef<HTMLDivElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const scrollbarTrackRef = useRef<HTMLDivElement>(null);
  const scrollbarThumbRef = useRef<HTMLDivElement>(null);
  const [blockedCopy, setBlockedCopy] = useState<string | null>(null);
  const [isFileDragOver, setIsFileDragOver] = useState(false);
  const keyboardFocusReportedRef = useRef(false);
  const theme = useResolvedTheme();
  const linkRef = useRef<TerminalViewerLink | null>(null);
  const oscColorScannerOutlivingThemeRebuilds = useRef<{
    terminalId: number;
    scanner: OscColorScanner;
  } | null>(null);
  if (oscColorScannerOutlivingThemeRebuilds.current?.terminalId !== terminalId) {
    oscColorScannerOutlivingThemeRebuilds.current = {
      terminalId,
      scanner: createOscColorScanner({
        colors: () => terminalColors(readResolvedTheme()),
        reply: (data) => linkRef.current?.sendInput(data),
      }),
    };
  }
  const oscColor = oscColorScannerOutlivingThemeRebuilds.current.scanner;

  const copyToClipboard = (text: string) => {
    const written = navigator.clipboard?.writeText(text);
    if (!written) {
      setBlockedCopy(text);
      return;
    }
    written.then(() => setBlockedCopy(null)).catch(() => setBlockedCopy(text));
  };

  const wire = (terminal: Terminal, link: TerminalViewerLink): TerminalViewerWiring => {
    linkRef.current = link;
    const scanForCopies = createOsc52Scanner(copyToClipboard);

    const detachScrollbar =
      scrollbarTrackRef.current && scrollbarThumbRef.current
        ? attachScrollbarOverlay(
            terminal,
            scrollbarTrackRef.current,
            scrollbarThumbRef.current,
          )
        : undefined;
    const detachWritePin = attachWriteScrollPin(terminal);

    terminal.attachCustomKeyEventHandler((event) => {
      const sequence = overrideKeySequence(event);
      if (sequence === null) return KEY_LEFT_TO_GHOSTTY;
      link.sendInput(sequence);
      return KEY_HANDLED_BY_THE_PANE;
    });
    const host = paneRef.current as E2eTerminalSeams | null;
    if (host) {
      host.__terminal = terminal;
      host.__dropConnection = link.dropConnection;
    }

    terminal.onData((data) => {
      if (consumeCtrlArmed()) {
        const control = controlByte(data);
        link.sendInput(control ?? data);
        return;
      }
      link.sendInput(data);
    });

    const unregister = registerTerminal(terminalId, {
      sendText: link.sendInput,
      paste: (text) => terminal.paste(text),
      focus: () => terminal.focus(),
      isFocused: () =>
        terminal.textarea != null && document.activeElement === terminal.textarea,
    });

    return {
      scanOutput: (output) => {
        scanForCopies(output);
        oscColor.scan(output);
      },
      detach: () => {
        linkRef.current = null;
        unregister();
        if (host) {
          host.__terminal = undefined;
          host.__dropConnection = undefined;
        }
        detachScrollbar?.();
        detachWritePin();
      },
    };
  };

  const { phase, exitCode, spawnError, unreachable, termRef, respawn } =
    useTerminalViewer({
      socketUrl: terminalSocketUrl(terminalId),
      containerRef,
      theme,
      colorsOf: terminalColors,
      themeNotification: oscColor.themeNotification,
      wire,
    });

  useTouchScroll(containerRef, termRef);

  const onPasteCapture = (event: React.ClipboardEvent) => {
    const files = event.clipboardData?.files;
    if (!files || files.length === 0) return;
    event.preventDefault();
    event.stopPropagation();
    onDropFiles(Array.from(files));
  };

  const reportKeyboardFocus = (focused: boolean) => {
    if (focused === keyboardFocusReportedRef.current) return;
    keyboardFocusReportedRef.current = focused;
    onKeyboardFocusChange?.(focused);
  };
  const onFocusWithinPane = (event: React.FocusEvent) => {
    if (containerRef.current?.contains(event.target)) reportKeyboardFocus(true);
  };
  const onBlurWithinPane = (event: React.FocusEvent) => {
    const container = containerRef.current;
    if (!container?.contains(event.target)) return;
    reportKeyboardFocus(
      keepsFocusOnFocusOut(event.relatedTarget, (node) => container.contains(node)),
    );
  };

  const dragHasFiles = (event: React.DragEvent): boolean =>
    Array.from(event.dataTransfer.types).includes("Files");
  const onDragOver = (event: React.DragEvent) => {
    if (!dragHasFiles(event)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
    setIsFileDragOver(true);
  };
  const onDragLeave = () => setIsFileDragOver(false);
  const onDrop = (event: React.DragEvent) => {
    if (!dragHasFiles(event)) return;
    event.preventDefault();
    setIsFileDragOver(false);
    const files = Array.from(event.dataTransfer.files);
    if (files.length) onDropFiles(files);
  };

  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: drag-and-drop is a pointer-only affordance over the terminal canvas; ⌘V (a keyboard path, handled by the capture-phase paste listener) sends the same files, so the drop zone needs no role. The focus handlers only watch focus enter and leave the terminal inside.
    <div
      ref={paneRef}
      onDragOver={onDragOver}
      onDragLeave={onDragLeave}
      onDrop={onDrop}
      onPasteCapture={onPasteCapture}
      onFocus={onFocusWithinPane}
      onBlur={onBlurWithinPane}
      className={cn(
        "relative h-full w-full overflow-hidden bg-pane p-2",
        isFileDragOver && "ring-2 ring-inset ring-primary-edge",
      )}
      data-testid="terminal-pane"
    >
      <div
        ref={containerRef}
        className={cn(
          "h-full w-full caret-transparent leading-[0] pointer-coarse:touch-none",
          unreachable && "opacity-50",
        )}
      />
      <div
        ref={scrollbarTrackRef}
        className="pointer-events-none absolute inset-y-2 right-1 w-2 rounded-full bg-foreground/10 opacity-0"
        data-testid="terminal-scrollbar"
      >
        <div
          ref={scrollbarThumbRef}
          className="absolute inset-x-0 rounded-full bg-foreground/40"
        />
      </div>
      {unreachable && <UnreachableBanner />}
      {blockedCopy !== null && (
        <ClipboardPrompt
          text={blockedCopy}
          onDismiss={() => {
            setBlockedCopy(null);
            termRef.current?.focus();
          }}
        />
      )}
      {isFileDragOver && <DropHint target={dropTarget} />}
      {phase === "reconnecting" && <ReconnectingOverlay />}
      {phase === "exited" && <ExitedCard exitCode={exitCode} onRespawn={respawn} />}
      {phase === "spawn-failed" && (
        <SpawnErrorCard error={spawnError} onRetry={respawn} />
      )}
    </div>
  );
}

function UnreachableBanner() {
  return (
    <div
      className="absolute inset-x-0 top-0 border-b border-attention/40 bg-attention/10 px-2.5 py-1 text-center text-[10px] text-attention"
      data-testid="terminal-unreachable"
    >
      machine unreachable — shell may still be running
    </div>
  );
}

function ClipboardPrompt({ text, onDismiss }: { text: string; onDismiss: () => void }) {
  return (
    <div
      className="absolute inset-x-2 bottom-2 flex items-center gap-2 rounded-md border border-border bg-surface px-3 py-2 shadow-[0_8px_24px_rgba(0,0,0,.45)]"
      data-testid="terminal-clipboard-prompt"
    >
      <span className="flex-1 truncate text-[11px] text-dim">
        The Terminal wants to copy{" "}
        <span className="text-bright">{summarize(text)}</span>
      </span>
      <button
        type="button"
        data-testid="terminal-clipboard-copy"
        onClick={() => {
          const written = navigator.clipboard?.writeText(text);
          if (written) written.finally(onDismiss);
          else onDismiss();
        }}
        className="rounded-[7px] border border-primary-edge bg-primary px-2.5 py-1 text-[11px] text-primary-foreground hover:bg-primary-hover"
      >
        Copy
      </button>
      <button
        type="button"
        onClick={onDismiss}
        aria-label="Dismiss"
        className="px-1 text-[11px] text-dim hover:text-bright"
      >
        ✕
      </button>
    </div>
  );
}

function summarize(text: string): string {
  const line = text.replace(/\s+/g, " ").trim();
  return line.length > 60 ? `${line.slice(0, 60)}…` : line;
}

function DropHint({ target }: { target: string }) {
  return (
    <div
      className="pointer-events-none absolute inset-0 flex items-center justify-center bg-pane/40"
      data-testid="terminal-drop-hint"
    >
      <span className="rounded-md border border-primary-edge bg-surface px-3 py-1.5 text-[11px] text-bright">
        drop to send to {target}
      </span>
    </div>
  );
}

function ReconnectingOverlay() {
  return (
    <div
      className="absolute inset-0 flex items-center justify-center bg-pane/70 backdrop-blur-[1px]"
      data-testid="terminal-reconnecting"
    >
      <span className="rounded-md border border-border bg-surface px-3 py-1.5 text-[11px] text-dim">
        Reconnecting…
      </span>
    </div>
  );
}

function ExitedCard({
  exitCode,
  onRespawn,
}: {
  exitCode: number | null;
  onRespawn: () => void;
}) {
  return (
    <div
      className="absolute inset-0 flex items-center justify-center bg-pane/85"
      data-testid="terminal-exited"
    >
      <div className="flex max-w-xs flex-col items-center gap-2.5 px-6 text-center">
        <span className="text-[13px] text-danger">Terminal exited</span>
        <p className="text-[11px] leading-relaxed text-dim">
          {exitCode == null
            ? "The shell ended."
            : `The shell ended with exit code ${exitCode}.`}
        </p>
        <button
          type="button"
          onClick={onRespawn}
          data-testid="terminal-respawn"
          className="rounded-[7px] border border-primary-edge bg-primary px-3.5 py-1.5 text-xs text-primary-foreground hover:bg-primary-hover"
        >
          Respawn
        </button>
      </div>
    </div>
  );
}

function SpawnErrorCard({
  error,
  onRetry,
}: {
  error: string | null;
  onRetry: () => void;
}) {
  return (
    <div
      className="absolute inset-0 flex items-center justify-center bg-pane/85"
      data-testid="terminal-spawn-error"
    >
      <div className="flex max-w-sm flex-col items-center gap-2.5 px-6 text-center">
        <span className="text-[13px] text-danger">Terminal failed to spawn</span>
        <p className="max-h-32 overflow-auto text-[11px] leading-relaxed break-all whitespace-pre-wrap text-dim">
          {error || "The Outpost reported no reason."}
        </p>
        <button
          type="button"
          onClick={onRetry}
          data-testid="terminal-retry-spawn"
          className="rounded-[7px] border border-primary-edge bg-primary px-3.5 py-1.5 text-xs text-primary-foreground hover:bg-primary-hover"
        >
          Retry
        </button>
      </div>
    </div>
  );
}
