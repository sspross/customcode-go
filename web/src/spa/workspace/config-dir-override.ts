import type { ConfigDirFile, ConfigDirOverride } from "@/api/types";
import {
  type HarnessSection,
  SHARED_SECTION,
  SKILLS_DIR,
} from "@/workspace/config-section";

export function skillDirectoryOf(path: string): string | null {
  const segments = path.split("/");
  if (segments.length < 3 || segments[0] !== SKILLS_DIR) return null;
  return `${SKILLS_DIR}/${segments[1]}`;
}

export function isSkillDirectory(path: string): boolean {
  const segments = path.split("/");
  return segments.length === 2 && segments[0] === SKILLS_DIR && segments[1] !== "";
}

export function ancestorDirectories(path: string): string[] {
  const segments = path.split("/").filter((segment) => segment !== "");
  const directories: string[] = [];
  for (let depth = 1; depth < segments.length; depth += 1) {
    directories.push(segments.slice(0, depth).join("/"));
  }
  return directories;
}

export function overrideMarkerPaths(
  files: readonly ConfigDirFile[],
  harness: HarnessSection,
): ReadonlySet<string> {
  const sharedPaths = new Set<string>();
  const sharedSkills = new Set<string>();
  for (const file of files) {
    if (file.section !== SHARED_SECTION) continue;
    sharedPaths.add(file.path);
    const directory = skillDirectoryOf(file.path);
    if (directory !== null) sharedSkills.add(directory);
  }

  const marks = new Set<string>();
  for (const file of files) {
    if (file.section !== harness) continue;
    const directory = skillDirectoryOf(file.path);
    if (directory !== null) {
      if (sharedSkills.has(directory)) marks.add(directory);
    } else if (sharedPaths.has(file.path)) {
      marks.add(file.path);
    }
  }
  return marks;
}

export type OverrideUnit = NonNullable<ConfigDirOverride["unit"]>;

export function overrideOffersByRow(
  files: readonly ConfigDirFile[],
): ReadonlyMap<string, ConfigDirOverride> {
  const offers = new Map<string, ConfigDirOverride>();
  for (const file of files) {
    const offer = file.override;
    if (offer.path === null) continue;
    offers.set(offer.path, offer);
  }
  return offers;
}

export function overrideFileCount(
  files: readonly ConfigDirFile[],
  path: string,
  unit: OverrideUnit,
): number {
  if (unit === "file") return 1;
  const prefix = `${path}/`;
  return files.filter(
    (file) => file.section === SHARED_SECTION && file.path.startsWith(prefix),
  ).length;
}
