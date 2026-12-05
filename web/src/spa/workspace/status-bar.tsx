import { useState } from "react";
import { CSRF_FORM_FIELD_NAME, readCsrfCookie } from "@/api/csrf";
import { NotebookIcon } from "@/workspace/icons";
import { ShortcutsModal } from "@/workspace/shortcuts-modal";
import type { SidebarView } from "@/workspace/sidebar-view";
import { SidebarViewSwitch } from "@/workspace/sidebar-view-switch";
import { modeGlyph, modeLabel, type ThemeMode } from "@/workspace/theme";
import { useTheme } from "@/workspace/use-theme";

interface StatusBarProps {
  username?: string;
  version?: string;
  isMobile?: boolean;
  keyboardOpen?: boolean;
  inspectorAvailable?: boolean;
  onToggleSidebar?: () => void;
  onToggleInspector?: () => void;
  notebookOpen?: boolean;
  onToggleNotebook?: () => void;
  sidebarView: SidebarView;
  onSidebarViewChange: (next: SidebarView) => void;
}

const SHORTCUTS: string[] = ["⌘D split", "⌘O editor"];

function ThemeToggle({
  mode,
  cycle,
  className,
}: {
  mode: ThemeMode;
  cycle: () => void;
  className: string;
}) {
  return (
    <button
      type="button"
      onClick={cycle}
      title={`Theme: ${modeLabel(mode)} (click to change)`}
      aria-label={`Theme: ${modeLabel(mode)}. Click to change.`}
      data-testid="theme-toggle"
      data-theme-mode={mode}
      className={className}
    >
      {modeGlyph(mode)}
    </button>
  );
}

export function StatusBar({
  username,
  version,
  isMobile,
  keyboardOpen = false,
  inspectorAvailable = true,
  onToggleSidebar,
  onToggleInspector,
  notebookOpen,
  onToggleNotebook,
  sidebarView,
  onSidebarViewChange,
}: StatusBarProps) {
  const { mode, cycle } = useTheme();
  const [shortcutsOpen, setShortcutsOpen] = useState<boolean>(false);

  if (isMobile) {
    return (
      <footer
        className="flex flex-none items-center border-t border-border bg-panel px-1 py-[5px] text-[11px] text-faint"
        data-testid="mobile-status-bar"
        style={{
          paddingBottom: keyboardOpen ? "5px" : "calc(5px + var(--safe-area-bottom))",
        }}
      >
        <button
          type="button"
          title="Projects & Machines"
          aria-label="Toggle Projects and Machines"
          data-testid="mobile-sidebar-toggle"
          onClick={onToggleSidebar}
          className="flex h-10 w-10 items-center justify-center rounded-md text-[15px] text-mid hover:bg-hover"
        >
          ☰
        </button>
        <div className="flex-1" />
        <ThemeToggle
          mode={mode}
          cycle={cycle}
          className="flex h-10 w-10 items-center justify-center rounded-md text-[15px] text-mid hover:bg-hover"
        />
        {onToggleNotebook && (
          <button
            type="button"
            title="Notebook"
            aria-label="Toggle the Notebook"
            aria-pressed={notebookOpen ?? false}
            data-testid="mobile-notebook-toggle"
            onClick={onToggleNotebook}
            className={
              notebookOpen
                ? "flex h-10 w-10 items-center justify-center rounded-md text-mid hover:bg-hover"
                : "flex h-10 w-10 items-center justify-center rounded-md text-faint hover:bg-hover hover:text-mid"
            }
          >
            <NotebookIcon />
          </button>
        )}
        <button
          type="button"
          title="Inspector"
          aria-label="Toggle the Inspector"
          data-testid="mobile-inspector-toggle"
          onClick={onToggleInspector}
          className={
            inspectorAvailable
              ? "flex h-10 w-10 items-center justify-center rounded-md text-[15px] text-mid hover:bg-hover"
              : "invisible flex h-10 w-10 items-center justify-center"
          }
          tabIndex={inspectorAvailable ? undefined : -1}
          aria-hidden={inspectorAvailable ? undefined : true}
        >
          ⓘ
        </button>
      </footer>
    );
  }

  return (
    <footer className="flex flex-none items-center gap-3.5 border-t border-border bg-panel px-3.5 py-[5px] text-[11px] text-faint">
      <SidebarViewSwitch view={sidebarView} onChange={onSidebarViewChange} />
      <div className="flex-1" />
      <button
        type="button"
        onClick={() => setShortcutsOpen(true)}
        title="Keyboard shortcuts — click for the full reference"
        aria-label="Keyboard shortcuts — click for the full reference"
        data-testid="shortcuts-button"
        className="flex items-center gap-3.5 text-faint hover:text-mid"
      >
        {SHORTCUTS.map((shortcut) => (
          <span key={shortcut}>{shortcut}</span>
        ))}
      </button>
      {shortcutsOpen && (
        <ShortcutsModal version={version} onClose={() => setShortcutsOpen(false)} />
      )}
      <span className="h-3 w-px bg-edge" aria-hidden="true" />
      {onToggleNotebook && (
        <button
          type="button"
          onClick={onToggleNotebook}
          aria-pressed={notebookOpen ?? false}
          title="Toggle the Notebook"
          aria-label="Toggle the Notebook"
          data-testid="notebook-toggle"
          className={notebookOpen ? "text-mid" : "text-faint hover:text-mid"}
        >
          <NotebookIcon />
        </button>
      )}
      <ThemeToggle
        mode={mode}
        cycle={cycle}
        className="text-[13px] leading-none text-faint hover:text-mid"
      />
      {username && <span>{username}</span>}
      <LogoutForm />
    </footer>
  );
}

function LogoutForm() {
  const csrfToken = readCsrfCookie() ?? "";
  return (
    <form method="post" action="/accounts/logout/">
      <input type="hidden" name={CSRF_FORM_FIELD_NAME} value={csrfToken} />
      <button type="submit" className="hover:text-mid">
        log out
      </button>
    </form>
  );
}
