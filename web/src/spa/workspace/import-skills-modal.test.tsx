// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SkillSource, SkillUpdateResult } from "@/api/types";
import { ImportSkillsModal } from "@/workspace/import-skills-modal";

const mocks = vi.hoisted(() => ({
  offered: vi.fn(),
  importSkills: vi.fn(),
  updateSource: vi.fn(),
}));

vi.mock("@/queries/use-rucksack", () => ({
  useOfferedSkills: (
    target: { ownerRepo: string; ref: string; sourceId?: number } | null,
  ) => mocks.offered(target),
  useImportSkills: () => ({ mutateAsync: mocks.importSkills, isPending: false }),
  useUpdateSkillSource: () => ({ mutateAsync: mocks.updateSource, isPending: false }),
}));

function offeredSkill(
  name: string,
  description: string,
  unavailable_reason: string | null = null,
) {
  return {
    name,
    path: `skills/${name}`,
    description,
    directory: `skills/${name}`,
    taken_by: null,
    name_usable: true,
    unavailable_reason,
  };
}

const OFFERED = [
  offeredSkill("tdd", "Test-driven development"),
  offeredSkill("grilling", "Grill a plan"),
];

const UPDATE_RESULT: SkillUpdateResult = {
  files_added: 0,
  files_updated: 1,
  files_removed: 0,
  skills_added: [],
  skills_unticked: [],
  skills_removed: [],
  imported_sha: "9f1c2ab",
  rucksack: {
    config_dir: {
      files: [],
      resolved: {},
      machine_local: {
        filenames: [],
        root_filenames: [],
        filename_suffixes: [],
        directory_prefixes: [],
      },
      harness_targets: {},
    },
    env: [],
    skill_sources: [],
  },
};

function source(overrides: Partial<SkillSource> = {}): SkillSource {
  return {
    id: 1,
    owner_repo: "octo/skills",
    tracked_ref: "main",
    imported_sha: "9f1c2ab3456789",
    imported_at: "2026-07-30T00:00:00Z",
    skills: [{ name: "tdd", directory: "skills/tdd", state: "present" }],
    ...overrides,
  };
}

function open(props: { sources: SkillSource[]; source?: SkillSource }) {
  const onClose = vi.fn();
  const onImported = vi.fn();
  render(<ImportSkillsModal onClose={onClose} onImported={onImported} {...props} />);
  return { onClose, onImported };
}

function browse(ownerRepo: string) {
  fireEvent.change(screen.getByTestId("skill-import-repo"), {
    target: { value: ownerRepo },
  });
  fireEvent.click(screen.getByTestId("skill-import-browse"));
}

function dialogTitle(): string | null {
  return screen.getByRole("dialog").getAttribute("aria-label");
}

function ticked(name: string): boolean {
  return screen.getByTestId(`skill-import-pick-${name}`).matches(":checked");
}

beforeEach(() => {
  mocks.offered.mockImplementation(
    (target: { ownerRepo: string; ref: string; sourceId?: number } | null) =>
      target == null
        ? { data: undefined, error: null, isFetching: false }
        : {
            data: {
              owner_repo: target.ownerRepo,
              ref: target.ref === "" ? "HEAD" : target.ref,
              resolved_sha: "9f1c2ab",
              skills: OFFERED,
            },
            error: null,
            isFetching: false,
          },
  );
  mocks.importSkills.mockResolvedValue({});
  mocks.updateSource.mockResolvedValue(UPDATE_RESULT);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("browsing a repository that already has a source", () => {
  it("becomes that source's update picker, pre-ticked with its picks", () => {
    open({ sources: [source()] });
    browse("octo/skills");

    expect(dialogTitle()).toBe("Update octo/skills");
    expect(screen.getByTestId("skill-import-adopted")).toBeTruthy();
    expect(ticked("tdd")).toBe(true);
    expect(ticked("grilling")).toBe(false);
  });

  it("shows no error, because nothing went wrong", () => {
    open({ sources: [source()] });
    browse("octo/skills");

    expect(screen.queryByTestId("skill-import-repo-error")).toBeNull();
    expect(screen.queryByTestId("skill-import-error")).toBeNull();
    expect(screen.queryByTestId("skill-import-submit-error")).toBeNull();
  });

  it("browses the source's own tracked ref, whatever was typed beside it", () => {
    open({ sources: [source({ tracked_ref: "main" })] });
    fireEvent.change(screen.getByTestId("skill-import-ref"), {
      target: { value: "v2" },
    });
    browse("  octo/skills  ");

    expect(mocks.offered).toHaveBeenLastCalledWith({
      ownerRepo: "octo/skills",
      ref: "main",
      sourceId: 1,
    });
    expect(screen.getByTestId("skill-import-repo")).toHaveProperty("disabled", true);
    expect(screen.getByTestId("skill-import-ref")).toHaveProperty("disabled", true);
  });

  it("applies through the update endpoint — never a second import", async () => {
    const { onClose } = open({ sources: [source()] });
    browse("octo/skills");
    fireEvent.click(screen.getByTestId("skill-import-pick-grilling"));
    fireEvent.click(screen.getByTestId("skill-import-submit"));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(mocks.updateSource).toHaveBeenCalledWith({
      sourceId: 1,
      draft: { skill_names: ["tdd", "grilling"] },
    });
    expect(mocks.importSkills).not.toHaveBeenCalled();
  });

  it("still disables a row the server flagged, and keeps its own tickable", () => {
    mocks.offered.mockReturnValue({
      data: {
        owner_repo: "octo/skills",
        ref: "main",
        resolved_sha: "9f1c2ab",
        skills: [
          offeredSkill("tdd", "Test-driven development"),
          offeredSkill(
            "grilling",
            "Grill a plan",
            "skills/grilling is already a skill you wrote — delete or rename it.",
          ),
        ],
      },
      error: null,
      isFetching: false,
    });
    open({ sources: [source()] });
    browse("octo/skills");

    expect(ticked("tdd")).toBe(true);
    expect(screen.getByTestId("skill-import-pick-tdd")).toHaveProperty(
      "disabled",
      false,
    );
    expect(screen.getByTestId("skill-import-pick-grilling")).toHaveProperty(
      "disabled",
      true,
    );
    expect(screen.getByTestId("skill-import-blocked-grilling")).toBeTruthy();
  });
});

describe("a picked skill upstream has deleted", () => {
  const withGone = () =>
    source({
      skills: [
        { name: "tdd", directory: "skills/tdd", state: "present" },
        { name: "ghost", directory: "skills/ghost", state: "present" },
      ],
    });

  it("is named as going, and does not block the apply", async () => {
    const { onClose } = open({ sources: [withGone()], source: withGone() });

    expect(screen.getByTestId("skill-import-gone").textContent).toContain("/ghost");
    expect(screen.getByTestId("skill-import-submit").textContent).toBe("Apply 1 skill");
    fireEvent.click(screen.getByTestId("skill-import-submit"));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(mocks.updateSource).toHaveBeenCalledWith({
      sourceId: 1,
      draft: { skill_names: ["tdd"] },
    });
  });
});

describe("browsing a repository with no source", () => {
  it("stays an import, with nothing ticked and nothing said", () => {
    open({ sources: [source({ id: 2, owner_repo: "mattpocock/skills" })] });
    browse("octo/skills");

    expect(dialogTitle()).toBe("Import skills");
    expect(screen.queryByTestId("skill-import-adopted")).toBeNull();
    expect(ticked("tdd")).toBe(false);
    expect(screen.getByTestId("skill-import-repo")).toHaveProperty("disabled", false);
  });

  it("imports exactly what was ticked", async () => {
    const { onClose } = open({ sources: [] });
    browse("octo/skills");
    fireEvent.click(screen.getByTestId("skill-import-pick-tdd"));
    fireEvent.click(screen.getByTestId("skill-import-submit"));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(mocks.importSkills).toHaveBeenCalledWith({
      owner_repo: "octo/skills",
      ref: "HEAD",
      skill_names: ["tdd"],
    });
    expect(mocks.updateSource).not.toHaveBeenCalled();
  });
});

describe("opened on a source from its own Update button", () => {
  it("says nothing about already having it — that door was never a surprise", () => {
    open({ sources: [source()], source: source() });

    expect(dialogTitle()).toBe("Update octo/skills");
    expect(screen.queryByTestId("skill-import-adopted")).toBeNull();
    expect(ticked("tdd")).toBe(true);
  });
});
