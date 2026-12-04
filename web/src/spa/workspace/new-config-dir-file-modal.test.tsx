// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ConfigDirFile } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import type { ConfigSection } from "@/workspace/config-section";
import {
  NewConfigDirFileModal,
  type NewFileMode,
} from "@/workspace/new-config-dir-file-modal";

const mocks = vi.hoisted(() => ({ createFile: vi.fn() }));

vi.mock("@/queries/use-rucksack", () => ({
  useCreateConfigDirFile: () => ({ mutateAsync: mocks.createFile, isPending: false }),
}));

const file = (path: string, section: ConfigDirFile["section"]): ConfigDirFile =>
  configDirFile(path, { section, size_bytes: 10 });

const BAG = [file("settings.json", "claude")];

function open(
  section: ConfigSection = "shared",
  mode: NewFileMode = "file",
  files: readonly ConfigDirFile[] = BAG,
) {
  const onCreated = vi.fn();
  render(
    <NewConfigDirFileModal
      mode={mode}
      section={section}
      files={files}
      machineLocal={{
        filenames: ["auth.json"],
        filename_suffixes: [],
        root_filenames: [],
        directory_prefixes: ["sessions/"],
      }}
      onClose={vi.fn()}
      onCreated={onCreated}
    />,
  );
  return { onCreated };
}

const type = (value: string) =>
  fireEvent.change(screen.getByTestId("config-dir-new-name"), { target: { value } });

beforeEach(() => {
  mocks.createFile.mockReset();
  mocks.createFile.mockImplementation(async (body: { section: string; path: string }) =>
    file(body.path, body.section as ConfigDirFile["section"]),
  );
});

afterEach(cleanup);

describe("the destination", () => {
  it("names the column's section and never asks again", () => {
    open("pi");
    expect(screen.getByTestId("config-dir-new-section").textContent).toBe("pi only");
    expect(screen.queryByTestId("config-dir-new-section-shared")).toBeNull();
  });

  it("creates in the section it was handed", async () => {
    const { onCreated } = open("pi");
    type("AGENTS.md");
    fireEvent.click(screen.getByTestId("config-dir-new-submit"));
    await waitFor(() => expect(mocks.createFile).toHaveBeenCalledTimes(1));
    expect(mocks.createFile).toHaveBeenCalledWith({
      section: "pi",
      path: "AGENTS.md",
      text: "",
    });
    expect(onCreated).toHaveBeenCalledWith({ section: "pi", path: "AGENTS.md" });
  });

  it("judges 'already taken' in its own section alone", () => {
    open("claude");
    type("settings.json");
    expect(screen.getByTestId("config-dir-new-error").textContent).toMatch(
      /already in claude only/,
    );
    cleanup();
    open("pi");
    type("settings.json");
    expect(screen.queryByTestId("config-dir-new-error")).toBeNull();
  });

  it("refuses a Harness's Machine-local file whatever the destination", () => {
    open("shared");
    type("auth.json");
    expect(screen.getByTestId("config-dir-new-error").textContent).toMatch(
      /Machine-local/,
    );
  });
});

describe("the folder mode", () => {
  it("makes a folder under skills/ a skill: SKILL.md, seeded, command previewed", async () => {
    const { onCreated } = open("shared", "folder");
    type("skills/my-skill");
    expect(screen.getByTestId("config-dir-new-skill-preview").textContent).toContain(
      "skills/my-skill/SKILL.md",
    );
    expect(screen.getByTestId("config-dir-new-skill-preview").textContent).toContain(
      "/my-skill",
    );
    fireEvent.click(screen.getByTestId("config-dir-new-submit"));
    await waitFor(() => expect(mocks.createFile).toHaveBeenCalledTimes(1));
    const body = mocks.createFile.mock.calls[0][0];
    expect(body.path).toBe("skills/my-skill/SKILL.md");
    expect(body.text).toContain("name: my-skill");
    expect(onCreated).toHaveBeenCalledWith({
      section: "shared",
      path: "skills/my-skill/SKILL.md",
    });
  });

  it("asks a plain folder for its first file, since a folder exists through its files", async () => {
    open("claude", "folder");
    type("hooks");
    expect(screen.getByTestId("config-dir-new-submit").hasAttribute("disabled")).toBe(
      true,
    );
    fireEvent.change(screen.getByTestId("config-dir-new-first-file"), {
      target: { value: "on-start.sh" },
    });
    fireEvent.click(screen.getByTestId("config-dir-new-submit"));
    await waitFor(() => expect(mocks.createFile).toHaveBeenCalledTimes(1));
    expect(mocks.createFile).toHaveBeenCalledWith({
      section: "claude",
      path: "hooks/on-start.sh",
      text: "",
    });
  });

  it("refuses a first file that smuggles a deeper folder in", () => {
    open("shared", "folder");
    type("hooks");
    fireEvent.change(screen.getByTestId("config-dir-new-first-file"), {
      target: { value: "sub/on-start.sh" },
    });
    expect(screen.getByTestId("config-dir-new-error").textContent).toMatch(
      /the folder above is the other field/,
    );
  });
});
