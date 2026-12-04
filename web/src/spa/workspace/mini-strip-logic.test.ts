import { describe, expect, it } from "vitest";
import type { components } from "@/api/schema";
import type { RepoGit, RepoGithub, RepoPr, RepoStatus, Telemetry } from "@/api/types";
import { checksIndicator, headerBranch } from "@/workspace/github-section";
import { contextReading } from "@/workspace/meter-logic";
import { type MiniDescriptor, miniStrip } from "@/workspace/mini-strip-logic";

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

function pr(overrides: Partial<RepoPr> = {}): RepoPr {
  return {
    number: 156,
    title: "Inspector mini strip",
    state: "OPEN",
    url: "https://github.com/o/r/pull/156",
    checks: "pass",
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
    git_fetched_at: "2026-08-08T10:00:00Z",
    github_fetched_at: null,
    ...overrides,
  };
}

type ContextUsage = components["schemas"]["ContextUsageIn"];

function context(overrides: Partial<ContextUsage> = {}): ContextUsage {
  return { used_percentage: 8, total_input_tokens: 85_000, ...overrides };
}

function telemetry(overrides: Partial<Telemetry> = {}): Telemetry {
  return {
    model: "claude-opus-5",
    effort: null,
    context: context(),
    rate_limits: null,
    config_hash: null,
    last_seen_at: "2026-08-08T10:00:00Z",
    ...overrides,
  };
}

function kinds(minis: MiniDescriptor[]): string[] {
  return minis.map((mini) => mini.kind);
}

describe("miniStrip", () => {
  it("is empty in a full-width view, however rich the data behind it", () => {
    expect(
      miniStrip({
        projectSelected: false,
        repoStatus: status({ github: github({ pr: pr() }) }),
        telemetry: telemetry(),
      }),
    ).toEqual([]);
  });

  it("is empty when no Project is selected", () => {
    expect(
      miniStrip({ projectSelected: false, repoStatus: null, telemetry: telemetry() }),
    ).toEqual([]);
  });

  it("shows no git mini for a directory that is not a repo", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ git: git({ is_repo: false }) }),
          telemetry: null,
        }),
      ),
    ).toEqual([]);
  });

  it("shows no git mini while the reading is still pending", () => {
    expect(
      miniStrip({
        projectSelected: true,
        repoStatus: status({ state: "pending", git: null }),
        telemetry: null,
      }),
    ).toEqual([]);
  });

  it("shows no git mini when the reading failed", () => {
    expect(
      miniStrip({
        projectSelected: true,
        repoStatus: status({ state: "error", error: "boom", git: null }),
        telemetry: null,
      }),
    ).toEqual([]);
  });

  it("shows no git mini when the reading is unsupported", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ state: "unsupported", git: null }),
          telemetry: null,
        }),
      ),
    ).toEqual([]);
  });

  it("shows no github mini when the repo has no GitHub tier at all", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ github: null }),
          telemetry: null,
        }),
      ),
    ).toEqual(["git"]);
  });

  it("shows no github mini when the branch has no PR", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ github: github({ pr: null }) }),
          telemetry: null,
        }),
      ),
    ).toEqual(["git"]);
  });

  it("shows no github mini when the GitHub tier is degraded, PR or no PR", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({
            github: github({ state: "error", error: "rate limited", pr: pr() }),
          }),
          telemetry: null,
        }),
      ),
    ).toEqual(["git"]);
  });

  it("draws a Terminal running `pi` exactly like one running no agent", () => {
    const strip = miniStrip({
      projectSelected: true,
      repoStatus: status(),
      telemetry: null,
    });
    expect(strip).toEqual([{ kind: "git", branch: "main" }]);
    expect(contextReading(null, null)).toBeNull();
  });

  it("shows no claude mini for a report carrying neither a model nor a context", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status(),
          telemetry: telemetry({ model: null, context: null }),
        }),
      ),
    ).toEqual(["git"]);
  });

  it("shows no claude mini when the context carries neither number", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status(),
          telemetry: telemetry({
            model: null,
            context: context({ used_percentage: null, total_input_tokens: null }),
          }),
        }),
      ),
    ).toEqual(["git"]);
  });

  it("is empty when a Project is selected but nothing is known about it yet", () => {
    expect(
      miniStrip({ projectSelected: true, repoStatus: null, telemetry: null }),
    ).toEqual([]);
  });

  it("lists git, github, and claude in the Inspector's own section order", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ github: github({ pr: pr() }) }),
          telemetry: telemetry(),
        }),
      ),
    ).toEqual(["git", "github", "claude"]);
  });

  it("shows the git mini alone for a plain repo with no PR and no report", () => {
    expect(
      kinds(
        miniStrip({ projectSelected: true, repoStatus: status(), telemetry: null }),
      ),
    ).toEqual(["git"]);
  });

  it("shows git and github when the branch has a PR but nothing reports", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ github: github({ pr: pr() }) }),
          telemetry: null,
        }),
      ),
    ).toEqual(["git", "github"]);
  });

  it("shows git and claude when a reporting Terminal sits on a PR-less branch", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status(),
          telemetry: telemetry(),
        }),
      ),
    ).toEqual(["git", "claude"]);
  });

  it("shows the claude mini alone for a non-repo Project with a live report", () => {
    expect(
      kinds(
        miniStrip({
          projectSelected: true,
          repoStatus: status({ git: git({ is_repo: false }) }),
          telemetry: telemetry(),
        }),
      ),
    ).toEqual(["claude"]);
  });

  it("carries the branch exactly as the Inspector's own header names it", () => {
    const repoStatus: RepoStatus = status({
      git: git({ branch: null, head: "abc1234" }),
    });
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus,
      telemetry: null,
    });
    expect(minis[0]).toEqual({ kind: "git", branch: headerBranch(repoStatus) });
  });

  it("carries the PR number and its checks indicator", () => {
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: status({
        github: github({ pr: pr({ number: 42, checks: "fail" }) }),
      }),
      telemetry: null,
    });
    expect(minis[1]).toEqual({
      kind: "github",
      prNumber: 42,
      checks: checksIndicator("fail"),
    });
  });

  it("still shows a PR with no checks, carrying just its number", () => {
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: status({ github: github({ pr: pr({ number: 7, checks: null }) }) }),
      telemetry: null,
    });
    expect(minis[1]).toEqual({ kind: "github", prNumber: 7, checks: null });
  });

  it("carries the model and the context reading together", () => {
    const report: Telemetry = telemetry({ model: "claude-opus-5[1m]" });
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: null,
      telemetry: report,
    });
    expect(minis[0]).toEqual({
      kind: "claude",
      model: "claude-opus-5[1m]",
      effort: report.effort ?? null,
      context: contextReading(report.model, report.context),
    });
  });

  it("carries a model whose context is not readable yet", () => {
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: null,
      telemetry: telemetry({ model: "claude-opus-5", context: null }),
    });
    expect(minis[0]).toMatchObject({
      kind: "claude",
      model: "claude-opus-5",
      context: null,
    });
  });

  it("carries a context reading that arrived without a model", () => {
    const report: Telemetry = telemetry({ model: null });
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: null,
      telemetry: report,
    });
    expect(minis[0]).toEqual({
      kind: "claude",
      model: null,
      effort: report.effort ?? null,
      context: contextReading(null, report.context),
    });
  });

  it("carries the reported effort beside the model", () => {
    const minis: MiniDescriptor[] = miniStrip({
      projectSelected: true,
      repoStatus: null,
      telemetry: telemetry({ model: "claude-fable-5-2", effort: "high" }),
    });
    expect(minis[0]).toMatchObject({ model: "claude-fable-5-2", effort: "high" });
  });
});
