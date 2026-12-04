export type Selection =
  | { kind: "project"; id: number | null }
  | { kind: "machine"; id: number | "new" }
  | { kind: "rucksack" }
  | { kind: "global-notebook" };

export interface WorkspacePlace {
  selection: Selection;
  rememberedProjectId: number | null;
}

export const WORKSPACE_PLACE_STORAGE_KEY = "customcode.workspace.place";

export function defaultPlace(): WorkspacePlace {
  return { selection: { kind: "project", id: null }, rememberedProjectId: null };
}

function parseSelection(value: unknown): Selection | null {
  if (typeof value !== "object" || value == null) return null;
  const kind = (value as { kind?: unknown }).kind;
  const id = (value as { id?: unknown }).id;
  switch (kind) {
    case "project":
      return typeof id === "number" || id === null ? { kind, id } : null;
    case "machine":
      return typeof id === "number" || id === "new" ? { kind, id } : null;
    case "rucksack":
    case "global-notebook":
      return { kind };
    default:
      return null;
  }
}

export function parseWorkspacePlace(raw: string | null): WorkspacePlace {
  if (raw == null) return defaultPlace();
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return defaultPlace();
  }
  if (typeof value !== "object" || value == null) return defaultPlace();
  const selection = parseSelection((value as { selection?: unknown }).selection);
  if (selection == null) return defaultPlace();
  const remembered = (value as { rememberedProjectId?: unknown }).rememberedProjectId;
  if (typeof remembered !== "number" && remembered !== null) return defaultPlace();
  return { selection, rememberedProjectId: remembered };
}

export function loadWorkspacePlace(): WorkspacePlace {
  try {
    return parseWorkspacePlace(sessionStorage.getItem(WORKSPACE_PLACE_STORAGE_KEY));
  } catch {
    return defaultPlace();
  }
}

export function saveWorkspacePlace(place: WorkspacePlace): void {
  try {
    sessionStorage.setItem(WORKSPACE_PLACE_STORAGE_KEY, JSON.stringify(place));
  } catch {}
}
