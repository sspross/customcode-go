export interface TodoArrangement {
  draggingId: number;
  order: number[];
  base: number[];
  lastOverId: number;
}

export function startArrangement(
  serverOrder: readonly number[],
  draggingId: number,
): TodoArrangement {
  return {
    draggingId,
    order: [...serverOrder],
    base: [...serverOrder],
    lastOverId: draggingId,
  };
}

export function arrangeOver(current: TodoArrangement, overId: number): TodoArrangement {
  if (overId === current.lastOverId) return current;
  return {
    ...current,
    lastOverId: overId,
    order: moveTodoTo(current.order, current.draggingId, overId),
  };
}

export function moveTodoTo(
  order: readonly number[],
  movedId: number,
  targetId: number,
): number[] {
  if (movedId === targetId) return [...order];
  if (!order.includes(movedId) || !order.includes(targetId)) return [...order];
  const targetIndex = order.indexOf(targetId);
  const remaining = order.filter((id) => id !== movedId);
  return [...remaining.slice(0, targetIndex), movedId, ...remaining.slice(targetIndex)];
}

export function sameTodoOrder(a: readonly number[], b: readonly number[]): boolean {
  return a.length === b.length && a.every((id, index) => id === b[index]);
}

export function sortByTodoOrder<T extends { id: number }>(
  items: readonly T[],
  order: readonly number[],
): T[] {
  const byId = new Map(items.map((item) => [item.id, item]));
  const sorted = order
    .map((id) => byId.get(id))
    .filter((item): item is T => item !== undefined);
  const placed = new Set(sorted.map((item) => item.id));
  return [...sorted, ...items.filter((item) => !placed.has(item.id))];
}
