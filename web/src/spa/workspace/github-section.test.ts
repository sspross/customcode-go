import { describe, expect, it } from "vitest";
import type { RepoGit, RepoGithub, RepoStatus } from "@/api/types";
import {
  branchLabel,
  checksIndicator,
  diffStat,
  githubBlock,
  githubLinks,
  githubView,
  headerBranch,
  vsDefaultLine,
} from "@/workspace/github-section";

function git(overrides: Partial<RepoGit> = {}): RepoGit {
  return {
    is_repo: true,
    branch: "main",
    head: "abc1234",
    uncommitted: { files: 0, additions: 0, deletions: 0, untracked: 0 },
    default_branch: "main",
    vs_default: null,
    remote_url: "https://github.com/o/r.git",
    github_repo: "o/r",
    ...overrides,
  };
}

function github(overrides: Partial<RepoGithub> = {}): RepoGithub {
  return {
    state: "ok",
    error: "",
    repo_url: "https://github.com/o/r",
    pr: null,
    open_prs: 0,
    open_issues: 0,
    ...overrides,
  };
}

function status(overrides: Partial<RepoStatus> = {}): RepoStatus {
  return {
    state: "ok",
    error: "",
    git: git(),
    github: null,
    git_fetched_at: "2026-07-22T10:00:00Z",
    github_fetched_at: null,
    ...overrides,
  };
}

describe("githubView", () => {
  it("is unlinked when the Project has no Machine", () => {
    expect(githubView(undefined, false, false, true)).toEqual({ kind: "unlinked" });
  });

  it("is loading on a live Machine with nothing back yet", () => {
    expect(githubView(undefined, true, true, true)).toEqual({
      kind: "loading",
      polling: true,
    });
  });

  it("carries whether the poll is actually watching into loading", () => {
    expect(githubView(undefined, true, true, false)).toEqual({
      kind: "loading",
      polling: false,
    });
  });

  it("treats a pending reading on a live Machine as loading", () => {
    expect(
      githubView(status({ state: "pending", git: null }), true, true, true),
    ).toEqual({ kind: "loading", polling: true });
  });

  it("is unsupported when the Outpost predates the message", () => {
    expect(
      githubView(status({ state: "unsupported", git: null }), true, true, true),
    ).toEqual({ kind: "unsupported" });
  });

  it("surfaces the real error text on a failed reading", () => {
    expect(
      githubView(
        status({ state: "error", error: "boom", git: null }),
        true,
        true,
        true,
      ),
    ).toEqual({ kind: "error", message: "boom" });
  });

  it("falls back to a generic message when error text is empty", () => {
    expect(
      githubView(status({ state: "error", error: "", git: null }), true, true, true),
    ).toEqual({ kind: "error", message: "repo status failed" });
  });

  it("is offline when disconnected with no cached reading", () => {
    expect(githubView(undefined, true, false, true)).toEqual({ kind: "offline" });
  });

  it("shows a not-a-repo directory as its own quiet state", () => {
    expect(
      githubView(status({ git: git({ is_repo: false }) }), true, true, true),
    ).toEqual({ kind: "not-repo", stale: null });
  });

  it("shows git facts with no github block for a non-GitHub remote", () => {
    const view = githubView(status({ github: null }), true, true, true);
    expect(view.kind).toBe("repo");
    if (view.kind === "repo") {
      expect(view.github).toBeNull();
      expect(view.git.branch).toBe("main");
    }
  });

  it("carries the github block when the remote is GitHub", () => {
    const view = githubView(status({ github: github() }), true, true, true);
    expect(view.kind).toBe("repo");
    if (view.kind === "repo") expect(view.github?.state).toBe("ok");
  });

  it("renders cached facts with a stale stamp when offline (offline-with-cache)", () => {
    const view = githubView(status(), true, false, true);
    expect(view.kind).toBe("repo");
    if (view.kind === "repo") expect(view.stale).toBe("2026-07-22T10:00:00Z");
  });

  it("adds no stale stamp while the Machine is connected", () => {
    const view = githubView(status(), true, true, true);
    if (view.kind === "repo") expect(view.stale).toBeNull();
  });
});

describe("githubBlock", () => {
  it("is none when github is absent (non-GitHub / not asked)", () => {
    expect(githubBlock(null)).toEqual({ kind: "none" });
  });

  it("reads gh_missing", () => {
    expect(githubBlock(github({ state: "gh_missing" }))).toEqual({
      kind: "gh_missing",
    });
  });

  it("reads gh_unauthenticated", () => {
    expect(githubBlock(github({ state: "gh_unauthenticated" }))).toEqual({
      kind: "gh_unauthenticated",
    });
  });

  it("carries the real gh error text", () => {
    expect(githubBlock(github({ state: "error", error: "rate limited" }))).toEqual({
      kind: "error",
      message: "rate limited",
    });
  });

  it("hands the object on when ok", () => {
    const gh = github({ open_prs: 3 });
    expect(githubBlock(gh)).toEqual({ kind: "ok", github: gh });
  });
});

describe("diffStat", () => {
  it("formats files and line counts with a real minus sign", () => {
    expect(diffStat({ files: 3, additions: 120, deletions: 30, untracked: 0 })).toBe(
      "3 files +120 −30",
    );
  });

  it("appends untracked files", () => {
    expect(diffStat({ files: 3, additions: 120, deletions: 30, untracked: 2 })).toBe(
      "3 files +120 −30 · 2 untracked",
    );
  });

  it("shows untracked-only trees without an empty files prefix", () => {
    expect(diffStat({ files: 0, additions: 0, deletions: 0, untracked: 2 })).toBe(
      "2 untracked",
    );
  });

  it("reads a pristine tree as clean, not a row of zeros", () => {
    expect(diffStat({ files: 0, additions: 0, deletions: 0, untracked: 0 })).toBe(
      "clean",
    );
  });

  it("singularises a one-file change", () => {
    expect(diffStat({ files: 1, additions: 5, deletions: 0, untracked: 0 })).toBe(
      "1 file +5 −0",
    );
  });
});

describe("branchLabel", () => {
  it("shows the branch name", () => {
    expect(branchLabel("feat-x", "abc1234")).toBe("feat-x");
  });

  it("marks a detached HEAD with the short sha", () => {
    expect(branchLabel(null, "abc1234")).toBe("abc1234 · detached");
  });

  it("reads an unborn branch as detached rather than empty", () => {
    expect(branchLabel(null, null)).toBe("detached");
  });
});

describe("vsDefaultLine", () => {
  it("prints the diffstat and ahead/behind against the default", () => {
    expect(
      vsDefaultLine(
        git({
          default_branch: "main",
          vs_default: { files: 4, additions: 120, deletions: 30, ahead: 2, behind: 1 },
        }),
      ),
    ).toBe("vs main: 4 files +120 −30 · ↑2 ↓1");
  });

  it("is null when there is no vs-default reading (hide the row)", () => {
    expect(vsDefaultLine(git({ vs_default: null }))).toBeNull();
  });

  it("falls back to 'default' when the default branch name is unknown", () => {
    expect(
      vsDefaultLine(
        git({
          default_branch: null,
          vs_default: { files: 0, additions: 0, deletions: 0, ahead: 0, behind: 0 },
        }),
      ),
    ).toBe("vs default: 0 files +0 −0 · ↑0 ↓0");
  });
});

describe("checksIndicator", () => {
  it("maps pass / fail / pending to a glyph, word, and tone", () => {
    expect(checksIndicator("pass")).toEqual({
      glyph: "✓",
      word: "checks pass",
      tone: "ok",
    });
    expect(checksIndicator("fail")).toEqual({
      glyph: "✗",
      word: "checks failing",
      tone: "attention",
    });
    expect(checksIndicator("pending")).toEqual({
      glyph: "◷",
      word: "checks running",
      tone: "dim",
    });
  });

  it("is null when there are no checks (draw nothing)", () => {
    expect(checksIndicator(null)).toBeNull();
    expect(checksIndicator(undefined)).toBeNull();
  });
});

describe("githubLinks", () => {
  it("builds the repo, pulls, and issues URLs from the slug", () => {
    expect(githubLinks("owner/repo")).toEqual({
      repo: "https://github.com/owner/repo",
      pulls: "https://github.com/owner/repo/pulls",
      issues: "https://github.com/owner/repo/issues",
    });
  });
});

describe("headerBranch", () => {
  it("names the branch for a repo reading", () => {
    expect(headerBranch(status())).toBe("main");
  });

  it("uses the detached label when HEAD is detached", () => {
    expect(headerBranch(status({ git: git({ branch: null, head: "abc1234" }) }))).toBe(
      "abc1234 · detached",
    );
  });

  it("is null before a reading lands", () => {
    expect(headerBranch(undefined)).toBeNull();
  });

  it("is null for a non-repo directory", () => {
    expect(headerBranch(status({ git: git({ is_repo: false }) }))).toBeNull();
  });
});
