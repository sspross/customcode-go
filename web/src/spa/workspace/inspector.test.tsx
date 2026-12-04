// @vitest-environment jsdom

import { cleanup, render, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Project, TerminalTelemetry } from "@/api/types";
import { Inspector } from "@/workspace/inspector";
import { reportedTelemetry } from "@/workspace/reported-telemetry";

const PROJECT: Project = {
  id: 1,
  name: "app",
  machine_id: null,
  machine_name: null,
  remote_dir: "/srv/app",
  enrollment_hint: "",
  color: "",
  pinned: false,
};

const AGY_REPORTED: TerminalTelemetry = {
  claude: null,
  antigravity: {
    model: "Gemini 4 Argon (Medium)",
    effort: "medium",
    context: {
      total_input_tokens: 0,
      used_percentage: 0,
      window_tokens: 1_048_576,
    },
    rate_limits: {
      five_hour: { used_percentage: 75, resets_at: "2026-11-18T12:34:53Z" },
      seven_day: { used_percentage: 10, resets_at: "2026-11-25T07:33:30Z" },
      weekly_scoped: [],
    },
    last_seen_at: "2026-11-18T08:00:00Z",
  },
};

const CLAUDE_REPORTED: TerminalTelemetry = {
  claude: {
    model: "claude-fable-5-2",
    effort: "high",
    context: { total_input_tokens: 85_000, used_percentage: 42.5 },
    rate_limits: {
      five_hour: { used_percentage: 12, resets_at: "2026-11-19T20:00:00Z" },
      seven_day: { used_percentage: 5, resets_at: "2026-11-26T15:00:00Z" },
      weekly_scoped: [
        { label: "Fable", used_percentage: 9, resets_at: "2026-11-26T15:00:00Z" },
      ],
    },
    last_seen_at: "2026-11-19T18:00:00Z",
  },
  antigravity: null,
};

const noop = () => {};

const NOTHING_REPORTED: TerminalTelemetry = { claude: null, antigravity: null };

function renderInspector(terminal: TerminalTelemetry) {
  const reported = reportedTelemetry(terminal);
  return render(
    <Inspector
      project={PROJECT}
      machine={null}
      machineLive={null}
      repoStatus={null}
      repoWatching={false}
      gitCollapsed={true}
      onToggleGit={noop}
      githubCollapsed={true}
      onToggleGithub={noop}
      onRefreshRepo={noop}
      parcels={undefined}
      onDismissParcel={noop}
      onRenderParcelPdf={noop}
      renderingParcelId={null}
      hasTerminals={true}
      telemetry={reported?.telemetry ?? null}
      telemetryAgent={reported?.agent ?? null}
      serverOutpostHash={null}
      onShowSpawnInfo={noop}
      onUpgradeMachine={noop}
      tunnel={undefined}
      osUpdates={undefined}
      onEnableTunnel={noop}
      onRestartTunnel={noop}
      onDisableTunnel={noop}
      onLinkMachine={noop}
    />,
  );
}

afterEach(() => {
  cleanup();
  localStorage.clear();
});

describe("Inspector telemetry section", () => {
  it("names no Agent in the title while nothing has reported", () => {
    const { getByTestId } = renderInspector(NOTHING_REPORTED);

    const section = within(getByTestId("claude-section"));
    expect(section.getByText("agent")).toBeTruthy();
    expect(section.queryByText("claude")).toBeNull();
  });

  it("renders an Antigravity report under its own title with the Gemini badge and both limits", () => {
    const { getByTestId } = renderInspector(AGY_REPORTED);

    const section = within(getByTestId("claude-section"));
    expect(section.getByText("antigravity")).toBeTruthy();

    const badge = section.getByTestId("model-badge");
    expect(badge.textContent).toBe("Gemini");
    expect(badge.getAttribute("data-model-family")).toBe("gemini");

    expect(section.queryByTestId("context-bar")).toBeNull();
    expect(section.queryByTestId("context-bar-inline")).toBeNull();

    const windows = section.getAllByTestId("window-bar");
    expect(windows).toHaveLength(2);
    expect(windows[0].textContent).toContain("5-hour limit");
    expect(windows[0].textContent).toContain("75%");
    expect(windows[1].textContent).toContain("weekly limit");
    expect(windows[1].textContent).toContain("10%");
  });

  it("renders a model-scoped weekly limit after the two windows", () => {
    const { getByTestId } = renderInspector(CLAUDE_REPORTED);

    const section = within(getByTestId("claude-section"));
    const windows = section.getAllByTestId("window-bar");
    expect(windows).toHaveLength(3);
    expect(windows[1].textContent).toContain("weekly limit");
    expect(windows[2].textContent).toContain("Fable limit");
    expect(windows[2].textContent).toContain("9%");
    expect(section.queryByTestId("context-bar")).toBeNull();
  });

  it("states the limits only: no model, effort or last-report row", () => {
    const { getByTestId } = renderInspector(CLAUDE_REPORTED);

    const section = within(getByTestId("claude-section"));
    expect(section.queryByText("claude-fable-5-2")).toBeNull();
    expect(section.queryByText("effort")).toBeNull();
    expect(section.queryByText("last report")).toBeNull();
    expect(section.getByTestId("model-badge").textContent).toBe("Fable");
  });

  it("says so when a report carries no limit at all", () => {
    const claude = CLAUDE_REPORTED.claude;
    if (claude == null) throw new Error("fixture carries a claude report");
    const { getByTestId } = renderInspector({
      claude: { ...claude, rate_limits: null },
      antigravity: null,
    });

    const section = within(getByTestId("claude-section"));
    expect(section.getByTestId("claude-limits-empty").textContent).toBe(
      "No limits reported.",
    );
    expect(section.queryAllByTestId("window-bar")).toHaveLength(0);
  });
});
