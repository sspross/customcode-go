import { describe, expect, it } from "vitest";
import { type ClipboardItemLike, extractPasteContent } from "./paste-content";

function fakeItem(parts: Record<string, Blob>): ClipboardItemLike {
  return {
    types: Object.keys(parts),
    getType: (type: string) => {
      const blob = parts[type];
      return blob
        ? Promise.resolve(blob)
        : Promise.reject(new Error(`no such type: ${type}`));
    },
  };
}

const png = () => new Blob(["fake-png-bytes"], { type: "image/png" });
const text = (value: string) => new Blob([value], { type: "text/plain" });

describe("extractPasteContent", () => {
  it("turns an image-only item (an iOS screenshot copy) into an unnamed File", async () => {
    const result = await extractPasteContent([fakeItem({ "image/png": png() })]);
    expect(result.files).toHaveLength(1);
    expect(result.files[0].name).toBe("");
    expect(result.files[0].type).toBe("image/png");
    expect(result.text).toBe("");
  });

  it("returns the text of a text-only item", async () => {
    const result = await extractPasteContent([
      fakeItem({ "text/plain": text("ls -la") }),
    ]);
    expect(result.files).toHaveLength(0);
    expect(result.text).toBe("ls -la");
  });

  it("prefers the image when one item carries both representations", async () => {
    const result = await extractPasteContent([
      fakeItem({ "image/png": png(), "text/plain": text("duplicate alt text") }),
    ]);
    expect(result.files).toHaveLength(1);
    expect(result.text).toBe("");
  });

  it("concatenates text across items and collects every image", async () => {
    const result = await extractPasteContent([
      fakeItem({ "text/plain": text("one") }),
      fakeItem({ "image/jpeg": new Blob(["jpg"], { type: "image/jpeg" }) }),
      fakeItem({ "text/plain": text("two") }),
    ]);
    expect(result.files.map((f) => f.type)).toEqual(["image/jpeg"]);
    expect(result.text).toBe("onetwo");
  });

  it("yields nothing for an empty clipboard", async () => {
    const result = await extractPasteContent([]);
    expect(result.files).toHaveLength(0);
    expect(result.text).toBe("");
  });
});
