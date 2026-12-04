// @vitest-environment jsdom

import { act, cleanup, fireEvent, render, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import type { NotebookItem } from "@/api/types";
import { NotebookScopeView } from "@/workspace/notebook-section";

type ReorderMutate = Mock<
  (
    input: { todoIds: number[]; scope: string | number },
    options: { onError?: () => void; onSettled?: () => void },
  ) => void
>;

const { reorderMutate } = vi.hoisted(() => ({
  reorderMutate: vi.fn() as ReorderMutate,
}));

vi.mock("@/queries/use-notebook", () => ({
  useCreateNotebookItem: () => ({ mutate: vi.fn() }),
  useUpdateNotebookItem: () => ({ mutate: vi.fn() }),
  useToggleNotebookItem: () => ({ mutate: vi.fn() }),
  useDeleteNotebookItem: () => ({ mutate: vi.fn() }),
  useReorderNotebookTodos: () => ({ mutate: reorderMutate }),
}));

function todo(id: number, title: string): NotebookItem {
  return {
    id,
    type: "todo",
    title,
    body: "",
    done: false,
    project_id: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
}

const THREE_TODOS = [todo(1, "one"), todo(2, "two"), todo(3, "three")];

const dataTransfer = { setData: vi.fn(), effectAllowed: "" };

function renderScope() {
  return render(
    <NotebookScopeView scope="global" items={THREE_TODOS} showToast={vi.fn()} />,
  );
}

function titles(view: ReturnType<typeof render>): (string | null)[] {
  return view
    .getAllByTestId("notebook-todo-title")
    .map((element) => element.textContent);
}

function dragRow(view: ReturnType<typeof render>, from: number, to: number) {
  const rows = view.getAllByTestId("notebook-todo");
  fireEvent.dragStart(rows[from], { dataTransfer });
  fireEvent.dragEnter(rows[to]);
  fireEvent.drop(view.getByTestId("notebook-todos"), { dataTransfer });
  fireEvent.dragEnd(rows[from]);
}

describe("NotebookScopeView todo dragging around a pending reorder", () => {
  beforeEach(() => reorderMutate.mockReset());
  afterEach(cleanup);

  it("submits the dragged order and keeps painting it while the save is open", () => {
    const view = renderScope();

    dragRow(view, 0, 2);

    expect(reorderMutate).toHaveBeenCalledTimes(1);
    expect(reorderMutate.mock.calls[0][0]).toEqual({
      todoIds: [2, 3, 1],
      scope: "global",
    });
    expect(titles(view)).toEqual(["two", "three", "one"]);
  });

  it("refuses a new drag while the reorder is pending, then allows one again", () => {
    const view = renderScope();

    dragRow(view, 0, 2);
    expect(reorderMutate).toHaveBeenCalledTimes(1);

    for (const row of view.getAllByTestId("notebook-todo")) {
      expect(row.getAttribute("draggable")).toBe("false");
    }
    dragRow(view, 2, 0);
    expect(reorderMutate).toHaveBeenCalledTimes(1);
    expect(titles(view)).toEqual(["two", "three", "one"]);

    act(() => reorderMutate.mock.calls[0][1].onSettled?.());

    for (const row of view.getAllByTestId("notebook-todo")) {
      expect(row.getAttribute("draggable")).toBe("true");
    }
    dragRow(view, 0, 1);
    expect(reorderMutate).toHaveBeenCalledTimes(2);
    expect(reorderMutate.mock.calls[1][0]).toEqual({
      todoIds: [2, 1, 3],
      scope: "global",
    });
  });
});

describe("NotebookScopeView starting a todo drag", () => {
  beforeEach(() => dataTransfer.setData.mockClear());
  afterEach(cleanup);

  it("gives the drag a payload, because Firefox starts no drag that carries nothing", () => {
    const view = renderScope();

    fireEvent.dragStart(view.getAllByTestId("notebook-todo")[0], { dataTransfer });

    expect(dataTransfer.setData).toHaveBeenCalledWith("text/plain", "1");
  });

  it("cancels a drag that began on the row's checkbox or buttons", () => {
    const view = renderScope();
    const row = view.getAllByTestId("notebook-todo")[0];
    const control = row.querySelector("button, label, input");
    expect(control).not.toBeNull();

    fireEvent.pointerDown(control as Element);
    const started = fireEvent.dragStart(row, { dataTransfer });

    expect(started).toBe(false);
    expect(dataTransfer.setData).not.toHaveBeenCalled();
  });
});

describe("NotebookScopeView prompts", () => {
  afterEach(cleanup);

  const prompt: NotebookItem = {
    ...todo(4, "Review the branch"),
    type: "prompt",
    body: "Review ![shot](https://host.example/x.png) and **report**",
  };

  it("lists a prompt as a card showing its body as plain text", () => {
    const view = render(
      <NotebookScopeView
        scope="global"
        items={[...THREE_TODOS, prompt]}
        showToast={vi.fn()}
      />,
    );

    const cards = within(view.getByTestId("notebook-prompts")).getAllByTestId(
      "notebook-prompt",
    );
    expect(cards).toHaveLength(1);
    expect(cards[0].textContent).toContain("Review the branch");
    expect(within(cards[0]).getByTestId("notebook-prompt-snippet").textContent).toBe(
      prompt.body,
    );
    expect(view.container.querySelector("img")).toBeNull();
    expect(view.queryByTestId("notebook-notes")).toBeNull();
    expect(view.queryByTestId("notebook-note")).toBeNull();
  });

  it("inserts the prompt's body into the Terminal on a click on its card", () => {
    const onInsertPrompt = vi.fn();
    const view = render(
      <NotebookScopeView
        scope="global"
        items={[prompt]}
        showToast={vi.fn()}
        onInsertPrompt={onInsertPrompt}
      />,
    );

    fireEvent.click(view.getByTestId("notebook-prompt"));

    expect(onInsertPrompt).toHaveBeenCalledWith(prompt.body);
  });

  it("shows no prompt list while the scope holds only todos", () => {
    const view = renderScope();

    expect(view.queryByTestId("notebook-prompts")).toBeNull();
  });
});
