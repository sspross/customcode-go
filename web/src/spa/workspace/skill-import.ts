import type { SkillSource } from "@/api/types";

const REPO_PART = /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/;

export function ownerRepoError(text: string): string | null {
  const value = text.trim();
  if (value === "") return "Type a repository as owner/repo.";
  if (/^[a-z]+:\/\//i.test(value) || value.includes("@")) {
    return "Give owner/repo, not a URL.";
  }
  const [owner, repo, ...rest] = value.split("/");
  if (rest.length > 0) return "Give exactly owner/repo.";
  if (!REPO_PART.test(owner ?? "") || !REPO_PART.test(repo ?? "")) {
    return "Give owner/repo, for example mattpocock/skills.";
  }
  return null;
}

export function togglePicked(picked: readonly string[], name: string): string[] {
  return picked.includes(name)
    ? picked.filter((pick) => pick !== name)
    : [...picked, name];
}

export interface PickableSkill {
  name: string;
  unavailable_reason: string | null;
}

export function isPickable(skill: PickableSkill): boolean {
  return skill.unavailable_reason === null;
}

export function pickableNames(skills: readonly PickableSkill[]): string[] {
  return skills.filter(isPickable).map((skill) => skill.name);
}

export function goneUpstream(
  picked: readonly string[],
  skills: readonly PickableSkill[],
): string[] {
  const offered = new Set(skills.map((skill) => skill.name));
  return picked.filter((name) => !offered.has(name));
}

export function canImport(
  ownerRepo: string,
  picked: readonly string[],
  skills: readonly PickableSkill[],
): boolean {
  if (ownerRepoError(ownerRepo) !== null || picked.length === 0) return false;
  const pickable = new Set(pickableNames(skills));
  return picked.every((name) => pickable.has(name));
}

export function sourceForRepo(
  sources: readonly SkillSource[],
  text: string,
): SkillSource | null {
  const ownerRepo = text.trim();
  if (ownerRepo === "") return null;
  return sources.find((source) => source.owner_repo === ownerRepo) ?? null;
}
