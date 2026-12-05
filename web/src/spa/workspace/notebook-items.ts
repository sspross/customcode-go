import type { NotebookItem } from "@/api/types";

export type NotebookType = "todo" | "prompt";

export interface PartitionedItems {
  todos: NotebookItem[];
  prompts: NotebookItem[];
}

export function partitionItems(items: NotebookItem[]): PartitionedItems {
  const todos: NotebookItem[] = [];
  const prompts: NotebookItem[] = [];
  for (const item of items) {
    if (item.type === "todo") todos.push(item);
    else prompts.push(item);
  }
  return { todos, prompts };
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
