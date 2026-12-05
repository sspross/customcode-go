// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ConfigDir, ConfigDirFile } from "@/api/types";
import { ConfigDirColumn } from "@/workspace/config-dir-column";
import { configDirFile } from "@/workspace/config-dir-fixture";
import { columnView } from "@/workspace/config-dir-nav";
import { overrideOffersByRow } from "@/workspace/config-dir-override";
import type { ConfigSection } from "@/workspace/config-section";

const file = (
  path: string,
  section: ConfigSection,
  overrides: Partial<ConfigDirFile> = {},
): ConfigDirFile => configDirFile(path, { section, ...overrides });

const dir = (files: ConfigDirFile[], resolved: ConfigDir["resolved"]): ConfigDir => ({
  files,
  resolved,
  machine_local: {
    filenames: [],
    root_filenames: [],
    filename_suffixes: [],
    directory_prefixes: [],
  },
  harness_targets: { claude: "~/.customcode/claude", pi: "~/.customcode/pi" },
});

function renderColumn(
  configDir: ConfigDir,
  column: "shared" | "harness" | "result",
  extras: Partial<Parameters<typeof ConfigDirColumn>[0]> = {},
) {
  const view = columnView(configDir, column, "claude");
  const handlers = {
    onActivate: vi.fn(),
    onSetExpanded: vi.fn(),
    onDelete: vi.fn(),
    onOverride: vi.fn(),
  };
  render(
    <ConfigDirColumn
      view={view}
      filter=""
      expandedKeys={new Set<string>()}
      importedRepos={new Map<string, string>()}
      overrideOffers={overrideOffersByRow(configDir.files)}
      dirtyKeys={new Set<string>()}
      selectedKey={null}
      {...handlers}
      {...extras}
    />,
  );
  return handlers;
}

afterEach(cleanup);

describe("the result column", () => {
  const store = dir(
    [
      file("TEST.md", "shared"),
      file("CLAUDE.md", "claude", {
        override: { kind: "none", unit: null, path: null, reason: null },
      }),
      file("skills/customcode-notebook/SKILL.md", "shared", {
        read_only: true,
        read_only_reason: "customcode's own code",
        deploy_owned: true,
        override: {
          kind: "refused",
          unit: null,
          path: "skills/customcode-notebook",
          reason: "customcode's own code — no section may hold a copy",
        },
      }),
    ],
    {
      claude: [
        { path: "TEST.md", section: "shared" },
        { path: "CLAUDE.md", section: "claude" },
        { path: "skills/customcode-notebook/SKILL.md", section: "shared" },
      ],
      pi: [],
    },
  );

  it("colours each row by the origin the server resolved", () => {
    renderColumn(store, "result", { targetPath: "~/.customcode/claude" });
    expect(
      screen.getByTestId("config-dir-entry-result:TEST.md").getAttribute("data-origin"),
    ).toBe("shared");
    expect(
      screen
        .getByTestId("config-dir-entry-result:CLAUDE.md")
        .getAttribute("data-origin"),
    ).toBe("claude");
  });

  it("labels the head with the path the tree lands at, and offers no +", () => {
    renderColumn(store, "result", { targetPath: "~/.customcode/claude" });
    expect(screen.getByTestId("config-dir-result-target").textContent).toBe(
      "~/.customcode/claude",
    );
    expect(screen.queryByTestId("config-dir-add-result")).toBeNull();
  });

  it("draws the override affordance where the server offered, nothing where it refused", () => {
    const handlers = renderColumn(store, "result", {
      expandedKeys: new Set(["result:skills"]),
    });
    fireEvent.click(screen.getByTestId("config-dir-override-result:TEST.md"));
    expect(handlers.onOverride).toHaveBeenCalledTimes(1);
    expect(handlers.onActivate).not.toHaveBeenCalled();
    expect(
      screen.queryByTestId(
        "config-dir-override-blocked-result:skills/customcode-notebook",
      ),
    ).toBeNull();
    expect(screen.queryByTestId("config-dir-override-result:CLAUDE.md")).toBeNull();
    expect(screen.queryByTestId("config-dir-delete-result:TEST.md")).toBeNull();
  });
});

describe("the store columns", () => {
  const store = dir(
    [
      file("TEST.md", "shared"),
      file("statusline.py", "claude", {
        read_only: true,
        read_only_reason: "customcode's own code",
        deploy_owned: true,
      }),
    ],
    { claude: [], pi: [] },
  );

  it("offers New folder and New file from the column's own +", () => {
    const onAdd = vi.fn();
    renderColumn(store, "shared", { onAdd });
    fireEvent.click(screen.getByTestId("config-dir-add-shared"));
    fireEvent.click(screen.getByTestId("config-dir-add-folder-shared"));
    expect(onAdd).toHaveBeenCalledWith("folder");
  });

  it("wears no read-only chip: the row deletes nothing, and the Save button says why", () => {
    renderColumn(store, "harness");
    const row = screen.getByTestId("config-dir-entry-claude:statusline.py");
    expect(row.textContent).not.toMatch(/read only/);
    expect(screen.queryByTestId("config-dir-delete-claude:statusline.py")).toBeNull();
    cleanup();
    renderColumn(store, "shared");
    expect(screen.getByTestId("config-dir-delete-shared:TEST.md")).toBeTruthy();
  });

  it("names customcode's own rows with the deploy chip, and no one else's", () => {
    renderColumn(store, "harness");
    expect(
      screen.getByTestId("config-dir-deploy-owned-claude:statusline.py").textContent,
    ).toBe("deploy");
    cleanup();
    renderColumn(store, "shared");
    expect(screen.queryByTestId("config-dir-deploy-owned-shared:TEST.md")).toBeNull();
  });

  it("lets the harness head pick another Harness, offering no shared option", () => {
    const onPickHarness = vi.fn();
    renderColumn(store, "harness", { onPickHarness });
    fireEvent.click(screen.getByTestId("config-dir-section-picker"));
    expect(screen.queryByTestId("config-dir-section-option-shared")).toBeNull();
    fireEvent.click(screen.getByTestId("config-dir-section-option-pi"));
    expect(onPickHarness).toHaveBeenCalledWith("pi");
  });
});

describe("the mobile column head", () => {
  const store = dir([file("TEST.md", "shared"), file("CLAUDE.md", "claude")], {
    claude: [
      { path: "TEST.md", section: "shared" },
      { path: "CLAUDE.md", section: "claude" },
    ],
    pi: [],
  });

  it("offers every section in the picker, shared included", () => {
    const onPickSection = vi.fn();
    renderColumn(store, "shared", { onPickSection });
    fireEvent.click(screen.getByTestId("config-dir-section-picker"));
    expect(screen.getByTestId("config-dir-section-option-shared")).toBeTruthy();
    expect(screen.getByTestId("config-dir-section-option-claude")).toBeTruthy();
    fireEvent.click(screen.getByTestId("config-dir-section-option-pi"));
    expect(onPickSection).toHaveBeenCalledWith("pi");
  });

  it("offers the result button only where the caller put a target behind it", () => {
    const onShowResult = vi.fn();
    renderColumn(store, "harness", { onPickSection: vi.fn(), onShowResult });
    fireEvent.click(screen.getByTestId("config-dir-show-result"));
    expect(onShowResult).toHaveBeenCalledTimes(1);
    cleanup();
    renderColumn(store, "shared", { onPickSection: vi.fn() });
    expect(screen.queryByTestId("config-dir-show-result")).toBeNull();
  });

  it("heads the pushed result view with back and the landing path, nothing else", () => {
    const onBack = vi.fn();
    renderColumn(store, "result", {
      onBack,
      targetPath: "~/.customcode/claude",
    });
    expect(screen.getByTestId("config-dir-result-target").textContent).toBe(
      "~/.customcode/claude",
    );
    expect(screen.queryByTestId("config-dir-section-picker")).toBeNull();
    expect(screen.queryByTestId("config-dir-add-result")).toBeNull();
    fireEvent.click(screen.getByTestId("config-dir-result-back"));
    expect(onBack).toHaveBeenCalledTimes(1);
  });
});
