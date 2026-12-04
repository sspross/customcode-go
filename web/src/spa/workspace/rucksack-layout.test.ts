import { describe, expect, it } from "vitest";
import { MOBILE_MIN_WIDTH_PX, RUCKSACK_WIDE_MIN_PX } from "@/workspace/breakpoints";
import {
  configDirColumns,
  escapeAction,
  noMatchMessage,
  parseTab,
  RUCKSACK_HARNESS_PANEL,
  RUCKSACK_RESULT_PANEL,
  RUCKSACK_SHARED_PANEL,
  RUCKSACK_TAB_STORAGE_KEY,
  tabValue,
  workbenchMode,
} from "@/workspace/rucksack-layout";

describe("workbenchMode", () => {
  it("is desktop at the wide breakpoint and above", () => {
    expect(workbenchMode(RUCKSACK_WIDE_MIN_PX)).toBe("desktop");
    expect(workbenchMode(1920)).toBe("desktop");
  });

  it("is mobile everywhere below — two layouts, nothing between", () => {
    expect(workbenchMode(RUCKSACK_WIDE_MIN_PX - 1)).toBe("mobile");
    expect(workbenchMode(1000)).toBe("mobile");
    expect(workbenchMode(768)).toBe("mobile");
    expect(workbenchMode(390)).toBe("mobile");
    expect(workbenchMode(0)).toBe("mobile");
  });
});

describe("configDirColumns", () => {
  it("shows all three tree columns on desktop", () => {
    expect(configDirColumns("desktop")).toEqual(["shared", "harness", "result"]);
  });

  it("collapses to the one column on mobile, landing on shared", () => {
    expect(configDirColumns("mobile")).toEqual(["shared"]);
  });

  it("answers the mode function's two layouts and nothing else", () => {
    expect(configDirColumns(workbenchMode(1440))).toHaveLength(3);
    expect(configDirColumns(workbenchMode(1000))).toHaveLength(1);
    expect(configDirColumns(workbenchMode(390))).toHaveLength(1);
  });
});

describe("parseTab", () => {
  it("reads the stored environment tab", () => {
    expect(parseTab("environment")).toBe("environment");
  });

  it("defaults an empty slot to the Config Dir", () => {
    expect(parseTab(null)).toBe("config-dir");
  });

  it("defaults garbage to the Config Dir", () => {
    expect(parseTab("matrix")).toBe("config-dir");
    expect(parseTab("")).toBe("config-dir");
  });

  it("lands the environment half's retired name on the tab that replaced it", () => {
    expect(parseTab("carry-on")).toBe("environment");
  });

  it("lands a retired name on the tab it renamed", () => {
    expect(parseTab("claude-home")).toBe("config-dir");
    expect(parseTab("agent-homes")).toBe("config-dir");
  });

  it("round-trips what the writer stores", () => {
    expect(parseTab(tabValue("environment"))).toBe("environment");
    expect(parseTab(tabValue("config-dir"))).toBe("config-dir");
  });
});

describe("escapeAction", () => {
  it("clears a filter that holds something", () => {
    expect(escapeAction("skills")).toBe("clear-filter");
  });

  it("leaves the view once the filter is empty", () => {
    expect(escapeAction("")).toBe("leave-view");
  });
});

describe("noMatchMessage", () => {
  it("says the query back, so both halves answer a filter the same way", () => {
    expect(noMatchMessage("tdd")).toBe("Nothing here matches “tdd”.");
  });

  it("quotes what was typed, not the spaces around it", () => {
    expect(noMatchMessage("  tdd  ")).toBe("Nothing here matches “tdd”.");
  });
});

describe("layout constants", () => {
  it("keeps the one boundary the two layouts share", () => {
    expect(RUCKSACK_WIDE_MIN_PX).toBe(1152);
  });

  it("keeps the mobile boundary above one third of a 2560px screen", () => {
    expect(MOBILE_MIN_WIDTH_PX).toBe(900);
  });

  it("gives each tree column its own persisted band, at the canvas's widths", () => {
    expect(RUCKSACK_SHARED_PANEL.storageKey).toBe("rucksack-shared");
    expect(RUCKSACK_SHARED_PANEL.defaultWidth).toBe(290);
    expect(RUCKSACK_HARNESS_PANEL.storageKey).toBe("rucksack-harness");
    expect(RUCKSACK_HARNESS_PANEL.defaultWidth).toBe(230);
    expect(RUCKSACK_RESULT_PANEL.storageKey).toBe("rucksack-result");
    expect(RUCKSACK_RESULT_PANEL.defaultWidth).toBe(300);
  });

  it("keeps the persisted tab off the Inspector's section namespace", () => {
    expect(RUCKSACK_TAB_STORAGE_KEY).toBe("customcode.rucksack.zone");
  });
});
