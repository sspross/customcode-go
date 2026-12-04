import { describe, expect, it } from "vitest";
import type { NotebookItem } from "@/api/types";
import {
  copyTextFor,
  insertsOnCardClick,
  partitionItems,
  typeLabel,
  typeTone,
} from "@/workspace/notebook-items";

function item(partial: Partial<NotebookItem>): NotebookItem {
  return {
    id: 1,
    type: "note",
    title: "t",
    body: "",
    done: false,
    project_id: null,
    created_at: "2026-07-23T00:00:00Z",
    updated_at: "2026-07-23T00:00:00Z",
    ...partial,
  };
}

describe("partitionItems", () => {
  it("splits todos from notes and prompts", () => {
    const items = [
      item({ id: 1, type: "todo" }),
      item({ id: 2, type: "note" }),
      item({ id: 3, type: "prompt" }),
      item({ id: 4, type: "todo" }),
    ];
    const { todos, notes } = partitionItems(items);
    expect(todos.map((i) => i.id)).toEqual([1, 4]);
    expect(notes.map((i) => i.id)).toEqual([2, 3]);
  });

  it("preserves the server's newest-first order within each group", () => {
    const items = [
      item({ id: 30, type: "todo" }),
      item({ id: 20, type: "todo" }),
      item({ id: 10, type: "todo" }),
    ];
    expect(partitionItems(items).todos.map((i) => i.id)).toEqual([30, 20, 10]);
  });

  it("returns empty groups for an empty list", () => {
    expect(partitionItems([])).toEqual({ todos: [], notes: [] });
  });
});

describe("copyTextFor", () => {
  it("copies the body when it has text", () => {
    expect(copyTextFor({ title: "T", body: "the body" })).toBe("the body");
  });

  it("falls back to the title when the body is empty", () => {
    expect(copyTextFor({ title: "just a title", body: "" })).toBe("just a title");
  });

  it("never transforms the body — byte-canonical, whitespace included", () => {
    const body = "  leading and trailing  \n\nkept\t";
    expect(copyTextFor({ title: "T", body })).toBe(body);
  });
});

describe("typeLabel", () => {
  it("labels the three known types", () => {
    expect(typeLabel("todo")).toBe("todo");
    expect(typeLabel("note")).toBe("note");
    expect(typeLabel("prompt")).toBe("prompt");
  });

  it("passes an unknown type through unchanged", () => {
    expect(typeLabel("mystery")).toBe("mystery");
  });
});

describe("insertsOnCardClick", () => {
  it("inserts a prompt card on click when an insert host is present", () => {
    expect(insertsOnCardClick("prompt", "the prompt text", true)).toBe(true);
  });

  it("does not insert a prompt with no insert host (management context)", () => {
    expect(insertsOnCardClick("prompt", "the prompt text", false)).toBe(false);
  });

  it("does not insert an empty-bodied prompt (zero bytes is not an insert)", () => {
    expect(insertsOnCardClick("prompt", "", true)).toBe(false);
  });

  it("never inserts a todo or note on card click, host or not", () => {
    expect(insertsOnCardClick("todo", "body", true)).toBe(false);
    expect(insertsOnCardClick("note", "body", true)).toBe(false);
    expect(insertsOnCardClick("todo", "body", false)).toBe(false);
    expect(insertsOnCardClick("note", "body", false)).toBe(false);
  });
});

describe("typeTone", () => {
  it("gives prompts the accent hue (the one type with an action)", () => {
    expect(typeTone("prompt")).toBe("text-primary-edge");
  });

  it("gives todos and notes their own quiet tones", () => {
    expect(typeTone("todo")).toBe("text-ok");
    expect(typeTone("note")).toBe("text-dim");
  });
});
