import { afterEach, describe, expect, it, vi } from "vitest";
import {
  defaultPlace,
  loadWorkspacePlace,
  parseWorkspacePlace,
  saveWorkspacePlace,
  WORKSPACE_PLACE_STORAGE_KEY,
  type WorkspacePlace,
} from "@/workspace/workspace-place";

const roundTrip = (place: WorkspacePlace) => parseWorkspacePlace(JSON.stringify(place));

describe("parseWorkspacePlace", () => {
  it("round-trips every selection kind", () => {
    const places: WorkspacePlace[] = [
      { selection: { kind: "project", id: 7 }, rememberedProjectId: 7 },
      { selection: { kind: "project", id: null }, rememberedProjectId: null },
      { selection: { kind: "machine", id: 3 }, rememberedProjectId: 7 },
      { selection: { kind: "machine", id: "new" }, rememberedProjectId: null },
      { selection: { kind: "rucksack" }, rememberedProjectId: 2 },
      { selection: { kind: "global-notebook" }, rememberedProjectId: null },
    ];
    for (const place of places) {
      expect(roundTrip(place)).toEqual(place);
    }
  });

  it("reads an empty slot as the default place — a fresh tab lands on the first Project", () => {
    expect(parseWorkspacePlace(null)).toEqual(defaultPlace());
  });

  it("reads non-JSON garbage as the default rather than throwing", () => {
    expect(parseWorkspacePlace("not json")).toEqual(defaultPlace());
    expect(parseWorkspacePlace("")).toEqual(defaultPlace());
  });

  it("reads well-formed JSON of the wrong shape as the default", () => {
    expect(parseWorkspacePlace("42")).toEqual(defaultPlace());
    expect(parseWorkspacePlace("null")).toEqual(defaultPlace());
    expect(parseWorkspacePlace("[]")).toEqual(defaultPlace());
    expect(parseWorkspacePlace("{}")).toEqual(defaultPlace());
  });

  it("rejects a selection kind from a future version — a wrong guess would strand the user", () => {
    expect(
      parseWorkspacePlace(
        JSON.stringify({ selection: { kind: "settings" }, rememberedProjectId: null }),
      ),
    ).toEqual(defaultPlace());
  });

  it("rejects ids of the wrong type", () => {
    expect(
      parseWorkspacePlace(
        JSON.stringify({
          selection: { kind: "project", id: "7" },
          rememberedProjectId: null,
        }),
      ),
    ).toEqual(defaultPlace());
    expect(
      parseWorkspacePlace(
        JSON.stringify({
          selection: { kind: "machine", id: null },
          rememberedProjectId: null,
        }),
      ),
    ).toEqual(defaultPlace());
    expect(
      parseWorkspacePlace(
        JSON.stringify({ selection: { kind: "rucksack" }, rememberedProjectId: "2" }),
      ),
    ).toEqual(defaultPlace());
  });

  it("rejects a place missing either half — the two restore together or not at all", () => {
    expect(
      parseWorkspacePlace(JSON.stringify({ selection: { kind: "rucksack" } })),
    ).toEqual(defaultPlace());
    expect(parseWorkspacePlace(JSON.stringify({ rememberedProjectId: 2 }))).toEqual(
      defaultPlace(),
    );
  });
});

describe("where the place is kept", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("lives in the tab's sessionStorage and never in localStorage, so two tabs keep their own place", () => {
    const tab = new Map<string, string>();
    const writeShared = vi.fn();
    vi.stubGlobal("sessionStorage", {
      getItem: (key: string) => tab.get(key) ?? null,
      setItem: (key: string, value: string) => tab.set(key, value),
    });
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: writeShared });
    const place: WorkspacePlace = {
      selection: { kind: "machine", id: 3 },
      rememberedProjectId: 7,
    };

    saveWorkspacePlace(place);

    expect(tab.has(WORKSPACE_PLACE_STORAGE_KEY)).toBe(true);
    expect(writeShared).not.toHaveBeenCalled();
    expect(loadWorkspacePlace()).toEqual(place);
  });
});
