import type { Machine, Project } from "@/api/types";

export type SidebarView = "split" | "by-machine";

export const SIDEBAR_VIEW_STORAGE_KEY = "customcode.sidebar-view";

export function normalizeSidebarView(raw: string | null | undefined): SidebarView {
  return raw === "by-machine" ? "by-machine" : "split";
}

export interface MachineGroup {
  machine: Machine;
  projects: Project[];
}

export interface ProjectsByMachine {
  groups: MachineGroup[];
  noMachine: Project[];
}

function compareText(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

function compareMachines(a: Machine, b: Machine): number {
  return compareText(a.name, b.name) || a.id - b.id;
}

function compareProjects(a: Project, b: Project): number {
  return (
    Number(b.pinned) - Number(a.pinned) || compareText(a.name, b.name) || a.id - b.id
  );
}

export function groupProjectsByMachine(
  machines: readonly Machine[],
  projects: readonly Project[],
): ProjectsByMachine {
  const byMachineId = new Map<number, Project[]>(
    machines.map((machine) => [machine.id, []]),
  );
  const noMachine: Project[] = [];
  for (const project of [...projects].sort(compareProjects)) {
    const bucket =
      project.machine_id == null ? undefined : byMachineId.get(project.machine_id);
    (bucket ?? noMachine).push(project);
  }
  const groups = [...machines]
    .sort(compareMachines)
    .map((machine) => ({ machine, projects: byMachineId.get(machine.id) ?? [] }));
  return { groups, noMachine };
}
