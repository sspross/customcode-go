import { RELEASES_URL } from "@/lib/releases";
import { Modal } from "@/workspace/modal";

export interface ShortcutReferenceRow {
  keys: string;
  meaning: string;
}

export const SHORTCUT_REFERENCE: ShortcutReferenceRow[] = [
  { keys: "⌘D", meaning: "Split the focused pane vertically" },
  { keys: "⇧⌘D", meaning: "Split the focused pane horizontally" },
  { keys: "⌘O", meaning: "Open this Project in local VS Code over the editor tunnel" },
  { keys: "Esc", meaning: "Leave the machine or rucksack view" },
];

export const CTRL_GOES_TO_THE_SHELL_NOTE: string =
  "⌃ chords are never intercepted — every Ctrl combination goes straight to the shell (⌃C, ⌃D, ⌃B, ⌃O, ⌃1…9 …).";

export function ShortcutsModal({
  onClose,
  version,
}: {
  onClose: () => void;
  version?: string;
}) {
  return (
    <Modal title="Keyboard shortcuts" onClose={onClose} widthClass="w-[520px]">
      <p className="text-[11px] leading-relaxed text-dim">
        ⌘ drives the workspace; everything else is typing, and reaches the shell as
        typed.
      </p>
      <div className="flex flex-col gap-[7px]" data-testid="shortcut-reference">
        {SHORTCUT_REFERENCE.map((row) => (
          <div key={row.keys} className="flex items-baseline gap-3">
            <span className="w-[104px] flex-none rounded border border-border bg-panel px-1.5 py-0.5 text-center font-mono text-[11px] leading-none text-mid">
              {row.keys}
            </span>
            <span className="min-w-0 flex-1 text-[11px] leading-relaxed text-dim">
              {row.meaning}
            </span>
          </div>
        ))}
      </div>
      <p className="border-t border-border pt-3 text-[10px] leading-relaxed text-faint">
        {CTRL_GOES_TO_THE_SHELL_NOTE}
      </p>
      {version && (
        <p className="text-[11px] text-mid" data-testid="shortcuts-version">
          <span className="text-primary-edge">◧</span> customcode{" "}
          <a
            href={RELEASES_URL}
            target="_blank"
            rel="noreferrer"
            title="customcode version · open the releases page"
            data-testid="shortcuts-version-link"
            className="text-faint underline decoration-border underline-offset-2 hover:text-bright"
          >
            {version}
          </a>
        </p>
      )}
    </Modal>
  );
}
