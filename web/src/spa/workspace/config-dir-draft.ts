import { isUnderKey } from "@/workspace/config-section";

export type DraftMap = ReadonlyMap<string, string>;

export const NO_DRAFTS: DraftMap = new Map<string, string>();

export function putDraft(
  drafts: DraftMap,
  key: string,
  text: string,
  stored: string,
): DraftMap {
  if (text === stored) return dropDraft(drafts, key);
  if (drafts.get(key) === text) return drafts;
  const next = new Map(drafts);
  next.set(key, text);
  return next;
}

export function takeDraft(drafts: DraftMap, key: string | null): string | undefined {
  if (key == null) return undefined;
  return drafts.get(key);
}

export function dropDraft(drafts: DraftMap, key: string | null): DraftMap {
  if (key == null || !drafts.has(key)) return drafts;
  const next = new Map(drafts);
  next.delete(key);
  return next;
}

export function dropDraftsUnder(drafts: DraftMap, key: string): DraftMap {
  const doomed = [...drafts.keys()].filter((candidate) => isUnderKey(candidate, key));
  if (doomed.length === 0) return drafts;
  const next = new Map(drafts);
  for (const candidate of doomed) next.delete(candidate);
  return next;
}

export function dirtyKeys(drafts: DraftMap): ReadonlySet<string> {
  return new Set(drafts.keys());
}

export function isDirty(drafts: DraftMap, key: string | null): boolean {
  return key != null && drafts.has(key);
}
