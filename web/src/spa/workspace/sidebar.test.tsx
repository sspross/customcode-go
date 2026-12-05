// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { Machine, Project } from "@/api/types";
import { Sidebar } from "@/workspace/sidebar";
import { machine, project } from "@/workspace/sidebar-fixture";
import type { SidebarView } from "@/workspace/sidebar-view";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

function renderSidebar(
  machines: Machine[],
  onNewProject: (machineId?: number) => void,
  {
    projects = [],
    view = "split",
    isMobile = false,
    onViewChange = () => {},
  }: {
    projects?: Project[];
    view?: SidebarView;
    isMobile?: boolean;
    onViewChange?: (next: SidebarView) => void;
  } = {},
) {
  render(
    <Sidebar
      view={view}
      onViewChange={onViewChange}
      isMobile={isMobile}
      projects={projects}
      machines={machines}
      isLoading={false}
      selectedProjectId={null}
      selectedMachineId={null}
      rucksackActive={false}
      globalNotebookActive={false}
      projectHasLivePty={() => false}
      projectAgentState={() => undefined}
      machineConnected={() => true}
      machineOsUpdates={() => undefined}
      onSelectProject={() => {}}
      onNewProject={onNewProject}
      onRequestRemove={() => {}}
      onRequestLink={() => {}}
      onAddMachine={() => {}}
      onOpenRucksack={() => {}}
      onOpenGlobalNotebook={() => {}}
      onOpenMachine={() => {}}
      onRequestRemoveMachine={() => {}}
      onSetProjectColor={() => {}}
      onSetMachineColor={() => {}}
      onTogglePin={() => {}}
    />,
  );
}

it("lists New Project first in every Machine menu", () => {
  renderSidebar([machine(1, "alpha"), machine(2, "beta")], () => {});

  for (const row of screen.getAllByTestId("machine-row")) {
    fireEvent.click(within(row).getByTitle("Machine menu"));
    expect(screen.getAllByRole("menuitem")[0].textContent).toBe("New Project…");
    fireEvent.keyDown(document, { key: "Escape" });
  }
});

it("opens New Project for the Machine whose menu was used", () => {
  const onNewProject = vi.fn();
  renderSidebar([machine(1, "alpha"), machine(2, "beta")], onNewProject);

  const beta = screen.getAllByTestId("machine-row")[1];
  fireEvent.click(within(beta).getByTitle("Machine menu"));
  fireEvent.click(screen.getByRole("menuitem", { name: "New Project…" }));

  expect(onNewProject).toHaveBeenCalledWith(2);
});

it("opens New Project without a Machine from the Split view's add button", () => {
  const onNewProject = vi.fn();
  renderSidebar([machine(1, "alpha")], onNewProject, { view: "split" });

  fireEvent.click(screen.getByTestId("add-project"));

  expect(onNewProject).toHaveBeenCalledWith();
});

function sectionLabels(): string[] {
  return screen
    .getAllByTestId("sidebar-section-label")
    .map((label) => label.textContent ?? "");
}

function textWithoutIcons(element: Element | null): string {
  if (!element) return "";
  const copy = element.cloneNode(true) as Element;
  for (const icon of copy.querySelectorAll("svg")) icon.remove();
  return copy.textContent ?? "";
}

function sidebarRowNames(): string[] {
  return Array.from(
    screen
      .getByTestId("sidebar")
      .querySelectorAll(
        '[data-testid="machine-row"], [data-testid="project-row"], [data-testid="sidebar-section-label"]',
      ),
  ).map((row) =>
    row.getAttribute("data-testid") === "machine-row"
      ? `machine:${textWithoutIcons(row.querySelector('[title="Machine setup"]'))}`
      : row.getAttribute("data-testid") === "project-row"
        ? `project:${textWithoutIcons(row.querySelector("button"))}`
        : `label:${row.textContent}`,
  );
}

it("shows both section headers in Split view", () => {
  renderSidebar([machine(1, "alpha")], () => {}, { view: "split" });

  expect(sectionLabels()).toEqual(["Projects", "Machines"]);
  expect(screen.getByTestId("add-project")).toBeTruthy();
  expect(screen.getByTestId("add-machine")).toBeTruthy();
});

it("lists Projects under their Machine's header in By Machine view", () => {
  renderSidebar([machine(2, "beta"), machine(1, "alpha")], () => {}, {
    view: "by-machine",
    projects: [
      project(1, "web", 2),
      project(2, "api", 1),
      project(3, "infra", 2, true),
    ],
  });

  expect(sidebarRowNames()).toEqual([
    "label:Machines",
    "machine:alpha",
    "project:api",
    "machine:beta",
    "project:infra",
    "project:web",
  ]);
  expect(screen.getByTestId("add-machine")).toBeTruthy();
  expect(screen.queryByTestId("add-project")).toBeNull();
});

it("adds the No Machine group only when a Project needs it", () => {
  renderSidebar([machine(1, "alpha")], () => {}, {
    view: "by-machine",
    projects: [project(1, "web", 1)],
  });
  expect(sectionLabels()).not.toContain("No Machine");
  cleanup();

  renderSidebar([machine(1, "alpha")], () => {}, {
    view: "by-machine",
    projects: [project(1, "web", 1), project(2, "orphan", null)],
  });
  expect(sidebarRowNames()).toEqual([
    "label:Machines",
    "machine:alpha",
    "project:web",
    "label:No Machine",
    "project:orphanno machine",
  ]);
});

it("shows the Enroll a Machine button, then No Machine, when there are no Machines", () => {
  renderSidebar([], () => {}, {
    view: "by-machine",
    projects: [project(1, "orphan", null)],
  });

  expect(emptyStateActions()).toEqual(["Enroll a Machine"]);
  expect(sidebarRowNames()).toEqual([
    "label:Machines",
    "label:No Machine",
    "project:orphanno machine",
  ]);
});

function emptyStateActions(): string[] {
  return screen.getAllByTestId("empty-state-action").map((node) => node.textContent);
}

it.each<SidebarView>(["split", "by-machine"])(
  "names only Enroll a Machine while there is no Machine (%s)",
  (view) => {
    renderSidebar([], () => {}, { view });

    expect(emptyStateActions()).toEqual(["Enroll a Machine"]);
  },
);

it.each<SidebarView>(["split", "by-machine"])(
  "names only Add a Project once a Machine exists without a Project (%s)",
  (view) => {
    const onNewProject = vi.fn();
    renderSidebar([machine(1, "alpha")], onNewProject, { view });

    expect(emptyStateActions()).toEqual(["Add a Project"]);
    fireEvent.click(screen.getByTestId("empty-state-action"));
    expect(onNewProject).toHaveBeenCalledTimes(1);
  },
);

it("names no next action in the Sidebar once a Project exists", () => {
  renderSidebar([machine(1, "alpha")], () => {}, {
    projects: [project(1, "web", 1)],
  });

  expect(screen.queryAllByTestId("empty-state-action")).toEqual([]);
});

it("leaves the view switch out of the desktop Sidebar", () => {
  renderSidebar([machine(1, "alpha")], () => {});

  expect(screen.queryByRole("tablist", { name: "Sidebar view" })).toBeNull();
});

it("puts the view switch in the mobile drawer, above Rucksack and Notebook", () => {
  renderSidebar([machine(1, "alpha")], () => {}, {
    isMobile: true,
    view: "by-machine",
  });

  const order = Array.from(
    screen
      .getByTestId("sidebar")
      .querySelectorAll(
        '[data-testid="sidebar-view-switch"], [data-testid="open-rucksack"], [data-testid="open-global-notebook"]',
      ),
  ).map((node) => node.getAttribute("data-testid"));
  expect(order).toEqual([
    "sidebar-view-switch",
    "open-rucksack",
    "open-global-notebook",
  ]);
  expect(
    screen.getByRole("tab", { name: /By Machine/ }).getAttribute("aria-selected"),
  ).toBe("true");
});

it("reports the view picked in the mobile drawer", () => {
  const onViewChange = vi.fn();
  renderSidebar([machine(1, "alpha")], () => {}, { isMobile: true, onViewChange });

  fireEvent.click(screen.getByRole("tab", { name: /By Machine/ }));

  expect(onViewChange).toHaveBeenCalledWith("by-machine");
});
