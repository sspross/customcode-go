// @vitest-environment jsdom

import { cleanup, render, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { RepoStatus, Telemetry } from "@/api/types";
import { MiniStrip } from "@/workspace/mini-strip";

const ON_MAIN: RepoStatus = {
  state: "ok",
  error: "",
  git: { is_repo: true, branch: "main" },
  github: null,
};

const ON_PR_BRANCH: RepoStatus = {
  state: "ok",
  error: "",
  git: { is_repo: true, branch: "fix-strip" },
  github: {
    state: "ok",
    error: "",
    repo_url: "https://github.com/sspross/customcode",
    pr: {
      number: 42,
      title: "Fix the strip",
      state: "OPEN",
      url: "https://github.com/sspross/customcode/pull/42",
      checks: "pass",
    },
  },
};

const REPORTING: Telemetry = {
  model: "claude-fable-5",
  effort: null,
  context: { total_input_tokens: 20_000, used_percentage: 10 },
  rate_limits: null,
  last_seen_at: "2026-08-12T00:00:00Z",
};

afterEach(cleanup);

describe("MiniStrip dividers", () => {
  it("stands one divider between two adjacent minis", () => {
    const { getAllByTestId, getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={ON_MAIN} telemetry={REPORTING} />,
    );

    const dividers = getAllByTestId("mini-divider");
    expect(dividers).toHaveLength(1);

    const git = getByTestId("mini-git");
    const claude = getByTestId("mini-claude");
    expect(
      git.compareDocumentPosition(dividers[0]) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      dividers[0].compareDocumentPosition(claude) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("stands a divider between every adjacent pair of three minis", () => {
    const { getAllByTestId } = render(
      <MiniStrip
        projectSelected={true}
        repoStatus={ON_PR_BRANCH}
        telemetry={REPORTING}
      />,
    );

    expect(getAllByTestId("mini-git")).toHaveLength(1);
    expect(getAllByTestId("mini-github")).toHaveLength(1);
    expect(getAllByTestId("mini-claude")).toHaveLength(1);
    expect(getAllByTestId("mini-divider")).toHaveLength(2);
  });

  it("draws no divider beside a lone mini", () => {
    const { queryAllByTestId, getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    getByTestId("mini-claude");
    expect(queryAllByTestId("mini-divider")).toHaveLength(0);
  });
});

describe("MiniStrip claude mini", () => {
  it("names the model by its full id and states the effort", () => {
    const { getByTestId } = render(
      <MiniStrip
        projectSelected={true}
        repoStatus={null}
        telemetry={{ ...REPORTING, model: "claude-fable-5-2[1m]", effort: "high" }}
      />,
    );

    const claude = within(getByTestId("mini-claude"));
    expect(claude.getByTestId("model-badge").textContent).toBe("claude-fable-5-2[1m]");
    expect(claude.getByTestId("mini-effort").textContent).toBe("high");
  });

  it("states no effort when none was reported", () => {
    const { getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    expect(within(getByTestId("mini-claude")).queryByTestId("mini-effort")).toBeNull();
  });

  it("reads as one line: badge and counts, no context label row", () => {
    const { getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    const claude = within(getByTestId("mini-claude"));
    claude.getByText("claude-fable-5");
    claude.getByTestId("context-bar-inline");
    claude.getByText(/^20k \/ \d+[kM] · 10%$/);
    expect(claude.queryByText(/context/i)).toBeNull();
  });
});

describe("MiniStrip claude mini under a narrow strip", () => {
  it("sizes the claude mini from its content, so min-w-0 truncates the model id instead of collapsing the mini or pushing the counts off screen", () => {
    const { getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    const classes = getByTestId("mini-claude").className.split(" ");
    expect(classes).toContain("flex-auto");
    expect(classes).not.toContain("flex-1");
    expect(classes).toContain("min-w-0");
  });

  it("floors the bar's own wrapper at 72px, because the counts beside it never shrink", () => {
    const { getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    const row = getByTestId("context-bar-inline");
    expect(row.className.split(" ")).not.toContain("min-w-[72px]");
    expect(row.firstElementChild?.className.split(" ")).toContain("min-w-[72px]");
  });

  it("keeps the counts on one line, because a wrappable label lets the strip squeeze them past its edge", () => {
    const { getByTestId } = render(
      <MiniStrip projectSelected={true} repoStatus={null} telemetry={REPORTING} />,
    );

    const label = getByTestId("context-bar-inline").lastElementChild;
    expect(label?.className.split(" ")).toContain("whitespace-nowrap");
  });
});
