import type { Project } from "@/api/types";
import { usePanelWidth } from "@/hooks/use-panel-width";
import { useGlobalNotebook, useProjectNotebook } from "@/queries/use-notebook";
import { NotebookIcon } from "@/workspace/icons";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { NotebookScopeView } from "@/workspace/notebook-section";
import { PanelResizeHandle } from "@/workspace/panel-resize";

interface NotebookPanelProps {
  project: Project;
  showToast: (message: string) => void;
  onInsertPrompt: (body: string) => void;
  onClose: () => void;
  drawerOpen?: boolean;
}

export function NotebookPanel({
  project,
  showToast,
  onInsertPrompt,
  onClose,
  drawerOpen = false,
}: NotebookPanelProps) {
  const { width, dragging, startDrag, reset } = usePanelWidth({
    storageKey: "notebook",
    defaultWidth: 340,
    minWidth: 280,
    maxWidth: 520,
    edge: "start",
  });

  const projectNotebook = useProjectNotebook(project.id);
  const globalNotebook = useGlobalNotebook();

  return (
    <aside
      data-testid="notebook-panel"
      data-drawer="notebook"
      data-open={drawerOpen}
      className="relative flex flex-none flex-col border-l border-border bg-panel"
      style={{ width }}
    >
      <header className="flex flex-none items-center gap-1.5 border-b border-border px-3 py-2.5">
        <NotebookIcon className="flex-none text-faint" />
        <span className="text-[10px] uppercase tracking-[.08em] text-faint">
          notebook
        </span>
        <span
          className="min-w-0 flex-1 truncate text-right text-[11px] text-mid"
          title={project.name}
        >
          {project.name}
        </span>
        <button
          type="button"
          onClick={onClose}
          title="Close the Notebook"
          aria-label="Close the Notebook"
          data-testid="notebook-close"
          className="flex h-6 w-6 flex-none items-center justify-center rounded-md text-[12px] leading-none text-dim hover:bg-hover hover:text-bright"
        >
          ✕
        </button>
      </header>

      <div className="flex flex-1 flex-col overflow-y-auto">
        <NotebookScopeSection
          label="this project"
          testId="notebook-project-section"
          loaded={projectNotebook.data != null}
        >
          <NotebookScopeView
            scope={project.id}
            items={projectNotebook.data ?? []}
            showToast={showToast}
            onInsertPrompt={onInsertPrompt}
          />
        </NotebookScopeSection>

        <NotebookScopeSection
          label="global"
          testId="notebook-global-section"
          loaded={globalNotebook.data != null}
        >
          <NotebookScopeView
            scope="global"
            items={globalNotebook.data ?? []}
            showToast={showToast}
            onInsertPrompt={onInsertPrompt}
          />
        </NotebookScopeSection>
      </div>

      <PanelResizeHandle
        edge="start"
        dragging={dragging}
        onPointerDown={startDrag}
        onReset={reset}
      />
    </aside>
  );
}

function NotebookScopeSection({
  label,
  testId,
  loaded,
  children,
}: {
  label: string;
  testId: string;
  loaded: boolean;
  children: React.ReactNode;
}) {
  return (
    <section className="border-b border-border px-3 py-3" data-testid={testId}>
      <h2 className="mb-2 text-[10px] uppercase tracking-[.08em] text-faint">
        {label}
      </h2>
      {loaded ? (
        children
      ) : (
        <div className="flex items-center gap-1.5 text-[11px] text-dim">
          <MarkSpinner /> loading…
        </div>
      )}
    </section>
  );
}
