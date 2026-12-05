import type { ConfigDirFile } from "@/api/types";

export type ConfigSection = ConfigDirFile["section"];

export const SHARED_SECTION = "shared" satisfies ConfigSection;

export type HarnessSection = Exclude<ConfigSection, typeof SHARED_SECTION>;

export const SECTION_LABEL: Record<ConfigSection, string> = {
  shared: "shared",
  claude: "claude only",
  pi: "pi only",
  opencode: "opencode only",
  codex: "codex only",
  antigravity: "antigravity only",
};

export const SECTION_TITLE: Record<ConfigSection, string> = {
  shared: "Shared: every Harness carries these files.",
  claude: "Claude Code only: no other Harness carries these files.",
  pi: "Pi only: no other Harness carries these files.",
  opencode: "opencode only: no other Harness carries these files.",
  codex: "Codex only: no other Harness carries these files.",
  antigravity: "Antigravity only: no other Harness carries these files.",
};

export const CONFIG_SECTIONS: readonly ConfigSection[] = Object.keys(
  SECTION_LABEL,
) as ConfigSection[];

export const SKILLS_DIR = "skills";

export function isHarnessSection(section: ConfigSection): section is HarnessSection {
  return section !== SHARED_SECTION;
}

export const HARNESS_SECTIONS: readonly HarnessSection[] =
  CONFIG_SECTIONS.filter(isHarnessSection);

export const HARNESS_LABEL: Record<HarnessSection, string> = {
  claude: "claude code",
  pi: "pi",
  opencode: "opencode",
  codex: "codex",
  antigravity: "antigravity",
};

export const HARNESS_CLI: Record<HarnessSection, string> = {
  claude: "claude",
  pi: "pi",
  opencode: "opencode",
  codex: "codex",
  antigravity: "agy",
};

export const SECTION_ACCENT_TEXT: Record<ConfigSection, string> = {
  shared: "text-working",
  claude: "text-attention",
  pi: "text-attention",
  opencode: "text-attention",
  codex: "text-attention",
  antigravity: "text-attention",
};

export const SECTION_ACCENT_BG: Record<ConfigSection, string> = {
  shared: "bg-working",
  claude: "bg-attention",
  pi: "bg-attention",
  opencode: "bg-attention",
  codex: "bg-attention",
  antigravity: "bg-attention",
};

export const SECTION_ACCENT_BORDER: Record<ConfigSection, string> = {
  shared: "border-working",
  claude: "border-attention",
  pi: "border-attention",
  opencode: "border-attention",
  codex: "border-attention",
  antigravity: "border-attention",
};

export interface ConfigEntry {
  section: ConfigSection;
  path: string;
}

export function entryKey(entry: ConfigEntry): string {
  return `${entry.section}:${entry.path}`;
}

export function isUnderKey(candidate: string, key: string): boolean {
  return candidate === key || candidate.startsWith(`${key}/`);
}
