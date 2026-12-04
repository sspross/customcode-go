import type { NotebookItem } from "@/api/types";

export type NotebookType = "todo" | "note" | "prompt";

export interface PartitionedItems {
  todos: NotebookItem[];
  notes: NotebookItem[];
}

export function partitionItems(items: NotebookItem[]): PartitionedItems {
  const todos: NotebookItem[] = [];
  const notes: NotebookItem[] = [];
  for (const item of items) {
    if (item.type === "todo") todos.push(item);
    else notes.push(item);
  }
  return { todos, notes };
}

export function copyTextFor(item: Pick<NotebookItem, "title" | "body">): string {
  return item.body.length > 0 ? item.body : item.title;
}

export function insertsOnCardClick(
  type: string,
  body: string,
  canInsert: boolean,
): boolean {
  return type === "prompt" && body.length > 0 && canInsert;
}

export function typeLabel(type: string): string {
  switch (type) {
    case "todo":
      return "todo";
    case "note":
      return "note";
    case "prompt":
      return "prompt";
    default:
      return type;
  }
}

export function typeTone(type: string): string {
  switch (type) {
    case "prompt":
      return "text-primary-edge";
    case "todo":
      return "text-ok";
    default:
      return "text-dim";
  }
}
