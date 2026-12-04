import { describe, expect, it } from "vitest";
import type { ParcelStatus } from "@/api/types";
import {
  isMarkdownFilename,
  parcelDownloadHref,
  parcelPdfHref,
  parcelRows,
  parcelsWaitingLabel,
} from "@/workspace/parcels";

function parcel(overrides: Partial<ParcelStatus> = {}): ParcelStatus {
  return {
    id: "p1",
    filename: "build.log",
    size_bytes: 4200,
    project_id: 1,
    terminal_id: 7,
    created_at: new Date().toISOString(),
    ...overrides,
  };
}

function agoIso(secondsAgo: number): string {
  return new Date(Date.now() - secondsAgo * 1000).toISOString();
}

function map(...parcels: ParcelStatus[]): Record<string, ParcelStatus> {
  return Object.fromEntries(parcels.map((entry) => [entry.id, entry]));
}

describe("parcelRows", () => {
  it("shows only the viewed Project's Parcels", () => {
    const rows = parcelRows(
      map(
        parcel({ id: "mine", project_id: 1 }),
        parcel({ id: "theirs", project_id: 2 }),
      ),
      1,
    );
    expect(rows.map((row) => row.id)).toEqual(["mine"]);
  });

  it("is empty for a Project with nothing waiting", () => {
    expect(parcelRows(map(parcel({ project_id: 2 })), 1)).toEqual([]);
  });

  it("is empty before the first poll lands", () => {
    expect(parcelRows(undefined, 1)).toEqual([]);
  });

  it("orders the newest arrival first", () => {
    const rows = parcelRows(
      map(
        parcel({ id: "old", created_at: agoIso(600) }),
        parcel({ id: "new", created_at: agoIso(5) }),
        parcel({ id: "middle", created_at: agoIso(120) }),
      ),
      1,
    );
    expect(rows.map((row) => row.id)).toEqual(["new", "middle", "old"]);
  });

  it("breaks a tied stamp by id, so the order is stable across polls", () => {
    const sameMoment = agoIso(60);
    const rows = parcelRows(
      map(
        parcel({ id: "b", created_at: sameMoment }),
        parcel({ id: "a", created_at: sameMoment }),
      ),
      1,
    );
    expect(rows.map((row) => row.id)).toEqual(["a", "b"]);
  });

  it("sorts an unreadable stamp last rather than to the top", () => {
    const rows = parcelRows(
      map(
        parcel({ id: "broken", created_at: "not a date" }),
        parcel({ id: "real", created_at: agoIso(3600) }),
      ),
      1,
    );
    expect(rows.map((row) => row.id)).toEqual(["real", "broken"]);
  });

  it("says a Parcel's three facts: name, size and age", () => {
    const [row] = parcelRows(
      map(parcel({ filename: "build.log", size_bytes: 4200, created_at: agoIso(180) })),
      1,
    );
    expect(row.filename).toBe("build.log");
    expect(row.size).toBe("4.2 kB");
    expect(row.age).toBe("3m ago");
  });

  it("drops an unreadable age rather than printing a broken one", () => {
    const [row] = parcelRows(map(parcel({ created_at: "not a date" })), 1);
    expect(row.age).toBe("");
    expect(row.title).toBe("build.log · 4.2 kB · click to download");
  });

  it("carries the whole row in words for the truncated filename's title", () => {
    const [row] = parcelRows(
      map(
        parcel({
          filename: "a-very-long-artifact-name.tar.gz",
          size_bytes: 1_250_000,
          created_at: agoIso(120),
        }),
      ),
      1,
    );
    expect(row.title).toBe(
      "a-very-long-artifact-name.tar.gz · 1.3 MB · 2m ago · click to download",
    );
  });

  it("links each row at its own attachment endpoint", () => {
    const [row] = parcelRows(map(parcel({ id: "abc123" })), 1);
    expect(row.href).toBe("/api/parcels/abc123/download");
  });

  it("names the pane whose Agent mailed it", () => {
    const [row] = parcelRows(map(parcel({ terminal_id: 42 })), 1);
    expect(row.terminalId).toBe(42);
  });

  it("offers a render on a Markdown Parcel, named for the file it came from", () => {
    const [row] = parcelRows(
      map(parcel({ id: "abc123", filename: "release-notes.md" })),
      1,
    );
    expect(row.pdf).toEqual({
      parcelId: "abc123",
      href: "/api/parcels/abc123/pdf",
      downloadName: "release-notes.pdf",
    });
  });

  it("offers no render on a Parcel that is not Markdown", () => {
    const [row] = parcelRows(map(parcel({ filename: "build.log" })), 1);
    expect(row.pdf).toBeNull();
  });
});

describe("isMarkdownFilename", () => {
  it("accepts the two extensions that mean Markdown", () => {
    expect(isMarkdownFilename("notes.md")).toBe(true);
    expect(isMarkdownFilename("notes.markdown")).toBe(true);
  });

  it("folds case, though the server already lowercased the name", () => {
    expect(isMarkdownFilename("README.MD")).toBe(true);
    expect(isMarkdownFilename("Readme.Markdown")).toBe(true);
  });

  it("reads only the final extension, so a wrapped Markdown file is not one", () => {
    expect(isMarkdownFilename("notes.md.gz")).toBe(false);
    expect(isMarkdownFilename("readme.md.txt")).toBe(false);
  });

  it("refuses the near misses rather than growing a long tail", () => {
    expect(isMarkdownFilename("notes.txt")).toBe(false);
    expect(isMarkdownFilename("diagram.png")).toBe(false);
    expect(isMarkdownFilename("notes.mdx")).toBe(false);
  });

  it("refuses a name with no extension at all", () => {
    expect(isMarkdownFilename("file")).toBe(false);
    expect(isMarkdownFilename("")).toBe(false);
  });

  it("refuses a name that is only an extension — a dotfile has no stem", () => {
    expect(isMarkdownFilename(".md")).toBe(false);
    expect(isMarkdownFilename(".markdown")).toBe(false);
  });

  it("is not fooled by a name that merely contains the extension", () => {
    expect(isMarkdownFilename("md")).toBe(false);
    expect(isMarkdownFilename("a.mdown")).toBe(false);
    expect(isMarkdownFilename("notes.md.")).toBe(false);
  });
});

describe("parcelPdfHref", () => {
  it("is a relative URL at the Parcel's own render endpoint", () => {
    expect(parcelPdfHref("p1")).toBe("/api/parcels/p1/pdf");
  });

  it("escapes an id that would otherwise change the path", () => {
    expect(parcelPdfHref("a/b?c")).toBe("/api/parcels/a%2Fb%3Fc/pdf");
  });
});

describe("parcelDownloadHref", () => {
  it("is a relative URL — the browser holding the session collects it", () => {
    expect(parcelDownloadHref("p1")).toBe("/api/parcels/p1/download");
  });

  it("escapes an id that would otherwise change the path", () => {
    expect(parcelDownloadHref("a/b?c")).toBe("/api/parcels/a%2Fb%3Fc/download");
  });
});

describe("parcelsWaitingLabel", () => {
  it("says nothing when nothing is waiting", () => {
    expect(parcelsWaitingLabel(0)).toBeNull();
  });

  it("counts one Parcel in the singular", () => {
    expect(parcelsWaitingLabel(1)).toBe("1 Parcel waiting");
  });

  it("counts several in the plural", () => {
    expect(parcelsWaitingLabel(3)).toBe("3 Parcels waiting");
  });
});
