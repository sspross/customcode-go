import type { EnvProjectsDraft } from "@/api/types";

export interface EnvReach {
  project_ids: number[];
}

export function nextProjectIds(
  reach: EnvReach,
  projectId: number,
  next: boolean,
): EnvProjectsDraft {
  const ids = new Set(reach.project_ids);
  if (next) ids.add(projectId);
  else ids.delete(projectId);
  return { project_ids: [...ids] };
}

export function cellChecked(reach: EnvReach, projectId: number): boolean {
  return reach.project_ids.includes(projectId);
}

export function envCellKey(envId: number, projectId: number): string {
  return `${envId}:project:${projectId}`;
}

export interface FilterableVariable {
  name: string;
  value: string;
}

export function filterVariables<T extends FilterableVariable>(
  variables: readonly T[],
  query: string,
): T[] {
  const needle = query.trim().toLowerCase();
  if (needle === "") return [...variables];
  return variables.filter(
    (variable) =>
      variable.name.toLowerCase().includes(needle) ||
      variable.value.toLowerCase().includes(needle),
  );
}

export const COLUMN_LABEL_MAX_CHARS = 7;

export const COLUMN_LABEL_MIN_CUT_CHARS = 6;

function labelAt(name: string, cut: number): string {
  if (name.length <= COLUMN_LABEL_MAX_CHARS || cut >= name.length) return name;
  return `${name.slice(0, cut)}…`;
}

export function columnLabels(names: readonly string[]): string[] {
  const longest = names.reduce((max, name) => Math.max(max, name.length), 0);
  for (let cut = COLUMN_LABEL_MIN_CUT_CHARS; cut <= longest; cut++) {
    const labels = names.map((name) => labelAt(name, cut));
    if (new Set(labels).size === labels.length) return labels;
  }
  return names.map((name) => labelAt(name, longest));
}
