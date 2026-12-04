import { describe, expect, it } from "vitest";
import {
  ARROW_DOWN,
  ARROW_LEFT,
  ARROW_RIGHT,
  ARROW_UP,
  CLEAR_COMMAND,
  CTRL_SHORTCUT_LETTERS,
  controlByte,
  ENTER,
  ESC,
  TAB,
} from "./mobile-keys";

describe("controlByte", () => {
  it("maps a lowercase letter to its control byte (c → 0x03)", () => {
    expect(controlByte("c")).toBe("\x03");
    expect(controlByte("a")).toBe("\x01");
    expect(controlByte("z")).toBe("\x1a");
  });

  it("case-folds, so C and c share one control byte", () => {
    expect(controlByte("C")).toBe("\x03");
    expect(controlByte("C")).toBe(controlByte("c"));
  });

  it("maps the punctuation that has a control form (@[\\]^_)", () => {
    expect(controlByte("@")).toBe("\x00");
    expect(controlByte("[")).toBe("\x1b");
    expect(controlByte("\\")).toBe("\x1c");
    expect(controlByte("]")).toBe("\x1d");
    expect(controlByte("^")).toBe("\x1e");
    expect(controlByte("_")).toBe("\x1f");
  });

  it("maps ? to DEL (0x7f), the one that isn't a low control code", () => {
    expect(controlByte("?")).toBe("\x7f");
  });

  it("returns null for characters with no control form", () => {
    expect(controlByte("1")).toBeNull();
    expect(controlByte(" ")).toBeNull();
    expect(controlByte("`")).toBeNull();
  });

  it("returns null for anything that isn't a single character", () => {
    expect(controlByte("")).toBeNull();
    expect(controlByte("cd")).toBeNull();
  });
});

describe("key sequences", () => {
  it("emits the CSI cursor sequences a terminal sends for arrow keys", () => {
    expect(ARROW_UP).toBe("\x1b[A");
    expect(ARROW_DOWN).toBe("\x1b[B");
    expect(ARROW_RIGHT).toBe("\x1b[C");
    expect(ARROW_LEFT).toBe("\x1b[D");
  });

  it("emits ESC and TAB as their raw control bytes", () => {
    expect(ESC).toBe("\x1b");
    expect(TAB).toBe("\t");
  });

  it("emits Enter as a carriage return and /clear without one", () => {
    expect(ENTER).toBe("\r");
    expect(CLEAR_COMMAND).toBe("/clear");
  });
});

describe("ctrl shortcuts", () => {
  it("offers ^C and ^S, each of which has a control byte", () => {
    expect(CTRL_SHORTCUT_LETTERS.map(controlByte)).toEqual(["\x03", "\x13"]);
  });
});
