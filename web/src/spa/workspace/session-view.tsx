import { type RefObject, useCallback, useRef, useState } from "react";
import type { AgentState, LayoutNode, Project } from "@/api/types";
import { paneFocusLook, paneFocusState } from "@/components/terminal/pane-focus";
import { TerminalPane } from "@/components/terminal/terminal-pane";
import { useKeyedTimeouts } from "@/hooks/use-keyed-timeouts";
import { cn } from "@/lib/utils";
import { AgentStateMark } from "@/workspace/agent-state";
import { TerminalIcon } from "@/workspace/icons";
import { expandVisibleSizes, paneIds, type SplitDir } from "@/workspace/layout";
import { MarkSpinner } from "@/workspace/mark-spinner";
import {
  ADD_A_PROJECT,
  ENROLL_A_MACHINE,
  OPEN_A_TERMINAL,
} from "@/workspace/next-action";
import { type PlacedDivider, placeLayout, type Rect } from "@/workspace/place-layout";
import type { TerminalOffer } from "@/workspace/terminal-offer";
import { useSplitDrag } from "@/workspace/use-split-drag";

export const DOCK_ROW_HEIGHT_PX = 23;
const HEADER_DOUBLE_CLICK_MS = 400;

interface SessionViewProps {
  project: Project | null;
  layout: LayoutNode | null;
  openFailed: boolean;
  sessionLoaded: boolean;
  machinesLoaded: boolean;
  hasMachine: boolean;
  terminalOffer: TerminalOffer;
  focusedTerminalId: number | null;
  terminalAgentState: (terminalId: number) => AgentState | undefined;
  onFocusTerminal: (terminalId: number) => void;
  onSplit: (terminalId: number, dir: SplitDir) => void;
  onToggleMinified: (terminalId: number) => void;
  onMinimizeOthers: (terminalId: number) => void;
  onClose: (terminalId: number) => void;
  onDropFiles: (terminalId: number, files: File[]) => void;
  onOpenTerminal: () => void;
  onResize: (path: number[], sizes: number[]) => void;
  onCommitLayout: () => void;
  onAddMachine: () => void;
  onNewProject: () => void;
  onLinkMachine: (project: Project) => void;
}

export function SessionView({
  project,
  layout,
  openFailed,
  sessionLoaded,
  machinesLoaded,
  hasMachine,
  terminalOffer,
  focusedTerminalId,
  terminalAgentState,
  onFocusTerminal,
  onSplit,
  onToggleMinified,
  onMinimizeOthers,
  onClose,
  onDropFiles,
  onOpenTerminal,
  onResize,
  onCommitLayout,
  onAddMachine,
  onNewProject,
  onLinkMachine,
}: SessionViewProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  const layoutRef = useRef(layout);
  layoutRef.current = layout;
  const {
    schedule: scheduleRestore,
    cancel: cancelRestore,
    cancelAll: cancelAllRestores,
  } = useKeyedTimeouts<number>();

  const restoreFromHeader = (terminalId: number, clickCount: number) => {
    cancelRestore(terminalId);
    if (clickCount === 0) {
      onToggleMinified(terminalId);
      return;
    }
    scheduleRestore(
      terminalId,
      () => {
        const tree = layoutRef.current;
        if (tree && paneIds(tree).includes(terminalId)) onToggleMinified(terminalId);
      },
      HEADER_DOUBLE_CLICK_MS,
    );
  };

  if (!project) {
    if (!machinesLoaded) return <div className="flex flex-1" />;
    return (
      <div className="flex flex-1 items-center justify-center">
        <button
          type="button"
          onClick={hasMachine ? onNewProject : onAddMachine}
          data-testid="session-next-action"
          className="rounded-md border border-primary-edge bg-primary px-3.5 py-1.5 text-xs text-primary-foreground hover:bg-primary-hover"
        >
          {hasMachine ? ADD_A_PROJECT : ENROLL_A_MACHINE}
        </button>
      </div>
    );
  }
  if (project.machine_id == null) {
    return (
      <div
        className="flex flex-1 flex-col items-center justify-center gap-2.5"
        data-testid="session-unlinked"
      >
        {project.enrollment_hint && (
          <span className="text-[11px] text-dim">was: {project.enrollment_hint}</span>
        )}
        <button
          type="button"
          onClick={() => onLinkMachine(project)}
          data-testid="session-link-machine"
          className="rounded-md border border-primary-edge bg-primary px-3.5 py-1.5 text-xs text-primary-foreground hover:bg-primary-hover"
        >
          Link Machine
        </button>
      </div>
    );
  }
  if (openFailed) {
    return (
      <div className="flex flex-1 items-center justify-center text-xs text-dim">
        Could not open this Project.
      </div>
    );
  }
  if (!layout) {
    if (sessionLoaded) {
      return (
        <EmptySession terminalOffer={terminalOffer} onOpenTerminal={onOpenTerminal} />
      );
    }
    return (
      <div className="flex flex-1 items-center justify-center">
        <MarkSpinner className="text-sm text-dim" />
      </div>
    );
  }

  const { panes, dividers, topDockTerminalIds, bottomDockTerminalIds } =
    placeLayout(layout);
  const dockTopPx = topDockTerminalIds.length * DOCK_ROW_HEIGHT_PX;
  const dockBottomPx = bottomDockTerminalIds.length * DOCK_ROW_HEIGHT_PX;
  const bandPx = dockTopPx + dockBottomPx;

  const topRowOf = new Map(topDockTerminalIds.map((id, row) => [id, row]));
  const bottomRowOf = new Map(bottomDockTerminalIds.map((id, row) => [id, row]));
  const rectOf = new Map(panes.map(({ terminalId, rect }) => [terminalId, rect]));

  return (
    <div ref={rootRef} className="relative min-h-0 min-w-0 flex-1">
      {paneIds(layout).map((terminalId) => {
        const topRow = topRowOf.get(terminalId);
        const bottomRow = bottomRowOf.get(terminalId);
        const rect = rectOf.get(terminalId);
        const minified = topRow !== undefined || bottomRow !== undefined;
        let style: React.CSSProperties;
        if (topRow !== undefined) style = topDockRowStyle(topRow);
        else if (bottomRow !== undefined)
          style = bottomDockRowStyle(bottomRow, bottomDockTerminalIds.length);
        else if (rect !== undefined) style = rectStyle(rect, dockTopPx, bandPx);
        else return null;
        return (
          <div key={terminalId} className="absolute overflow-hidden" style={style}>
            <Pane
              project={project}
              terminalOffer={terminalOffer}
              terminalId={terminalId}
              focused={terminalId === focusedTerminalId}
              agentState={terminalAgentState(terminalId)}
              minified={minified}
              onFocus={onFocusTerminal}
              onSplit={onSplit}
              onToggleMinified={(id) => {
                cancelRestore(id);
                onToggleMinified(id);
              }}
              onRestoreHeader={restoreFromHeader}
              onMinimizeOthers={(id) => {
                cancelAllRestores();
                onMinimizeOthers(id);
              }}
              onClose={(id) => {
                cancelRestore(id);
                onClose(id);
              }}
              onDropFiles={onDropFiles}
            />
          </div>
        );
      })}
      {dividers.map((divider) => (
        <DividerHandle
          key={`${divider.path.join("-")}:${divider.dividerIndex}`}
          divider={divider}
          rootRef={rootRef}
          dockTopPx={dockTopPx}
          bandPx={bandPx}
          onResize={onResize}
          onCommitLayout={onCommitLayout}
        />
      ))}
    </div>
  );
}

function EmptySession({
  terminalOffer,
  onOpenTerminal,
}: {
  terminalOffer: TerminalOffer;
  onOpenTerminal: () => void;
}) {
  const waits = terminalOffer.kind !== "open";
  return (
    <div
      className="flex flex-1 flex-col items-center justify-center gap-2.5"
      data-testid="session-empty"
    >
      {terminalOffer.kind !== "open" && (
        <p
          data-testid="session-terminal-waits"
          data-waits-for={terminalOffer.kind}
          className={cn(
            "flex max-w-[420px] items-center gap-1.5 px-4 text-center text-[11px]",
            terminalOffer.kind === "failed" ? "text-danger" : "text-dim",
          )}
        >
          {terminalOffer.kind === "applying" && <MarkSpinner />}
          <span>{terminalOffer.notice}</span>
        </p>
      )}
      <button
        type="button"
        onClick={onOpenTerminal}
        disabled={waits}
        data-testid="session-open-terminal"
        className={cn(
          "rounded-[7px] border border-primary-edge bg-primary px-3.5 py-1.5 text-xs text-primary-foreground",
          waits ? "cursor-not-allowed opacity-40" : "hover:bg-primary-hover",
        )}
      >
        {OPEN_A_TERMINAL}
      </button>
    </div>
  );
}

function rectStyle(rect: Rect, dockTopPx: number, bandPx: number): React.CSSProperties {
  const horizontal = { left: `${rect.left}%`, width: `${rect.width}%` };
  if (bandPx <= 0) {
    return { ...horizontal, top: `${rect.top}%`, height: `${rect.height}%` };
  }
  return {
    ...horizontal,
    top: below(rect.top, dockTopPx, bandPx),
    height: `calc((100% - ${bandPx}px) * ${rect.height / 100})`,
  };
}

function below(percent: number, dockTopPx: number, bandPx: number): string {
  return `calc(${dockTopPx}px + (100% - ${bandPx}px) * ${percent / 100})`;
}

function topDockRowStyle(row: number): React.CSSProperties {
  return {
    left: 0,
    width: "100%",
    top: `${row * DOCK_ROW_HEIGHT_PX}px`,
    height: `${DOCK_ROW_HEIGHT_PX}px`,
  };
}

function bottomDockRowStyle(row: number, count: number): React.CSSProperties {
  return {
    left: 0,
    width: "100%",
    bottom: `${(count - 1 - row) * DOCK_ROW_HEIGHT_PX}px`,
    height: `${DOCK_ROW_HEIGHT_PX}px`,
  };
}

function DividerHandle({
  divider,
  rootRef,
  dockTopPx,
  bandPx,
  onResize,
  onCommitLayout,
}: {
  divider: PlacedDivider;
  rootRef: RefObject<HTMLDivElement | null>;
  dockTopPx: number;
  bandPx: number;
  onResize: (path: number[], sizes: number[]) => void;
  onCommitLayout: () => void;
}) {
  const { dir, sizes, dividerIndex, splitRect, path, storedSizes, visibleIndices } =
    divider;
  const isRow = dir === "row";
  const applySizes = useCallback(
    (targetPath: number[], visibleSizes: number[]) =>
      onResize(
        targetPath,
        expandVisibleSizes(storedSizes, visibleIndices, visibleSizes),
      ),
    [onResize, storedSizes, visibleIndices],
  );
  const startDrag = useSplitDrag(applySizes, onCommitLayout);
  const boundaryFraction = sizes
    .slice(0, dividerIndex + 1)
    .reduce((sum, size) => sum + size, 0);

  const seamPercent = splitRect.top + splitRect.height * boundaryFraction;
  const style: React.CSSProperties = isRow
    ? {
        left: `calc(${splitRect.left + splitRect.width * boundaryFraction}% - 2.5px)`,
        top: below(splitRect.top, dockTopPx, bandPx),
        width: "5px",
        height: `calc((100% - ${bandPx}px) * ${splitRect.height / 100})`,
      }
    : {
        left: `${splitRect.left}%`,
        top: `calc(${below(seamPercent, dockTopPx, bandPx)} - 2.5px)`,
        width: `${splitRect.width}%`,
        height: "5px",
      };

  return (
    <div
      data-testid="pane-divider"
      aria-hidden="true"
      onMouseDown={(event) => {
        const root = rootRef.current;
        if (!root) return;
        const bounds = root.getBoundingClientRect();
        const regionHeight = bounds.height - bandPx;
        const regionTop = bounds.top + dockTopPx;
        const total = isRow
          ? bounds.width * (splitRect.width / 100)
          : regionHeight * (splitRect.height / 100);
        const origin = isRow
          ? bounds.left + bounds.width * (splitRect.left / 100)
          : regionTop + regionHeight * (splitRect.top / 100);
        startDrag({ path, dividerIndex, dir, sizes, total, origin }, event);
      }}
      className={cn(
        "group absolute z-10 flex items-stretch justify-center",
        isRow ? "cursor-col-resize" : "cursor-row-resize",
      )}
      style={style}
    >
      <div
        className={cn(
          "bg-border transition-colors group-hover:bg-primary-edge",
          isRow ? "w-px" : "h-px w-full self-center",
        )}
      />
    </div>
  );
}

function Pane({
  project,
  terminalOffer,
  terminalId,
  focused,
  agentState,
  minified,
  onFocus,
  onSplit,
  onToggleMinified,
  onRestoreHeader,
  onMinimizeOthers,
  onClose,
  onDropFiles,
}: {
  project: Project;
  terminalOffer: TerminalOffer;
  terminalId: number;
  focused: boolean;
  agentState: AgentState | undefined;
  minified: boolean;
  onFocus: (terminalId: number) => void;
  onSplit: (terminalId: number, dir: SplitDir) => void;
  onToggleMinified: (terminalId: number) => void;
  onRestoreHeader: (terminalId: number, clickCount: number) => void;
  onMinimizeOthers: (terminalId: number) => void;
  onClose: (terminalId: number) => void;
  onDropFiles: (terminalId: number, files: File[]) => void;
}) {
  const [keyboardFocus, setKeyboardFocus] = useState(false);
  const focusState = paneFocusState(focused, keyboardFocus);
  const look = paneFocusLook(focusState);
  const machineName = project.machine_name ?? "machine";
  const tint = project.color || undefined;
  const label = (
    <>
      <TerminalIcon className={cn("flex-none", look.headerLabel)} />
      <span
        title={`${machineName} · ${project.remote_dir}`}
        className={cn("truncate text-[11px]", look.headerLabel)}
      >
        {project.name}@{machineName}
      </span>
      <AgentStateMark
        state={agentState}
        testId="pane-agent-state"
        className="text-[9px]"
      />
    </>
  );
  return (
    <section
      aria-label={`Terminal for ${project.name} on ${machineName}`}
      data-minified={minified || undefined}
      data-focus-state={focusState}
      onMouseDown={minified ? undefined : () => onFocus(terminalId)}
      className={cn(
        "relative flex h-full w-full flex-col overflow-hidden bg-pane transition-opacity",
        look.dimmed && "opacity-[.78]",
      )}
    >
      {look.ring ? (
        <div
          aria-hidden="true"
          className={cn("pointer-events-none absolute inset-0 z-20", look.ring)}
        />
      ) : null}
      {/* biome-ignore lint/a11y/noStaticElementInteractions: Pointer shortcut for the existing minimize buttons; the restore button retains keyboard activation. */}
      <header
        onClick={(event) => {
          if (minified) onRestoreHeader(terminalId, event.detail);
        }}
        onDoubleClick={() => onMinimizeOthers(terminalId)}
        className={cn(
          "flex h-[23px] flex-none items-center gap-[7px] overflow-hidden border-b border-border py-0.5 pr-1.5 pl-[9px] transition-colors",
          !tint && look.headerWash,
        )}
        style={tint ? { backgroundColor: `${tint}${look.headerTintAlpha}` } : undefined}
      >
        {minified ? (
          <button
            type="button"
            data-testid="pane-restore-bar"
            className="flex min-w-0 flex-1 items-center gap-[7px] text-left"
          >
            {label}
          </button>
        ) : (
          <>
            {label}
            <div className="flex-1" />
            <PaneButton
              title={
                terminalOffer.kind === "open"
                  ? "Split horizontal ⇧⌘D"
                  : terminalOffer.notice
              }
              testId="pane-split-horizontal"
              disabled={terminalOffer.kind !== "open"}
              onClick={() => onSplit(terminalId, "col")}
            >
              ⊟
            </PaneButton>
          </>
        )}
        <PaneButton
          title={minified ? "Restore Terminal" : "Minify Terminal"}
          testId="pane-minify"
          onClick={() => onToggleMinified(terminalId)}
        >
          {minified ? "↥" : "↧"}
        </PaneButton>
        <PaneButton
          title="Close Terminal"
          testId="pane-close"
          onClick={() => onClose(terminalId)}
          danger
        >
          ✕
        </PaneButton>
      </header>
      <div className={cn("min-h-0 flex-1", minified && "hidden")}>
        <TerminalPane
          terminalId={terminalId}
          dropTarget={machineName}
          onDropFiles={(files) => onDropFiles(terminalId, files)}
          onKeyboardFocusChange={setKeyboardFocus}
        />
      </div>
    </section>
  );
}

function PaneButton({
  title,
  testId,
  onClick,
  danger,
  disabled,
  children,
}: {
  title: string;
  testId: string;
  onClick: () => void;
  danger?: boolean;
  disabled?: boolean;
  children: string;
}) {
  return (
    <button
      type="button"
      title={title}
      data-testid={testId}
      disabled={disabled}
      onDoubleClick={(event) => event.stopPropagation()}
      onClick={(event) => {
        event.stopPropagation();
        onClick();
      }}
      className={cn(
        "h-[18px] w-5 flex-none rounded-md text-[10px] leading-none text-dim",
        disabled && "cursor-not-allowed opacity-40 hover:bg-transparent",
        !disabled && danger && "hover:bg-danger-hover hover:text-danger",
        !disabled && !danger && "hover:bg-hover hover:text-bright",
      )}
    >
      {children}
    </button>
  );
}
