// @vitest-environment jsdom

import { act, cleanup, fireEvent, render, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, type Mock, vi } from "vitest";
import type { LayoutNode, Project } from "@/api/types";
import { minimizeOthers, type SplitDir, toggleMinified } from "@/workspace/layout";
import { DOCK_ROW_HEIGHT_PX, SessionView } from "@/workspace/session-view";
import { TERMINAL_OFFERED, type TerminalOffer } from "@/workspace/terminal-offer";

vi.mock("@/components/terminal/terminal-pane", () => ({
  TerminalPane: () => <div data-testid="terminal-pane-stub" />,
}));

const PROJECT: Project = {
  id: 1,
  name: "customcode",
  machine_id: 2,
  machine_name: "orbit",
  remote_dir: "~/projects/customcode",
  enrollment_hint: "",
  color: "",
  pinned: false,
};

const LIVE_PANE: LayoutNode = { type: "pane", terminal_id: 7, minified: false };

const ONE_MINIFIED: LayoutNode = {
  type: "split",
  dir: "col",
  sizes: [0.5, 0.5],
  children: [
    { type: "pane", terminal_id: 7, minified: true },
    { type: "pane", terminal_id: 8, minified: false },
  ],
};

type SplitSpy = Mock<(terminalId: number, dir: SplitDir) => void>;
type PaneSpy = Mock<(terminalId: number) => void>;

interface Spies {
  onSplit: SplitSpy;
  onClose: PaneSpy;
  onToggleMinified: PaneSpy;
  onMinimizeOthers: PaneSpy;
}

function Session({
  layout,
  spies,
  terminalOffer = TERMINAL_OFFERED,
}: {
  layout: LayoutNode;
  spies: Spies;
  terminalOffer?: TerminalOffer;
}) {
  const [current, setCurrent] = useState(layout);
  return (
    <SessionView
      project={PROJECT}
      layout={current}
      openFailed={false}
      sessionLoaded={true}
      machinesLoaded={true}
      hasMachine={true}
      terminalOffer={terminalOffer}
      focusedTerminalId={7}
      terminalAgentState={() => undefined}
      onFocusTerminal={() => {}}
      onSplit={spies.onSplit}
      onToggleMinified={(id) => {
        spies.onToggleMinified(id);
        setCurrent((tree) => toggleMinified(tree, id));
      }}
      onMinimizeOthers={(id) => {
        spies.onMinimizeOthers(id);
        setCurrent((tree) => minimizeOthers(tree, id));
      }}
      onClose={spies.onClose}
      onDropFiles={() => {}}
      onOpenTerminal={() => {}}
      onResize={() => {}}
      onCommitLayout={() => {}}
      onAddMachine={() => {}}
      onNewProject={() => {}}
      onLinkMachine={() => {}}
    />
  );
}

function renderSession(
  layout: LayoutNode,
  terminalOffer: TerminalOffer = TERMINAL_OFFERED,
): { container: HTMLElement; spies: Spies } {
  const spies: Spies = {
    onSplit: vi.fn<(terminalId: number, dir: SplitDir) => void>(),
    onClose: vi.fn<(terminalId: number) => void>(),
    onToggleMinified: vi.fn<(terminalId: number) => void>(),
    onMinimizeOthers: vi.fn<(terminalId: number) => void>(),
  };
  const { container } = render(
    <Session layout={layout} spies={spies} terminalOffer={terminalOffer} />,
  );
  return { container, spies };
}

function pane(container: HTMLElement, minified: boolean): HTMLElement {
  const selector = minified ? "section[data-minified]" : "section:not([data-minified])";
  const found = container.querySelectorAll<HTMLElement>(selector);
  expect(found).toHaveLength(1);
  return found[0];
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("SessionView pane header", () => {
  it("offers a live pane the horizontal split, left of the minify toggle", () => {
    const { container } = renderSession(LIVE_PANE);
    const header = within(pane(container, false));

    const split = header.getByTestId("pane-split-horizontal");
    expect(split).toHaveProperty("title", "Split horizontal ⇧⌘D");
    expect(split.textContent).toBe("⊟");

    const minify = header.getByTestId("pane-minify");
    const following =
      split.compareDocumentPosition(minify) & Node.DOCUMENT_POSITION_FOLLOWING;
    expect(following).toBeTruthy();
  });

  it("gives a docked title bar no split button, only its own controls", () => {
    const { container } = renderSession(ONE_MINIFIED);
    const docked = within(pane(container, true));

    expect(docked.queryByTestId("pane-split-horizontal")).toBeNull();
    expect(docked.queryByTestId("pane-minify")).not.toBeNull();
    expect(docked.queryByTestId("pane-restore-bar")).not.toBeNull();

    expect(
      within(pane(container, false)).queryByTestId("pane-split-horizontal"),
    ).not.toBeNull();
  });

  it("holds the split back, saying why, while the Machine applies its config", () => {
    const { container, spies } = renderSession(LIVE_PANE, {
      kind: "applying",
      notice: "orbit is applying its config",
    });

    const split = within(pane(container, false)).getByTestId("pane-split-horizontal");
    expect(split).toHaveProperty("disabled", true);
    expect(split).toHaveProperty("title", "orbit is applying its config");
    fireEvent.click(split);
    expect(spies.onSplit).not.toHaveBeenCalled();
  });

  it("splits the pane stacked, and nothing else, on click", () => {
    const { container, spies } = renderSession(LIVE_PANE);

    fireEvent.click(
      within(pane(container, false)).getByTestId("pane-split-horizontal"),
    );

    expect(spies.onSplit).toHaveBeenCalledTimes(1);
    expect(spies.onSplit).toHaveBeenCalledWith(7, "col");
    expect(spies.onClose).not.toHaveBeenCalled();
    expect(spies.onToggleMinified).not.toHaveBeenCalled();
  });
});

it.each([false, true])(
  "double-clicking a header selects it, initially minimized: %s",
  (minified) => {
    vi.useFakeTimers();
    const { container } = renderSession({
      ...ONE_MINIFIED,
      children: [
        { type: "pane", terminal_id: 7, minified },
        { type: "pane", terminal_id: 8, minified: false },
      ],
    } as LayoutNode);
    const selected = container.querySelectorAll("section")[0];
    const header = selected.querySelectorAll("header")[0];
    const title = within(header).getByText("customcode@orbit");
    fireEvent.click(title, { detail: 1 });
    fireEvent.click(title, { detail: 2 });
    fireEvent.doubleClick(title);
    act(() => vi.runAllTimers());
    expect(selected.hasAttribute("data-minified")).toBe(false);
    expect(container.querySelectorAll("section[data-minified]")).toHaveLength(1);
    fireEvent.doubleClick(header);
    expect(selected.hasAttribute("data-minified")).toBe(false);
    expect(container.querySelectorAll("section[data-minified]")).toHaveLength(1);
  },
);

it("restores a minimized header on a single pointer click or keyboard activation", () => {
  vi.useFakeTimers();
  const { container } = renderSession(ONE_MINIFIED);
  fireEvent.click(within(pane(container, true)).getByTestId("pane-restore-bar"), {
    detail: 1,
  });
  act(() => vi.runAllTimers());
  expect(container.querySelectorAll("section[data-minified]")).toHaveLength(0);
  fireEvent.click(container.querySelectorAll('[data-testid="pane-minify"]')[0]);
  fireEvent.click(within(pane(container, true)).getByTestId("pane-restore-bar"), {
    detail: 0,
  });
  expect(container.querySelectorAll("section[data-minified]")).toHaveLength(0);
});

it.each(["pane-split-horizontal", "pane-minify", "pane-close"])(
  "excludes %s from header double-click",
  (testId) => {
    const { container, spies } = renderSession(LIVE_PANE);
    const icon = within(pane(container, false)).getByTestId(testId);
    const child = document.createElement("span");
    icon.append(child);
    fireEvent.click(child, { detail: 1 });
    fireEvent.click(child, { detail: 2 });
    fireEvent.doubleClick(child);
    expect(spies.onMinimizeOthers).not.toHaveBeenCalled();
  },
);

it("cancels another header's pending restore when the shortcut is already a no-op", () => {
  vi.useFakeTimers();
  const { container } = renderSession(ONE_MINIFIED);
  fireEvent.click(within(pane(container, true)).getByTestId("pane-restore-bar"), {
    detail: 1,
  });
  fireEvent.doubleClick(pane(container, false).querySelectorAll("header")[0]);
  act(() => vi.runAllTimers());
  expect(container.querySelectorAll("section[data-minified]")).toHaveLength(1);
});

it("drops a pending single restore when the Session view unmounts", () => {
  vi.useFakeTimers();
  const { container, spies } = renderSession(ONE_MINIFIED);
  fireEvent.click(within(pane(container, true)).getByTestId("pane-restore-bar"), {
    detail: 1,
  });
  cleanup();
  act(() => vi.runAllTimers());
  expect(spies.onToggleMinified).not.toHaveBeenCalled();
});

it("drops a pending single restore when its Terminal leaves the layout", () => {
  vi.useFakeTimers();
  const onToggleMinified = vi.fn<(terminalId: number) => void>();
  const view = (layout: LayoutNode) => (
    <SessionView
      project={PROJECT}
      layout={layout}
      openFailed={false}
      sessionLoaded={true}
      machinesLoaded={true}
      hasMachine={true}
      terminalOffer={TERMINAL_OFFERED}
      focusedTerminalId={8}
      terminalAgentState={() => undefined}
      onFocusTerminal={() => {}}
      onSplit={() => {}}
      onToggleMinified={onToggleMinified}
      onMinimizeOthers={() => {}}
      onClose={() => {}}
      onDropFiles={() => {}}
      onOpenTerminal={() => {}}
      onResize={() => {}}
      onCommitLayout={() => {}}
      onAddMachine={() => {}}
      onNewProject={() => {}}
      onLinkMachine={() => {}}
    />
  );
  const { container, rerender } = render(view(ONE_MINIFIED));
  fireEvent.click(within(pane(container, true)).getByTestId("pane-restore-bar"), {
    detail: 1,
  });
  rerender(view({ type: "pane", terminal_id: 8, minified: false }));
  act(() => vi.runAllTimers());
  expect(onToggleMinified).not.toHaveBeenCalled();
});

it("pins every pane header to one dock row's height, so the dock is laid out by arithmetic", () => {
  const { container } = renderSession(ONE_MINIFIED);
  const headers = container.querySelectorAll("header");
  expect(headers).toHaveLength(2);
  for (const header of headers) {
    expect(header.className.split(" ")).toContain(`h-[${DOCK_ROW_HEIGHT_PX}px]`);
  }
});

function renderEmptyState({
  project,
  machinesLoaded = true,
  hasMachine,
  onAddMachine = () => {},
  onNewProject = () => {},
  onOpenTerminal = () => {},
  terminalOffer = TERMINAL_OFFERED,
}: {
  project: Project | null;
  machinesLoaded?: boolean;
  hasMachine: boolean;
  onAddMachine?: () => void;
  onNewProject?: () => void;
  onOpenTerminal?: () => void;
  terminalOffer?: TerminalOffer;
}): HTMLElement {
  return render(
    <SessionView
      project={project}
      layout={null}
      openFailed={false}
      sessionLoaded={true}
      machinesLoaded={machinesLoaded}
      hasMachine={hasMachine}
      terminalOffer={terminalOffer}
      focusedTerminalId={null}
      terminalAgentState={() => undefined}
      onFocusTerminal={() => {}}
      onSplit={() => {}}
      onToggleMinified={() => {}}
      onMinimizeOthers={() => {}}
      onClose={() => {}}
      onDropFiles={() => {}}
      onOpenTerminal={onOpenTerminal}
      onResize={() => {}}
      onCommitLayout={() => {}}
      onAddMachine={onAddMachine}
      onNewProject={onNewProject}
      onLinkMachine={() => {}}
    />,
  ).container;
}

function buttonLabels(container: HTMLElement): (string | null)[] {
  return Array.from(container.querySelectorAll("button")).map(
    (button) => button.textContent,
  );
}

describe("SessionView empty states", () => {
  it("names only Enroll a Machine while there is no Machine", () => {
    const onAddMachine = vi.fn();
    const container = renderEmptyState({
      project: null,
      hasMachine: false,
      onAddMachine,
    });

    expect(buttonLabels(container)).toEqual(["Enroll a Machine"]);
    fireEvent.click(within(container).getByRole("button"));
    expect(onAddMachine).toHaveBeenCalledTimes(1);
  });

  it("names only Add a Project once a Machine exists without a Project", () => {
    const onNewProject = vi.fn();
    const container = renderEmptyState({
      project: null,
      hasMachine: true,
      onNewProject,
    });

    expect(buttonLabels(container)).toEqual(["Add a Project"]);
    fireEvent.click(within(container).getByRole("button"));
    expect(onNewProject).toHaveBeenCalledTimes(1);
  });

  it("names only Open a Terminal for a Project with no Terminal", () => {
    const onOpenTerminal = vi.fn();
    const container = renderEmptyState({
      project: PROJECT,
      hasMachine: true,
      onOpenTerminal,
    });

    expect(buttonLabels(container)).toEqual(["Open a Terminal"]);
    fireEvent.click(within(container).getByRole("button"));
    expect(onOpenTerminal).toHaveBeenCalledTimes(1);
  });

  it("holds Open a Terminal back, saying why, while the Machine applies its config", () => {
    const onOpenTerminal = vi.fn();
    const container = renderEmptyState({
      project: PROJECT,
      hasMachine: true,
      onOpenTerminal,
      terminalOffer: { kind: "applying", notice: "orbit is applying its config" },
    });

    const waiting = within(container).getByTestId("session-terminal-waits");
    expect(waiting.textContent).toContain("orbit is applying its config");
    expect(waiting.getAttribute("data-waits-for")).toBe("applying");
    const open = within(container).getByTestId("session-open-terminal");
    expect(open).toHaveProperty("disabled", true);
    fireEvent.click(open);
    expect(onOpenTerminal).not.toHaveBeenCalled();
  });

  it("shows the server's sentence instead of a spinner after a failed apply", () => {
    const container = renderEmptyState({
      project: PROJECT,
      hasMachine: true,
      terminalOffer: {
        kind: "failed",
        notice: "This Machine's Config Dir did not land. Pi: disk full",
      },
    });

    const waiting = within(container).getByTestId("session-terminal-waits");
    expect(waiting.textContent).toBe(
      "This Machine's Config Dir did not land. Pi: disk full",
    );
    expect(waiting.getAttribute("data-waits-for")).toBe("failed");
    expect(within(container).getByTestId("session-open-terminal")).toHaveProperty(
      "disabled",
      true,
    );
  });

  it("says nothing beside Open a Terminal on a Machine that is fit", () => {
    const container = renderEmptyState({ project: PROJECT, hasMachine: true });

    expect(within(container).queryByTestId("session-terminal-waits")).toBeNull();
    expect(within(container).getByTestId("session-open-terminal")).toHaveProperty(
      "disabled",
      false,
    );
  });

  it("names no next action before the Machines are known", () => {
    const container = renderEmptyState({
      project: null,
      machinesLoaded: false,
      hasMachine: false,
    });

    expect(buttonLabels(container)).toEqual([]);
  });
});
