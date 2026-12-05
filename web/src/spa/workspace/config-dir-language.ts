export type LanguageName = "markdown" | "json" | "python" | "plain text";

const BY_EXTENSION: Record<string, LanguageName> = {
  md: "markdown",
  markdown: "markdown",
  json: "json",
  py: "python",
};

export function languageForPath(path: string | null): LanguageName {
  if (path == null) return "plain text";
  const name = path.slice(path.lastIndexOf("/") + 1);
  const dot = name.lastIndexOf(".");
  if (dot <= 0) return "plain text";
  return BY_EXTENSION[name.slice(dot + 1).toLowerCase()] ?? "plain text";
}

export function wrapsLines(language: LanguageName, force = false): boolean {
  return force || language === "markdown";
}
