// @vitest-environment jsdom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ConfigDir } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import { ConfigDirZones } from "@/workspace/config-dir-zones";
import type { WorkbenchMode } from "@/workspace/rucksack-layout";

const CONFIG_DIR: ConfigDir = {
  files: [
    configDirFile("TEST.md"),
    configDirFile("CLAUDE.md", { section: "claude" }),
    configDirFile("PI.md", { section: "pi" }),
  ],
  resolved: {
    claude: [
      { path: "TEST.md", section: "shared" },
      { path: "CLAUDE.md", section: "claude" },
    ],
    pi: [
      { path: "TEST.md", section: "shared" },
      { path: "PI.md", section: "pi" },
    ],
  },
  machine_local: {
    filenames: [],
    root_filenames: [],
    filename_suffixes: [],
    directory_prefixes: [],
  },
  harness_targets: { claude: "~/.customcode/claude", pi: "~/.customcode/pi" },
};

function renderZones(mode: WorkbenchMode) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ConfigDirZones configDir={CONFIG_DIR} skillSources={[]} mode={mode} filter="" />
    </QueryClientProvider>,
  );
}

const pickSection = (section: string) => {
  fireEvent.click(screen.getByTestId("config-dir-section-picker"));
  fireEvent.click(screen.getByTestId(`config-dir-section-option-${section}`));
};

afterEach(cleanup);

describe("the desktop layout", () => {
  it("keeps the four columns and mounts no mobile pane", () => {
    renderZones("desktop");
    expect(screen.getByTestId("config-dir-shared-pane")).toBeTruthy();
    expect(screen.getByTestId("config-dir-harness-pane")).toBeTruthy();
    expect(screen.getByTestId("config-dir-result-pane")).toBeTruthy();
    expect(screen.queryByTestId("config-dir-mobile-pane")).toBeNull();
  });
});

describe("the mobile layout", () => {
  it("lands on shared: one pane, the picker, the foot, no result button", () => {
    renderZones("mobile");
    expect(screen.getByTestId("config-dir-mobile-pane")).toBeTruthy();
    expect(screen.queryByTestId("config-dir-shared-pane")).toBeNull();
    expect(screen.getByTestId("config-dir-entry-shared:TEST.md")).toBeTruthy();
    expect(screen.getByTestId("config-dir-skill-sources")).toBeTruthy();
    expect(screen.getByTestId("config-dir-add-shared")).toBeTruthy();
    expect(screen.queryByTestId("config-dir-show-result")).toBeNull();
  });

  it("swaps the picked section's tree in, with that section's own extras", () => {
    renderZones("mobile");
    pickSection("pi");
    expect(screen.getByTestId("config-dir-entry-pi:PI.md")).toBeTruthy();
    expect(screen.queryByTestId("config-dir-entry-shared:TEST.md")).toBeNull();
    expect(screen.getByTestId("config-dir-add-harness")).toBeTruthy();
    expect(screen.getByTestId("config-dir-show-result")).toBeTruthy();
    expect(screen.queryByTestId("config-dir-skill-sources")).toBeNull();
  });

  it("pushes the result view over the harness view, and back restores it", () => {
    renderZones("mobile");
    pickSection("pi");
    fireEvent.click(screen.getByTestId("config-dir-show-result"));

    const push = within(screen.getByTestId("config-dir-result-push"));
    expect(push.getByTestId("config-dir-result-target").textContent).toBe(
      "~/.customcode/pi",
    );
    expect(push.getByTestId("config-dir-entry-result:TEST.md")).toBeTruthy();
    expect(push.queryByTestId("config-dir-section-picker")).toBeNull();
    expect(push.queryByTestId("config-dir-add-result")).toBeNull();
    expect(screen.getByTestId("config-dir-entry-pi:PI.md")).toBeTruthy();

    fireEvent.click(screen.getByTestId("config-dir-result-back"));
    expect(screen.queryByTestId("config-dir-result-push")).toBeNull();
    expect(screen.getByTestId("config-dir-entry-pi:PI.md")).toBeTruthy();
    expect(screen.getByTestId("config-dir-section-picker")).toBeTruthy();
  });

  it("carries focus into the pushed view and back, inert underneath", () => {
    renderZones("mobile");
    pickSection("pi");
    const tree = screen.getByTestId("config-dir-mobile-tree");
    const resultButton = screen.getByTestId("config-dir-show-result");
    expect(tree.hasAttribute("inert")).toBe(false);

    resultButton.focus();
    fireEvent.click(resultButton);
    expect(document.activeElement).toBe(screen.getByTestId("config-dir-result-back"));
    expect(screen.getByTestId("config-dir-mobile-tree").hasAttribute("inert")).toBe(
      true,
    );

    fireEvent.click(screen.getByTestId("config-dir-result-back"));
    expect(document.activeElement).toBe(screen.getByTestId("config-dir-show-result"));
    expect(screen.getByTestId("config-dir-mobile-tree").hasAttribute("inert")).toBe(
      false,
    );
  });
});
