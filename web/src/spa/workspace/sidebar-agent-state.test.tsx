// @vitest-environment jsdom

import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { AgentState } from "@/api/types";
import { Sidebar } from "@/workspace/sidebar";
import { machine, project } from "@/workspace/sidebar-fixture";
import type { SidebarView } from "@/workspace/sidebar-view";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const PROJECTS = [project(1, "api", 1), project(2, "docs", 1), project(3, "site", 1)];

function presenceDots(
  view: SidebarView,
  liveProjectIds: number[],
  states: Record<number, AgentState>,
): Record<string, HTMLElement> {
  render(
    <Sidebar
      view={view}
      onViewChange={() => {}}
      projects={PROJECTS}
      machines={[machine(1, "server")]}
      isLoading={false}
      selectedProjectId={null}
      selectedMachineId={null}
      rucksackActive={false}
      globalNotebookActive={false}
      projectHasLivePty={(projectId) => liveProjectIds.includes(projectId)}
      projectAgentState={(projectId) => states[projectId]}
      machineConnected={() => true}
      machineOsUpdates={() => undefined}
      onSelectProject={() => {}}
      onNewProject={() => {}}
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
  const dots: Record<string, HTMLElement> = {};
  for (const row of screen.getAllByTestId("project-row")) {
    const name = PROJECTS.find((candidate) =>
      row.textContent?.includes(candidate.name),
    )?.name;
    if (name) dots[name] = within(row).getByTestId("sidebar-presence");
  }
  return dots;
}

describe.each<SidebarView>(["split", "by-machine"])(
  "Agent State on the Presence dot, %s view",
  (view) => {
    it("shows the Project's rolled-up state in place of the running dot", () => {
      const dots = presenceDots(view, [1, 2, 3], {
        1: "blocked",
        2: "working",
        3: "idle",
      });

      expect(dots.api.textContent).toBe("◆");
      expect(dots.api.dataset.agentState).toBe("blocked");
      expect(dots.api.title).toBe("Agent blocked");
      expect(dots.api.className).toContain("text-attention");

      expect(dots.docs.textContent).toBe("◆");
      expect(dots.docs.dataset.agentState).toBe("working");
      expect(dots.docs.title).toBe("Agent working");
      expect(dots.docs.className).toContain("text-working");

      expect(dots.site.textContent).toBe("◇");
      expect(dots.site.dataset.agentState).toBe("idle");
      expect(dots.site.title).toBe("Agent idle");
      expect(dots.site.className).toContain("text-ok");
    });

    it("leaves the dot of a Project with none as it was", () => {
      const dots = presenceDots(view, [1], {});

      expect(dots.api.outerHTML).toBe(
        '<span class="flex-none text-[9px] leading-none text-ok" title="A shell is running" data-testid="sidebar-presence">●</span>',
      );
      expect(dots.docs.outerHTML).toBe(
        '<span class="flex-none text-[9px] leading-none text-absent" title="No shell running" data-testid="sidebar-presence">○</span>',
      );
    });

    it("shows no state on a Project without a running shell", () => {
      const dots = presenceDots(view, [], { 1: "working" });

      expect(dots.api.textContent).toBe("○");
      expect(dots.api.dataset.agentState).toBeUndefined();
    });
  },
);
