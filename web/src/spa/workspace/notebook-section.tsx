import { useRef, useState } from "react";
import type { NotebookItem } from "@/api/types";
import { Checkbox } from "@/components/ui/checkbox";
import { IconButton } from "@/components/ui/icon-button";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import {
  type NotebookScope,
  useCreateNotebookItem,
  useDeleteNotebookItem,
  useReorderNotebookTodos,
  useToggleNotebookItem,
  useUpdateNotebookItem,
} from "@/queries/use-notebook";
import { NoteIcon, PromptIcon } from "@/workspace/icons";
import { MarkdownPreview } from "@/workspace/markdown";
import {
  arrangeOver,
  sameTodoOrder,
  sortByTodoOrder,
  startArrangement,
  type TodoArrangement,
} from "@/workspace/notebook-drag";
import { type NotebookDraft, NotebookItemEditor } from "@/workspace/notebook-editor";
import {
  copyTextFor,
  insertsOnCardClick,
  type NotebookType,
  partitionItems,
  typeLabel,
  typeTone,
} from "@/workspace/notebook-items";

interface NotebookScopeViewProps {
  scope: NotebookScope;
  items: NotebookItem[];
  showToast: (message: string) => void;
  onInsertPrompt?: (body: string) => void;
}

type EditorState =
  | { mode: "create"; type: NotebookType }
  | { mode: "edit"; item: NotebookItem };

export function NotebookScopeView({
  scope,
  items,
  showToast,
  onInsertPrompt,
}: NotebookScopeViewProps) {
  const { mutate: createItem } = useCreateNotebookItem();
  const { mutate: updateItem } = useUpdateNotebookItem();
  const { mutate: toggleItem } = useToggleNotebookItem();
  const { mutate: deleteItem } = useDeleteNotebookItem();

  const [editor, setEditor] = useState<EditorState | null>(null);
  const { todos, notes } = partitionItems(items);
  const dragOrder = useTodoDragOrder(todos, scope, showToast);

  const addTodo = (title: string) => {
    const trimmed = title.trim();
    if (!trimmed) return;
    createItem(
      { type: "todo", title: trimmed, scope },
      { onError: () => showToast("Could not add the todo.") },
    );
  };

  const copyItem = async (item: NotebookItem) => {
    try {
      await navigator.clipboard.writeText(copyTextFor(item));
      showToast("Copied to the clipboard");
    } catch {
      showToast("Could not copy to the clipboard");
    }
  };

  const saveEditor = (draft: NotebookDraft) => {
    if (editor?.mode === "edit") {
      updateItem(
        { id: editor.item.id, ...draft, scope },
        {
          onSuccess: () => setEditor(null),
          onError: () => showToast("Could not save the item."),
        },
      );
    } else {
      createItem(
        { ...draft, scope },
        {
          onSuccess: () => setEditor(null),
          onError: () => showToast("Could not add the item."),
        },
      );
    }
  };

  const removeItem = (item: NotebookItem, closeEditor = false) => {
    deleteItem(
      { id: item.id, scope },
      {
        onSuccess: () => {
          if (closeEditor) setEditor(null);
        },
        onError: () => showToast("Could not delete the item."),
      },
    );
  };

  return (
    <div className="flex flex-col gap-2" {...dragOrder.dropZoneProps}>
      <TodoQuickAdd onAdd={addTodo} />

      {dragOrder.todos.length > 0 && (
        <ul className="flex flex-col gap-0.5" data-testid="notebook-todos">
          {dragOrder.todos.map((item) => (
            <TodoRow
              key={item.id}
              item={item}
              onToggle={() => toggleItem({ id: item.id, scope })}
              onCopy={() => copyItem(item)}
              onEdit={() => setEditor({ mode: "edit", item })}
              onDelete={() => removeItem(item)}
              {...dragOrder.rowProps(item.id)}
            />
          ))}
        </ul>
      )}

      <div className="mt-1 flex items-center gap-1.5">
        <span className="flex-1 text-[10px] uppercase tracking-[.08em] text-faint">
          notes &amp; prompts
        </span>
        <AddButton
          icon={<NoteIcon className="flex-none" />}
          label="note"
          testId="notebook-add-note"
          onClick={() => setEditor({ mode: "create", type: "note" })}
        />
        <AddButton
          icon={<PromptIcon className="flex-none" />}
          label="prompt"
          testId="notebook-add-prompt"
          onClick={() => setEditor({ mode: "create", type: "prompt" })}
        />
      </div>

      {notes.length > 0 && (
        <ul className="flex flex-col gap-1.5" data-testid="notebook-notes">
          {notes.map((item) => (
            <NoteCard
              key={item.id}
              item={item}
              onInsertPrompt={onInsertPrompt}
              onCopy={() => copyItem(item)}
              onEdit={() => setEditor({ mode: "edit", item })}
              onDelete={() => removeItem(item)}
            />
          ))}
        </ul>
      )}

      {editor && (
        <NotebookItemEditor
          mode={editor.mode}
          initial={
            editor.mode === "edit"
              ? {
                  type: editor.item.type as NotebookType,
                  title: editor.item.title,
                  body: editor.item.body,
                }
              : { type: editor.type, title: "", body: "" }
          }
          onSave={saveEditor}
          onDelete={
            editor.mode === "edit" ? () => removeItem(editor.item, true) : undefined
          }
          onClose={() => setEditor(null)}
        />
      )}
    </div>
  );
}

interface TodoDragOrder {
  todos: NotebookItem[];
  dropZoneProps: {
    onDragOver: (event: React.DragEvent) => void;
    onDrop: (event: React.DragEvent) => void;
  };
  rowProps: (todoId: number) => {
    draggable: boolean;
    onDragStart: () => void;
    onDragEnter: () => void;
    onDragEnd: () => void;
  };
}

function useTodoDragOrder(
  todos: NotebookItem[],
  scope: NotebookScope,
  showToast: (message: string) => void,
): TodoDragOrder {
  const { mutate: reorderTodos } = useReorderNotebookTodos();
  const arrangementRef = useRef<TodoArrangement | null>(null);
  const [arrangement, paintArrangement] = useState<TodoArrangement | null>(null);
  const dropped = useRef(false);
  const savingRef = useRef(false);
  const [saving, paintSaving] = useState(false);

  const setArrangement = (next: TodoArrangement | null) => {
    arrangementRef.current = next;
    paintArrangement(next);
  };

  const setSaving = (next: boolean) => {
    savingRef.current = next;
    paintSaving(next);
  };

  const serverOrder = todos.map((todo) => todo.id);
  const arranged =
    arrangement !== null && sameTodoOrder(arrangement.base, serverOrder)
      ? sortByTodoOrder(todos, arrangement.order)
      : todos;

  const drop = () => {
    dropped.current = true;
    const order = arrangementRef.current?.order;
    if (order === undefined || sameTodoOrder(order, serverOrder)) {
      setArrangement(null);
      return;
    }
    setSaving(true);
    reorderTodos(
      { todoIds: order, scope },
      {
        onError: () => showToast("Could not save the new order."),
        onSettled: () => {
          setSaving(false);
          setArrangement(null);
        },
      },
    );
  };

  return {
    todos: arranged,
    dropZoneProps: {
      onDragOver: (event) => {
        if (savingRef.current || arrangementRef.current === null) return;
        event.preventDefault();
      },
      onDrop: (event) => {
        if (savingRef.current || arrangementRef.current === null) return;
        event.preventDefault();
        drop();
      },
    },
    rowProps: (todoId) => ({
      draggable: !saving,
      onDragStart: () => {
        if (savingRef.current) return;
        dropped.current = false;
        setArrangement(startArrangement(serverOrder, todoId));
      },
      onDragEnter: () => {
        if (savingRef.current) return;
        const current = arrangementRef.current;
        if (current !== null) setArrangement(arrangeOver(current, todoId));
      },
      onDragEnd: () => {
        if (!dropped.current) setArrangement(null);
      },
    }),
  };
}

function TodoQuickAdd({ onAdd }: { onAdd: (title: string) => void }) {
  const [value, setValue] = useState("");
  return (
    <Input
      value={value}
      aria-label="Add a todo"
      placeholder="Add a todo…"
      data-testid="notebook-todo-add"
      onChange={(event) => setValue(event.target.value)}
      onKeyDown={(event) => {
        if (event.key === "Enter" && value.trim()) {
          onAdd(value);
          setValue("");
        }
      }}
    />
  );
}

function TodoRow({
  item,
  onToggle,
  onCopy,
  onEdit,
  onDelete,
  draggable,
  onDragStart,
  onDragEnter,
  onDragEnd,
}: {
  item: NotebookItem;
  onToggle: () => void;
  onCopy: () => void;
  onEdit: () => void;
  onDelete: () => void;
  draggable: boolean;
  onDragStart: () => void;
  onDragEnter: () => void;
  onDragEnd: () => void;
}) {
  const startedOnAControl = useRef(false);
  return (
    <li
      className="group/item flex items-center gap-0.5 rounded-md px-1 py-0.5 hover:bg-hover/60"
      data-testid="notebook-todo"
      draggable={draggable}
      onPointerDown={(event) => {
        startedOnAControl.current =
          (event.target as HTMLElement).closest("button, label, input") !== null;
      }}
      onDragStart={(event) => {
        if (startedOnAControl.current) {
          event.preventDefault();
          return;
        }
        event.dataTransfer.setData("text/plain", String(item.id));
        event.dataTransfer.effectAllowed = "move";
        onDragStart();
      }}
      onDragEnter={onDragEnter}
      onDragEnd={onDragEnd}
    >
      <Checkbox
        checked={item.done}
        label={`Mark “${item.title}” ${item.done ? "not done" : "done"}`}
        testId="notebook-todo-checkbox"
        onChange={onToggle}
        className="-my-0.5 flex-none"
      />
      <span
        data-testid="notebook-todo-title"
        className={cn(
          "min-w-0 flex-1 truncate text-[12px]",
          item.done ? "text-faint line-through" : "text-mid",
        )}
      >
        {item.title}
      </span>
      <ItemActions onCopy={onCopy} onEdit={onEdit} onDelete={onDelete} />
    </li>
  );
}

function NoteCard({
  item,
  onInsertPrompt,
  onCopy,
  onEdit,
  onDelete,
}: {
  item: NotebookItem;
  onInsertPrompt?: (body: string) => void;
  onCopy: () => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const canInsert = insertsOnCardClick(item.type, item.body, onInsertPrompt != null);
  const insert = canInsert ? () => onInsertPrompt?.(item.body) : undefined;
  const isPrompt = item.type === "prompt";
  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: the `»` button (a real button) is the keyboard path to the same insert; the card click is a pointer convenience, and interactive descendants are skipped via the closest() guard below.
    <li
      className={cn(
        "group/item flex flex-col gap-1 rounded-lg border border-edge bg-surface px-2.5 py-2",
        insert && "cursor-pointer hover:border-edge-hover",
      )}
      data-testid="notebook-note"
      title={
        insert ? "Insert this prompt into the focused Terminal (no Enter)" : undefined
      }
      onClick={
        insert
          ? (event) => {
              if ((event.target as HTMLElement).closest("button, a, input, textarea"))
                return;
              insert();
            }
          : undefined
      }
    >
      <div className={cn("flex gap-1.5", isPrompt ? "items-start" : "items-center")}>
        <span
          className={cn(
            "flex-none text-[9px] uppercase tracking-[.08em]",
            typeTone(item.type),
            isPrompt && "mt-[3px]",
          )}
        >
          {typeLabel(item.type)}
        </span>
        <span
          className={cn(
            "min-w-0 flex-1 text-[12px] text-bright",
            isPrompt ? "break-words" : "truncate",
          )}
          title={item.title}
        >
          {item.title}
        </span>
        {canInsert && (
          <IconButton
            title="Insert this prompt into the focused Terminal (no Enter)"
            testId="notebook-insert-prompt"
            onClick={() => onInsertPrompt?.(item.body)}
            className="text-primary-edge hover:text-bright"
          >
            »
          </IconButton>
        )}
        <ItemActions onCopy={onCopy} onEdit={onEdit} onDelete={onDelete} />
      </div>
      {item.body.length > 0 &&
        (isPrompt ? (
          <p
            className="line-clamp-2 break-words text-[11px] leading-snug text-dim"
            data-testid="notebook-prompt-snippet"
          >
            {item.body}
          </p>
        ) : (
          <MarkdownPreview text={item.body} />
        ))}
    </li>
  );
}

function ItemActions({
  onCopy,
  onEdit,
  onDelete,
}: {
  onCopy: () => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <div className="flex flex-none items-center gap-0.5 opacity-0 transition-opacity group-hover/item:opacity-100 focus-within:opacity-100 pointer-coarse:opacity-100">
      <IconButton title="Copy to the clipboard" testId="notebook-copy" onClick={onCopy}>
        ⧉
      </IconButton>
      <IconButton title="Edit" testId="notebook-edit" onClick={onEdit}>
        ✎
      </IconButton>
      <IconButton
        title="Delete"
        testId="notebook-item-delete"
        onClick={onDelete}
        className="hover:bg-danger-hover hover:text-danger"
      >
        ✕
      </IconButton>
    </div>
  );
}

function AddButton({
  icon,
  label,
  testId,
  onClick,
}: {
  icon: React.ReactNode;
  label: string;
  testId: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      data-testid={testId}
      className="flex flex-none items-center gap-1 rounded-md border border-edge px-1.5 py-0.5 text-[10px] text-dim hover:bg-hover hover:text-bright"
    >
      {icon}
      {label}
    </button>
  );
}
