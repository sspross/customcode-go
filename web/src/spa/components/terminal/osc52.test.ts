import { describe, expect, it, vi } from "vitest";
import { createOsc52Scanner } from "./osc52";

const encode = (text: string) => new TextEncoder().encode(text);

function osc52(text: string, { selection = "c", terminator = "\x07" } = {}) {
  const base64 = btoa(String.fromCharCode(...new TextEncoder().encode(text)));
  return `\x1b]52;${selection};${base64}${terminator}`;
}

function scan(...chunks: (string | Uint8Array)[]): string[] {
  const copied: string[] = [];
  const feed = createOsc52Scanner((text) => copied.push(text));
  for (const chunk of chunks) {
    feed(typeof chunk === "string" ? encode(chunk) : chunk);
  }
  return copied;
}

describe("createOsc52Scanner", () => {
  it("copies the text of a BEL-terminated write", () => {
    expect(scan(osc52("https://claude.com/oauth?code=true"))).toEqual([
      "https://claude.com/oauth?code=true",
    ]);
  });

  it("accepts the ESC-backslash string terminator too", () => {
    expect(scan(osc52("copied", { terminator: "\x1b\\" }))).toEqual(["copied"]);
  });

  it("finds a sequence surrounded by ordinary output", () => {
    expect(scan(`Login\r\n${osc52("the-url")}Copied!\r\n`)).toEqual(["the-url"]);
  });

  it("reassembles a sequence split across chunks", () => {
    const whole = osc52("split-across-frames");
    for (const cut of [1, 3, 5, 8, whole.length - 1]) {
      expect(scan(whole.slice(0, cut), whole.slice(cut))).toEqual([
        "split-across-frames",
      ]);
    }
  });

  it("reassembles a sequence delivered one byte at a time", () => {
    const bytes = [...encode(osc52("byte-by-byte"))];
    expect(scan(...bytes.map((b) => Uint8Array.of(b)))).toEqual(["byte-by-byte"]);
  });

  it("decodes UTF-8 rather than mangling it to latin-1", () => {
    expect(scan(osc52("café ✓ 日本"))).toEqual(["café ✓ 日本"]);
  });

  it("copies each of several sequences in one chunk", () => {
    expect(scan(osc52("first") + osc52("second"))).toEqual(["first", "second"]);
  });

  it("honours a write to any clipboard selection", () => {
    expect(scan(osc52("primary", { selection: "p" }))).toEqual(["primary"]);
  });

  it("never answers a clipboard read — it would leak the clipboard", () => {
    const onCopy = vi.fn();
    createOsc52Scanner(onCopy)(encode("\x1b]52;c;?\x07"));
    expect(onCopy).not.toHaveBeenCalled();
  });

  it("ignores a payload that is not valid base64", () => {
    expect(scan("\x1b]52;c;not!valid!base64\x07")).toEqual([]);
  });

  it("ignores an empty payload", () => {
    expect(scan("\x1b]52;c;\x07")).toEqual([]);
  });

  it("leaves other OSC sequences alone", () => {
    expect(scan("\x1b]0;some title\x07\x1b]8;;https://x\x07")).toEqual([]);
  });

  it("recovers when an ESC restarts the introducer mid-match", () => {
    expect(scan(`\x1b${osc52("after-a-stray-esc")}`)).toEqual(["after-a-stray-esc"]);
  });

  it("abandons an unterminated sequence instead of buffering forever", () => {
    const copied = scan("\x1b]52;c;", "A".repeat(2 << 20), osc52("still-works"));
    expect(copied).toEqual(["still-works"]);
  });
});
