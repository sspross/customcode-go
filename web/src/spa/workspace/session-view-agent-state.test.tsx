// @vitest-environment jsdom

import { cleanup, render, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AgentState, LayoutNode, Project } from "@/api/types";
import { SessionView } from "@/workspace/session-view";
import { TERMINAL_OFFERED } from "@/workspace/terminal-offer";

vi.mock("@/components/terminal/terminal-pane", () => ({
  TerminalPane: () => <div data-testid="terminal-pane-stub" />,
}));

const PROJECT: Project = {
  id: 1,
  name: "customcode",
  machine_id: 2,
  machine_name: "server",
  remote_dir: "~/projects/customcode",
  enrollment_hint: "",
  color: "",
  pinned: false,
};

const TWO_PANES: LayoutNode = {
  type: "split",
  dir: "col",
  sizes: [0.5, 0.5],
  children: [
    { type: "pane", terminal_id: 7, minified: true },
    { type: "pane", terminal_id: 8, minified: false },
  ],
};

function renderTabs(states: Record<number, AgentState>): {
  docked: HTMLElement;
  open: HTMLElement;
} {
  const { container } = render(
    <SessionView
      project={PROJECT}
      layout={TWO_PANES}
      openFailed={false}
      sessionLoaded={true}
      machinesLoaded={true}
      hasMachine={true}
      terminalOffer={TERMINAL_OFFERED}
      focusedTerminalId={8}
      terminalAgentState={(terminalId) => states[terminalId]}
      onFocusTerminal={() => {}}
      onSplit={() => {}}
      onToggleMinified={() => {}}
      onMinimizeOthers={() => {}}
      onClose={() => {}}
      onDropFiles={() => {}}
      onOpenTerminal={() => {}}
      onResize={() => {}}
      onCommitLayout={() => {}}
      onAddMachine={() => {}}
      onNewProject={() => {}}
      onLinkMachine={() => {}}
    />,
  );
  const docked = container.querySelector<HTMLElement>("section[data-minified] header");
  const open = container.querySelector<HTMLElement>(
    "section:not([data-minified]) header",
  );
  if (!docked || !open) throw new Error("expected one docked and one open tab");
  return { docked, open };
}

afterEach(cleanup);

describe("Agent State on a Terminal's tab", () => {
  it("marks a working agent with a filled blue diamond", () => {
    const mark = within(renderTabs({ 8: "working" }).open).getByTestId(
      "pane-agent-state",
    );

    expect(mark.textContent).toBe("◆");
    expect(mark.dataset.agentState).toBe("working");
    expect(mark.title).toBe("Agent working");
    expect(mark.className).toContain("text-working");
  });

  it("marks a blocked agent in the attention colour from the first poll that carries it", () => {
    const mark = within(renderTabs({ 8: "blocked" }).open).getByTestId(
      "pane-agent-state",
    );

    expect(mark.textContent).toBe("◆");
    expect(mark.dataset.agentState).toBe("blocked");
    expect(mark.title).toBe("Agent blocked");
    expect(mark.className).toContain("text-attention");
  });

  it("marks an idle agent with a hollow green diamond", () => {
    const mark = within(renderTabs({ 8: "idle" }).open).getByTestId("pane-agent-state");

    expect(mark.textContent).toBe("◇");
    expect(mark.dataset.agentState).toBe("idle");
    expect(mark.title).toBe("Agent idle");
    expect(mark.className).toContain("text-ok");
  });

  it("adds nothing to the tab of a Terminal with none", () => {
    const { open, docked } = renderTabs({});

    expect(within(open).queryByTestId("pane-agent-state")).toBeNull();
    expect(within(docked).queryByTestId("pane-agent-state")).toBeNull();
    expect(open.textContent).toBe("Terminalcustomcode@server⊟↧✕");
    expect(docked.textContent).toBe("Terminalcustomcode@server↥✕");
  });

  it("keeps the mark on a docked tab and off its neighbour", () => {
    const { open, docked } = renderTabs({ 7: "working" });

    expect(within(docked).getByTestId("pane-agent-state").dataset.agentState).toBe(
      "working",
    );
    expect(within(open).queryByTestId("pane-agent-state")).toBeNull();
  });

  it("carries no blocked kind and no count", () => {
    const { open } = renderTabs({ 7: "blocked", 8: "blocked" });

    expect(open.textContent).toBe("Terminalcustomcode@server◆⊟↧✕");
    expect(document.title).toBe("");
  });
});
