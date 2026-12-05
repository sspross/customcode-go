import type { RepoGit, RepoGithub, RepoStatus, RepoUncommitted } from "@/api/types";

const MINUS_SIGN_U2212 = "−";

export type GithubView =
  | { kind: "unlinked" }
  | { kind: "loading"; polling: boolean }
  | { kind: "unsupported" }
  | { kind: "error"; message: string }
  | { kind: "offline" }
  | { kind: "not-repo"; stale: string | null }
  | { kind: "repo"; git: RepoGit; github: RepoGithub | null; stale: string | null };

export function githubView(
  status: RepoStatus | undefined,
  linked: boolean,
  connected: boolean,
  watching: boolean,
): GithubView {
  if (!linked) return { kind: "unlinked" };
  if (status?.state === "unsupported") return { kind: "unsupported" };
  if (status?.state === "error") {
    return { kind: "error", message: status.error || "repo status failed" };
  }
  if (status?.state === "ok" && status.git) {
    const stale = connected ? null : (status.git_fetched_at ?? null);
    if (!status.git.is_repo) return { kind: "not-repo", stale };
    return { kind: "repo", git: status.git, github: status.github ?? null, stale };
  }
  if (!connected) return { kind: "offline" };
  return { kind: "loading", polling: watching };
}

export type GithubBlock =
  | { kind: "none" }
  | { kind: "gh_missing" }
  | { kind: "gh_unauthenticated" }
  | { kind: "error"; message: string }
  | { kind: "ok"; github: RepoGithub };

export function githubBlock(github: RepoGithub | null | undefined): GithubBlock {
  if (!github) return { kind: "none" };
  switch (github.state) {
    case "gh_missing":
      return { kind: "gh_missing" };
    case "gh_unauthenticated":
      return { kind: "gh_unauthenticated" };
    case "error":
      return { kind: "error", message: github.error || "gh failed" };
    default:
      return { kind: "ok", github };
  }
}

export function diffStat(u: RepoUncommitted): string {
  const parts: string[] = [];
  if (u.files > 0 || u.additions > 0 || u.deletions > 0) {
    const noun = u.files === 1 ? "file" : "files";
    parts.push(`${u.files} ${noun} +${u.additions} ${MINUS_SIGN_U2212}${u.deletions}`);
  }
  if (u.untracked > 0) parts.push(`${u.untracked} untracked`);
  return parts.length > 0 ? parts.join(" · ") : "clean";
}

export function branchLabel(
  branch: string | null | undefined,
  head: string | null | undefined,
): string {
  if (branch) return branch;
  if (head) return `${head} · detached`;
  return "detached";
}

export function vsDefaultLine(git: RepoGit): string | null {
  const vs = git.vs_default;
  if (!vs) return null;
  const base = git.default_branch ?? "default";
  const stat = `${vs.files} ${vs.files === 1 ? "file" : "files"} +${vs.additions} ${MINUS_SIGN_U2212}${vs.deletions}`;
  return `vs ${base}: ${stat} · ↑${vs.ahead} ↓${vs.behind}`;
}

export type ChecksTone = "ok" | "attention" | "dim";

export interface ChecksIndicator {
  glyph: string;
  word: string;
  tone: ChecksTone;
}

export function checksIndicator(
  checks: string | null | undefined,
): ChecksIndicator | null {
  switch (checks) {
    case "pass":
      return { glyph: "✓", word: "checks pass", tone: "ok" };
    case "fail":
      return { glyph: "✗", word: "checks failing", tone: "attention" };
    case "pending":
      return { glyph: "◷", word: "checks running", tone: "dim" };
    default:
      return null;
  }
}

export interface GithubLinks {
  repo: string;
  pulls: string;
  issues: string;
}

export function githubLinks(githubRepo: string): GithubLinks {
  const base = `https://github.com/${githubRepo}`;
  return { repo: base, pulls: `${base}/pulls`, issues: `${base}/issues` };
}

export function headerBranch(status: RepoStatus | undefined): string | null {
  const git = status?.state === "ok" ? status.git : null;
  if (!git?.is_repo) return null;
  return branchLabel(git.branch, git.head);
}
