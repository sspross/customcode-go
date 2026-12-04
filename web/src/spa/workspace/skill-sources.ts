import type { ConfigDirFile, SkillSource, SkillUpdateResult } from "@/api/types";

export function importedDirectories(
  sources: readonly SkillSource[],
): ReadonlySet<string> {
  return new Set(importedSkillRepos(sources).keys());
}

export function importedSkillRepos(
  sources: readonly SkillSource[],
): ReadonlyMap<string, string> {
  const imported = new Map<string, string>();
  for (const source of sources) {
    for (const skill of source.skills) {
      if (skill.state === "present") imported.set(skill.directory, source.owner_repo);
    }
  }
  return imported;
}

function coveringDirectory(path: string, directories: Iterable<string>): string | null {
  for (const directory of directories) {
    if (path === directory || path.startsWith(`${directory}/`)) return directory;
  }
  return null;
}

export function importedRepoFor(
  path: string,
  repos: ReadonlyMap<string, string>,
): string | null {
  const directory = coveringDirectory(path, repos.keys());
  return directory === null ? null : (repos.get(directory) ?? null);
}

export function shortSha(sha: string): string {
  return sha.slice(0, 7);
}

export function sourceUrl(source: SkillSource): string {
  return `https://github.com/${source.owner_repo}`;
}

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;
const MONTH_MS = 30 * DAY_MS;
const YEAR_MS = 365 * DAY_MS;

const RELATIVE_STEPS: readonly (readonly [number, string])[] = [
  [YEAR_MS, "year"],
  [MONTH_MS, "month"],
  [DAY_MS, "day"],
  [HOUR_MS, "hour"],
  [MINUTE_MS, "minute"],
];

export function relativeTime(iso: string, now: Date): string | null {
  const then = Date.parse(iso);
  if (Number.isNaN(then)) return null;
  const elapsedMs = now.getTime() - then;
  for (const [unitMs, unit] of RELATIVE_STEPS) {
    const count = Math.floor(elapsedMs / unitMs);
    if (count >= 1) return `${count} ${unit}${count === 1 ? "" : "s"} ago`;
  }
  return "just now";
}

export interface SourceFact {
  text: string;
  title?: string;
}

export interface SourceFacts {
  fields: readonly SourceFact[];
}

export function sourceFacts(source: SkillSource, now: Date): SourceFacts {
  const fields: SourceFact[] = [];

  if (source.tracked_ref) fields.push({ text: `tracking ${source.tracked_ref}` });
  if (source.imported_sha) {
    fields.push({ text: shortSha(source.imported_sha), title: source.imported_sha });
  }
  const imported = relativeTime(source.imported_at, now);
  if (imported) fields.push({ text: `imported ${imported}` });

  return { fields };
}

export function currentPicks(source: SkillSource): string[] {
  return source.skills.map((skill) => skill.name);
}

export function updateSummary(result: SkillUpdateResult): string {
  const moved: string[] = [];
  if (result.files_updated > 0) moved.push(`${result.files_updated} updated`);
  if (result.files_added > 0) moved.push(`${result.files_added} added`);
  if (result.files_removed > 0) moved.push(`${result.files_removed} removed`);
  const parts: string[] = [
    moved.length > 0 ? `${moved.join(", ")}.` : "Nothing to update.",
  ];
  if (result.skills_added.length > 0) {
    parts.push(`Added ${result.skills_added.join(", ")}.`);
  }
  if (result.skills_unticked.length > 0) {
    parts.push(`Removed ${result.skills_unticked.join(", ")}.`);
  }
  if (result.skills_removed.length > 0) {
    parts.push(`Upstream dropped ${result.skills_removed.join(", ")}.`);
  }
  return parts.join(" ");
}

export interface RemovalFacts {
  going: readonly string[];
  goingDirectories: readonly string[];
  fileCount: number;
  skillCount: number;
}

export function removalFacts(
  source: SkillSource,
  files: readonly ConfigDirFile[],
): RemovalFacts {
  const going: string[] = [];
  const goingDirectories: string[] = [];
  for (const skill of source.skills) {
    if (skill.state === "present") {
      going.push(skill.name);
      goingDirectories.push(skill.directory);
    }
  }

  const underGoing = files.filter((file) =>
    goingDirectories.some((directory) => file.path.startsWith(`${directory}/`)),
  );

  return {
    going,
    goingDirectories,
    fileCount: underGoing.length,
    skillCount: going.length,
  };
}

export function removalSummary(source: SkillSource, facts: RemovalFacts): string {
  const went: string[] = [];
  if (facts.going.length > 0) {
    went.push(`${facts.going.length} ${facts.going.length === 1 ? "skill" : "skills"}`);
  }
  if (facts.fileCount > 0) {
    went.push(`${facts.fileCount} ${facts.fileCount === 1 ? "file" : "files"}`);
  }
  if (went.length === 0) {
    return `Removed ${source.owner_repo} — it owned nothing, so nothing the Machines carry changed.`;
  }
  return `Removed ${source.owner_repo} — ${went.join(", ")}.`;
}
