import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import { MarkdownPreview } from "@/workspace/markdown";
import { Modal } from "@/workspace/modal";
import type { NotebookType } from "@/workspace/notebook-items";

export interface NotebookDraft {
  type: NotebookType;
  title: string;
  body: string;
}

interface NotebookItemEditorProps {
  mode: "create" | "edit";
  initial: NotebookDraft;
  onSave: (draft: NotebookDraft) => void;
  onDelete?: () => void;
  onClose: () => void;
}

const TYPES: NotebookType[] = ["todo", "note", "prompt"];

export function NotebookItemEditor({
  mode,
  initial,
  onSave,
  onDelete,
  onClose,
}: NotebookItemEditorProps) {
  const [type, setType] = useState<NotebookType>(initial.type);
  const [title, setTitle] = useState(initial.title);
  const [body, setBody] = useState(initial.body);
  const [preview, setPreview] = useState(false);

  const titleTrimmed = title.trim();
  const canSave = titleTrimmed.length > 0;

  const save = () => {
    if (!canSave) return;
    onSave({ type, title, body });
  };

  return (
    <Modal
      title={mode === "create" ? "New notebook item" : "Edit notebook item"}
      onClose={onClose}
      widthClass="w-[560px]"
    >
      <div className="flex items-center gap-1.5">
        <span className="text-[10px] uppercase tracking-[.08em] text-faint">type</span>
        <div className="flex gap-1">
          {TYPES.map((candidate) => (
            <button
              key={candidate}
              type="button"
              data-testid={`notebook-type-${candidate}`}
              aria-pressed={type === candidate}
              onClick={() => setType(candidate)}
              className={cn(
                "rounded-md border px-2.5 py-1 text-[11px] capitalize transition-colors",
                type === candidate
                  ? "border-primary-edge bg-primary text-primary-foreground"
                  : "border-edge bg-raised text-dim hover:bg-hover hover:text-bright",
              )}
            >
              {candidate}
            </button>
          ))}
        </div>
      </div>

      <Input
        value={title}
        autoFocus
        aria-label="Notebook item title"
        placeholder="Title"
        data-testid="notebook-title-input"
        onChange={(event) => setTitle(event.target.value)}
      />

      <div className="flex items-center justify-between">
        <span className="text-[10px] uppercase tracking-[.08em] text-faint">body</span>
        <div className="flex gap-1">
          <TabButton
            active={!preview}
            onClick={() => setPreview(false)}
            testId="notebook-tab-write"
          >
            Write
          </TabButton>
          <TabButton
            active={preview}
            onClick={() => setPreview(true)}
            testId="notebook-tab-preview"
          >
            Preview
          </TabButton>
        </div>
      </div>

      {preview ? (
        <div
          className="min-h-[180px] shrink-0 rounded-md border border-edge bg-well px-3 py-2"
          data-testid="notebook-body-preview"
        >
          {body.length > 0 ? (
            <MarkdownPreview text={body} />
          ) : (
            <span className="text-[11px] text-faint">Nothing to preview yet.</span>
          )}
        </div>
      ) : (
        <textarea
          value={body}
          aria-label="Notebook item body (markdown)"
          placeholder="Markdown body — URLs become links, GFM supported."
          data-testid="notebook-body-input"
          onChange={(event) => setBody(event.target.value)}
          className="min-h-[180px] w-full resize-y rounded-md border border-edge bg-well px-3 py-2 text-xs leading-relaxed text-bright outline-none focus:border-primary-edge"
        />
      )}

      <div className="flex items-center gap-2.5" data-testid="notebook-editor-actions">
        {mode === "edit" && onDelete && (
          <Button variant="danger" onClick={onDelete} data-testid="notebook-delete">
            Delete
          </Button>
        )}
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose} data-testid="notebook-cancel">
          Cancel
        </Button>
        <Button
          variant="primary"
          onClick={save}
          disabled={!canSave}
          data-testid="notebook-save"
        >
          Save
        </Button>
      </div>
    </Modal>
  );
}

function TabButton({
  active,
  onClick,
  testId,
  children,
}: {
  active: boolean;
  onClick: () => void;
  testId: string;
  children: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      data-testid={testId}
      aria-pressed={active}
      className={cn(
        "rounded-md px-2 py-0.5 text-[11px] transition-colors",
        active ? "bg-hover text-bright" : "text-dim hover:text-bright",
      )}
    >
      {children}
    </button>
  );
}
