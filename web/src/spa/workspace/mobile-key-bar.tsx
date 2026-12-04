import { useRef, useState, useSyncExternalStore } from "react";
import { useLongPress } from "@/hooks/use-long-press";
import { cn } from "@/lib/utils";
import {
  isCtrlArmed,
  setCtrlArmed,
  subscribeCtrlArmed,
  toggleCtrlArmed,
} from "@/workspace/ctrl-arm";
import { DictationSheet } from "@/workspace/dictation-sheet";
import {
  ARROW_DOWN,
  ARROW_LEFT,
  ARROW_RIGHT,
  ARROW_UP,
  CLEAR_COMMAND,
  CTRL_SHORTCUT_LETTERS,
  controlByte,
  ENTER,
  ESC,
  TAB,
} from "@/workspace/mobile-keys";
import { extractPasteContent } from "@/workspace/paste-content";
import { getTerminalHandle } from "@/workspace/terminal-registry";

const DICTATION_LONG_PRESS_MS = 500;

interface MobileKeyBarProps {
  focusedTerminalId: number | null;
  showToast: (message: string) => void;
  onPasteFiles: (terminalId: number, files: File[]) => void;
}

export function MobileKeyBar({
  focusedTerminalId,
  showToast,
  onPasteFiles,
}: MobileKeyBarProps) {
  const ctrlArmed = useSyncExternalStore(subscribeCtrlArmed, isCtrlArmed, isCtrlArmed);

  const handle = () =>
    focusedTerminalId != null ? getTerminalHandle(focusedTerminalId) : undefined;

  const [dictating, setDictating] = useState(false);
  const dictationTextareaRef = useRef<HTMLTextAreaElement>(null);
  const pastePress = useLongPress(DICTATION_LONG_PRESS_MS, () => setDictating(true));

  const send = (sequence: string) => {
    handle()?.sendText(sequence);
  };

  const keepKeyboardUp = () => {
    const h = handle();
    if (h && !h.isFocused()) h.focus();
  };

  const releasePaste = () => {
    const outcome = pastePress.release();
    if (outcome === "press") paste();
    if (outcome === "long-press") dictationTextareaRef.current?.focus();
  };

  const closeDictation = () => {
    setDictating(false);
    handle()?.focus();
  };

  const pasteDictation = (text: string, submit: boolean) => {
    const h = handle();
    setDictating(false);
    if (!h) return;
    h.paste(text);
    if (submit) h.sendText(ENTER);
    h.focus();
  };

  const paste = () => {
    const h = handle();
    if (h == null || focusedTerminalId == null) return;
    const clipboard = navigator.clipboard;
    if (!clipboard) {
      showToast("Clipboard unavailable here.");
      return;
    }
    if (typeof clipboard.read !== "function") {
      clipboard
        .readText()
        .then((text) => {
          if (!text) {
            showToast("Nothing to paste.");
            return;
          }
          h.paste(text);
          h.focus();
        })
        .catch((error) => showToast(clipboardErrorMessage(error)));
      return;
    }
    clipboard
      .read()
      .then(async (items) => {
        const { files, text } = await extractPasteContent(items);
        if (files.length > 0) {
          onPasteFiles(focusedTerminalId, files);
          return;
        }
        if (!text) {
          showToast("Nothing to paste.");
          return;
        }
        h.paste(text);
        h.focus();
      })
      .catch((error) => showToast(clipboardErrorMessage(error)));
  };

  return (
    <>
      <div
        className="flex flex-none items-center gap-1 overflow-x-auto border-t border-border bg-panel px-1.5 py-1"
        data-testid="mobile-key-bar"
      >
        <KeyCap
          label="esc"
          title="Escape"
          onPress={() => send(ESC)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="tab"
          title="Tab"
          onPress={() => send(TAB)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="ctrl"
          title={ctrlArmed ? "Ctrl armed — tap a key" : "Ctrl (tap, then a key)"}
          active={ctrlArmed}
          onPress={toggleCtrlArmed}
          onRelease={keepKeyboardUp}
        />
        {ctrlArmed &&
          CTRL_SHORTCUT_LETTERS.map((letter) => (
            <KeyCap
              key={letter}
              label={`^${letter.toUpperCase()}`}
              title={`Send Ctrl-${letter.toUpperCase()}`}
              testId={`mobile-key-ctrl-${letter}`}
              onPress={() => {
                setCtrlArmed(false);
                send(controlByte(letter) ?? letter);
              }}
              onRelease={keepKeyboardUp}
            />
          ))}
        <KeyCap
          label="←"
          title="Left"
          onPress={() => send(ARROW_LEFT)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="↓"
          title="Down"
          onPress={() => send(ARROW_DOWN)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="↑"
          title="Up"
          onPress={() => send(ARROW_UP)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="→"
          title="Right"
          onPress={() => send(ARROW_RIGHT)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="/clear"
          title="Type /clear"
          testId="mobile-key-clear"
          onPress={() => send(CLEAR_COMMAND)}
          onRelease={keepKeyboardUp}
        />
        <KeyCap
          label="paste"
          title="Paste from clipboard (hold to write or dictate)"
          onPress={pastePress.begin}
          onRelease={releasePaste}
          onCancel={pastePress.abort}
        />
        <KeyCap
          label="⏎"
          title="Enter"
          testId="mobile-key-enter"
          onPress={() => send(ENTER)}
          onRelease={keepKeyboardUp}
        />
      </div>
      {dictating && (
        <DictationSheet
          textareaRef={dictationTextareaRef}
          onPaste={pasteDictation}
          onClose={closeDictation}
        />
      )}
    </>
  );
}

function clipboardErrorMessage(error: unknown): string {
  const name = error instanceof Error && error.name ? ` (${error.name})` : "";
  return `Couldn't read the clipboard${name}.`;
}

function KeyCap({
  label,
  title,
  testId,
  onPress,
  onRelease,
  onCancel,
  active,
}: {
  label: string;
  title: string;
  testId?: string;
  onPress: () => void;
  onRelease?: () => void;
  onCancel?: () => void;
  active?: boolean;
}) {
  return (
    <button
      type="button"
      tabIndex={-1}
      title={title}
      aria-label={title}
      data-testid={testId ?? `mobile-key-${label}`}
      data-active={active ? "true" : undefined}
      onPointerDown={(event) => {
        event.preventDefault();
        onPress();
      }}
      onPointerUp={onRelease}
      onPointerCancel={onCancel}
      onContextMenu={(event) => event.preventDefault()}
      className={cn(
        "flex h-9 min-w-7 flex-auto touch-manipulation select-none items-center justify-center rounded-md border px-1 text-[12px] leading-none [-webkit-touch-callout:none]",
        active
          ? "border-primary-edge bg-primary text-primary-foreground"
          : "border-border bg-surface text-mid hover:bg-hover hover:text-bright",
      )}
    >
      {label}
    </button>
  );
}
