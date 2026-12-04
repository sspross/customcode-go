import { describe, expect, it } from "vitest";
import {
  acceptedDropId,
  FILE_DROP_MAX_SIZE_MB,
  namedFile,
} from "@/workspace/file-drop";
import serverDropLimit from "../../../../internal/droplimit/droplimit.go?raw";

describe("namedFile", () => {
  it("keeps an existing filename untouched", () => {
    const file = new File(["x"], "report.pdf", { type: "application/pdf" });
    expect(namedFile(file)).toBe(file);
  });

  it("synthesizes a name from the MIME type for a pasted screenshot blob", () => {
    const pasted = new File(["img"], "", { type: "image/png" });
    const named = namedFile(pasted);
    expect(named.name).toBe("pasted-image.png");
    expect(named.type).toBe("image/png");
  });

  it("falls back to a .bin extension when the MIME type is unknown", () => {
    const pasted = new File(["x"], "", { type: "" });
    expect(namedFile(pasted).name).toBe("pasted-image.bin");
  });
});

describe("acceptedDropId", () => {
  it("reads the 202 acceptance body", () => {
    expect(acceptedDropId({ drop_id: "a1b2" })).toBe("a1b2");
  });

  it("normalizes a numeric id to the string the drops map is keyed by", () => {
    expect(acceptedDropId({ drop_id: 7 })).toBe("7");
  });

  it("is null for an unrecognized body (nothing to watch)", () => {
    expect(acceptedDropId({})).toBeNull();
    expect(acceptedDropId(null)).toBeNull();
    expect(acceptedDropId({ drop_id: "" })).toBeNull();
  });
});

describe("the size cap", () => {
  it("is the server's droplimit.MaxSizeMB, so the pre-check refuses what the upload would", () => {
    const serverCap = /^\s*MaxSizeMB\s*=\s*(\d+)$/m.exec(serverDropLimit);
    expect(serverCap?.[1]).toBe(String(FILE_DROP_MAX_SIZE_MB));
  });
});
