import { describe, expect, it } from "vitest";
import { notebookOpenStorageKey, parseNotebookOpen } from "@/workspace/notebook-open";

describe("notebookOpenStorageKey", () => {
  it("hangs an .open slot off the width's own key, sharing the namespace", () => {
    expect(notebookOpenStorageKey()).toBe("customcode.panel.notebook.open");
  });

  it("never collides with the width slot it hangs off", () => {
    expect(notebookOpenStorageKey()).not.toBe("customcode.panel.notebook");
  });
});

describe("parseNotebookOpen", () => {
  it('reads the literal "1" as open', () => {
    expect(parseNotebookOpen("1")).toBe(true);
  });

  it("defaults to CLOSED for an empty slot — terminals keep the space", () => {
    expect(parseNotebookOpen(null)).toBe(false);
  });

  it('reads a stored "0" as closed', () => {
    expect(parseNotebookOpen("0")).toBe(false);
  });

  it("reads garbage as closed rather than throwing", () => {
    expect(parseNotebookOpen("yes")).toBe(false);
    expect(parseNotebookOpen("")).toBe(false);
  });
});
