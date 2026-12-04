import type { ConfigDirFile, MachineLocalPaths } from "@/api/types";
import {
  type ConfigSection,
  SECTION_LABEL,
  SKILLS_DIR,
} from "@/workspace/config-section";

export type NewFileMode = "file" | "folder";

const PATH_MAX_LENGTH = 500;

const FORBIDDEN_SEGMENTS = new Set(["", ".", ".."]);

const EXCLUDED_DIR_NAME = "__pycache__";

export function newFilePathError(
  path: string,
  machineLocal: MachineLocalPaths,
): string | null {
  const trimmed = path.trim();
  if (trimmed === "") return "Give the file a path.";
  if (trimmed.startsWith("/"))
    return "Paths are relative to the Config Dir's root — drop the leading “/”.";
  if (trimmed.includes("\\")) return "Paths are separated by “/”, not backslashes.";
  const segments = trimmed.split("/");
  if (segments.some((segment) => segment === ".."))
    return "“..” cannot appear in a path — a file can only be created inside the Config Dir.";
  if (segments.some((segment) => FORBIDDEN_SEGMENTS.has(segment)))
    return "Every part of the path has to be a name — no empty, “.” or “..” segments.";
  if (trimmed.length > PATH_MAX_LENGTH)
    return `That path is longer than ${PATH_MAX_LENGTH} characters.`;
  if (segments.includes(EXCLUDED_DIR_NAME) || trimmed.endsWith(".pyc"))
    return "Bytecode is never carried onto a Machine, so it cannot be stored here.";
  const excludedDirectory = machineLocal.directory_prefixes.find(
    (prefix) => trimmed.startsWith(prefix) || trimmed === prefix.slice(0, -1),
  );
  if (excludedDirectory !== undefined)
    return `${excludedDirectory} is a Harness's own store on each Machine, so nothing there is carried.`;
  if (machineLocal.root_filenames.includes(segments[0]))
    return `${segments[0]} at the Config Dir's root is Machine-local: each Machine keeps its own, so it is never carried.`;
  const filename = segments[segments.length - 1];
  if (machineLocal.filenames.includes(filename))
    return `${filename} is Machine-local: each Machine keeps its own, so it is never carried.`;
  const excludedSuffix = machineLocal.filename_suffixes.find((suffix) =>
    segments.some((segment) => segment.endsWith(suffix)),
  );
  if (excludedSuffix !== undefined)
    return `*${excludedSuffix} is a Harness's own database on each Machine, so it is never carried.`;
  return null;
}

export function newSkillNameError(name: string): string | null {
  const trimmed = name.trim();
  if (trimmed === "") return "Give the skill a name.";
  if (!/^[a-z0-9][a-z0-9-]*$/.test(trimmed))
    return "A skill name is lowercase letters, digits and hyphens — it becomes the “/” command.";
  return null;
}

export function skillNameOfFolder(folder: string): string | null {
  const segments = folder
    .trim()
    .split("/")
    .filter((segment) => segment !== "");
  if (segments.length !== 2 || segments[0] !== SKILLS_DIR) return null;
  return segments[1];
}

export function folderFirstFilePath(folder: string, firstFile: string): string {
  const trimmed = folder.trim().replace(/\/+$/, "");
  const skill = skillNameOfFolder(trimmed);
  return `${trimmed}/${skill !== null ? "SKILL.md" : firstFile.trim()}`;
}

export function folderFirstFileError(firstFile: string): string | null {
  const trimmed = firstFile.trim();
  if (trimmed === "") return "Give the folder's first file a name.";
  if (trimmed.includes("/"))
    return "Just the file's name — the folder above is the other field.";
  if (FORBIDDEN_SEGMENTS.has(trimmed))
    return "The name has to be a real name — not “.” or “..”.";
  return null;
}

export function skillCommand(name: string): string {
  return `/${name.trim()}`;
}

export function newSkillTemplate(name: string, description: string): string {
  const trimmedName = name.trim();
  const trimmedDescription =
    description.trim() || `Use when the user asks about ${trimmedName}.`;
  return [
    "---",
    `name: ${trimmedName}`,
    `description: ${trimmedDescription}`,
    "---",
    "",
    `# ${trimmedName}`,
    "",
    "Write the skill here.",
    "",
  ].join("\n");
}

export interface CreateDraft {
  mode: NewFileMode;
  name: string;
  firstFile: string;
}

export interface CreateVerdict {
  path: string;
  skillName: string | null;
  asksFirstFile: boolean;
  problem: string | null;
  firstFileProblem: boolean;
  ready: boolean;
}

export function createVerdict(
  draft: CreateDraft,
  section: ConfigSection,
  files: readonly ConfigDirFile[],
  machineLocal: MachineLocalPaths,
): CreateVerdict {
  const isFolder = draft.mode === "folder";
  const skillName = isFolder ? skillNameOfFolder(draft.name) : null;
  const asksFirstFile = isFolder && skillName === null;
  const path = isFolder
    ? folderFirstFilePath(draft.name, draft.firstFile)
    : draft.name.trim();
  const firstFileEmpty = asksFirstFile && draft.firstFile.trim() === "";

  const fieldProblem =
    asksFirstFile && !firstFileEmpty ? folderFirstFileError(draft.firstFile) : null;
  const skillProblem = skillName === null ? null : newSkillNameError(skillName);
  const pathProblem = firstFileEmpty
    ? null
    : (skillProblem ?? newFilePathError(path, machineLocal));
  const taken = !firstFileEmpty && pathIsTaken(path, section, files);
  const problem =
    draft.name.trim() === ""
      ? null
      : (pathProblem ??
        fieldProblem ??
        (taken
          ? `${path} is already in ${SECTION_LABEL[section]}. Open it from the tree to edit it.`
          : null));

  return {
    path,
    skillName,
    asksFirstFile,
    problem,
    firstFileProblem: problem !== null && problem === fieldProblem,
    ready:
      draft.name.trim() !== "" &&
      !firstFileEmpty &&
      pathProblem === null &&
      fieldProblem === null &&
      !taken,
  };
}

export function pathIsTaken(
  path: string,
  section: ConfigSection,
  files: readonly ConfigDirFile[],
): boolean {
  const trimmed = path.trim();
  return files.some((file) => file.section === section && file.path === trimmed);
}
