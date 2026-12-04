import { useGlobalNotebook } from "@/queries/use-notebook";
import { NotebookIcon } from "@/workspace/icons";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { NotebookScopeView } from "@/workspace/notebook-section";
import { Toast, useToast } from "@/workspace/toast";

export function GlobalNotebookView() {
  const globalNotebook = useGlobalNotebook();
  const { toast, showToast } = useToast();

  return (
    <div
      data-testid="global-notebook-view"
      className="flex min-h-0 flex-1 flex-col overflow-y-auto"
    >
      <header className="flex flex-col gap-2 border-b border-border px-6 py-4">
        <div className="flex items-center gap-2">
          <NotebookIcon className="flex-none text-faint" />
          <h1 className="min-w-0 flex-1 truncate text-sm text-bright">
            Global notebook
          </h1>
        </div>
        <p className="max-w-[64ch] text-[11px] leading-relaxed text-dim">
          Your personal notebook — todos, notes, and reusable prompts — carried into
          every Project alongside its own.
        </p>
      </header>

      <div className="min-w-0 flex-1 p-6">
        <div className="max-w-[560px]">
          {globalNotebook.data != null ? (
            <NotebookScopeView
              scope="global"
              items={globalNotebook.data}
              showToast={showToast}
            />
          ) : (
            <div className="flex items-center gap-1.5 text-[11px] text-dim">
              <MarkSpinner /> loading…
            </div>
          )}
        </div>
      </div>

      <Toast message={toast} />
    </div>
  );
}
