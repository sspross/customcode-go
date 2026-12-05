// @vitest-environment jsdom

import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  EditorTunnel,
  Machine,
  MachineEnrollment,
  MachineStatus,
  OsUpdates,
  Outpost,
  OutpostUpgradeFailure,
} from "@/api/types";
import { HARNESSES_DOCS_URL, NETWORK_DOCS_URL } from "@/lib/docs";
import { tunnelReport } from "@/workspace/editor-tunnel-fixture";
import { MachineView } from "@/workspace/machine-view";

const { enableMutate, restartMutate, disableMutate } = vi.hoisted(() => ({
  enableMutate: vi.fn(),
  restartMutate: vi.fn(),
  disableMutate: vi.fn(),
}));

let machines: Machine[] = [];
let mintedEnrollment: MachineEnrollment | null = null;
let statusData: StatusStub | null = null;

interface StatusStub {
  machines: Record<string, MachineStatus>;
  tunnels: Record<string, EditorTunnel>;
  os_updates: Record<string, OsUpdates>;
  outpost_upgrade_failures: Record<string, OutpostUpgradeFailure>;
}

vi.mock("@/queries/use-editor-tunnel", () => ({
  useEnableEditorTunnel: () => ({ mutate: enableMutate }),
  useRestartEditorTunnel: () => ({ mutate: restartMutate }),
  useDisableEditorTunnel: () => ({ mutate: disableMutate }),
}));

vi.mock("@/queries/use-machines", () => ({
  useMachines: () => ({ data: machines }),
  useCreateMachine: () => ({ mutate: vi.fn(), isPending: false }),
  useMintEnrollToken: () => ({
    mutate: (
      _machineId: number,
      options: { onSuccess: (enrollment: MachineEnrollment) => void },
    ) => {
      if (mintedEnrollment) options.onSuccess(mintedEnrollment);
    },
    isPending: false,
  }),
}));

vi.mock("@/queries/use-projects", () => ({
  useProjects: () => ({ data: [] }),
}));

vi.mock("@/queries/use-status", () => ({
  useStatus: () => ({ data: statusData }),
}));

const MACHINE_ID = 7;

const REPORTED_OUTPOST: Outpost = {
  state: "current",
  version: "1.4.0",
  os: "linux",
  arch: "arm64",
  hash: "hash",
  offered_hash: "hash",
  reenroll_needed: false,
};

function machineRow(over: Partial<Machine> = {}): Machine {
  return {
    id: MACHINE_ID,
    name: "atlas",
    hostname: "atlas.local",
    color: "#7aa2f7",
    enrolled: true,
    connected: true,
    rtt_ms: 12,
    outpost: REPORTED_OUTPOST,
    tools: null,
    fitness: { verdict: "fit", refusal: null },
    last_seen_at: null,
    projects_count: 0,
    ...over,
  };
}

function setStatus(connected: boolean, tunnel?: EditorTunnel) {
  statusData = {
    machines: {
      [String(MACHINE_ID)]: {
        connected,
        rtt_ms: 12,
        outpost: REPORTED_OUTPOST,
        tools: null,
        fitness: { verdict: "fit", refusal: null },
      },
    },
    tunnels: tunnel ? { [String(MACHINE_ID)]: tunnel } : {},
    os_updates: {},
    outpost_upgrade_failures: {},
  };
}

function renderView() {
  return render(
    <MachineView
      machineId={MACHINE_ID}
      onNavigateProject={vi.fn()}
      onRemoveMachine={vi.fn()}
      onUpgradeMachine={vi.fn()}
    />,
  );
}

function isDisabled(element: HTMLElement): boolean {
  return (element as HTMLButtonElement).disabled;
}

afterEach(() => {
  cleanup();
  enableMutate.mockReset();
  restartMutate.mockReset();
  disableMutate.mockReset();
  machines = [];
  mintedEnrollment = null;
  statusData = null;
});

const OFF: EditorTunnel = { enabled: false, name: "", report: null };

describe("the enroll checklist's editor tunnel step", () => {
  it("waits for the dial home before it offers enable", () => {
    machines = [machineRow({ enrolled: false, connected: false })];
    setStatus(false, OFF);

    const view = renderView();

    expect(view.getByTestId("enroll-tunnel-waiting")).toBeTruthy();
    expect(isDisabled(view.getByTestId("machine-tunnel-enable"))).toBe(true);
    fireEvent.click(view.getByTestId("machine-tunnel-enable"));
    expect(enableMutate).not.toHaveBeenCalled();
  });

  it("offers enable once the Outpost has dialed home", () => {
    machines = [machineRow({ enrolled: false, connected: true })];
    setStatus(true, OFF);

    const view = renderView();

    expect(view.queryByTestId("enroll-tunnel-waiting")).toBeNull();
    const enable = view.getByTestId("machine-tunnel-enable");
    expect(isDisabled(enable)).toBe(false);
    fireEvent.click(enable);
    expect(enableMutate).toHaveBeenCalledTimes(1);
    expect(enableMutate.mock.calls[0][0]).toBe(MACHINE_ID);
  });

  it("prints the device code and its verification URL while awaiting login", () => {
    machines = [machineRow({ enrolled: false, connected: true })];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("awaiting_login", {
        device_code: "ABCD-1234",
        verification_url: "https://github.com/login/device",
      }),
    });

    const view = renderView();

    const login = view.getByTestId("machine-tunnel-login");
    expect(login.textContent).toContain("ABCD-1234");
    expect(login.textContent).toContain("github.com/login/device");
    expect(view.getByText("github.com/login/device").getAttribute("href")).toBe(
      "https://github.com/login/device",
    );
  });

  it("marks the step done once the tunnel is running", () => {
    machines = [machineRow({ enrolled: false, connected: true })];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("running", {}),
    });

    const view = renderView();

    expect(view.getByTestId("enroll-tunnel-done")).toBeTruthy();
    expect(view.getByTestId("machine-tunnel").textContent).toContain("running");
    expect(view.getByTestId("machine-tunnel-name").textContent).toBe("cc-atlas");
  });

  it("offers no control while the enable is mid-flight", () => {
    machines = [machineRow({ enrolled: false, connected: true })];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("installing", {}),
    });

    const view = renderView();

    expect(view.getByTestId("machine-tunnel").textContent).toContain("installing");
    expect(view.queryByTestId("machine-tunnel-enable")).toBeNull();
    expect(view.queryByTestId("machine-tunnel-disable")).toBeTruthy();
  });

  it("leaves the rest of the checklist alone when the step is skipped", () => {
    machines = [machineRow({ enrolled: false, connected: true })];
    setStatus(true, OFF);

    const view = renderView();

    expect(view.getByTestId("enroll-connected")).toBeTruthy();
    expect(view.getAllByTestId(/^machine-tool-config-dir-/).length).toBeGreaterThan(0);
    expect(view.getByTestId("machine-tunnel").textContent).toContain("off");
  });
});

describe("the Machine dashboard's Harness rows", () => {
  function setTools(agents: Record<string, string | null>) {
    setStatus(true);
    if (!statusData) return;
    statusData.machines[String(MACHINE_ID)].tools = { agents, gh: null, config: {} };
  }

  it("says no Harness found and links to the per-Harness table when every CLI is absent", () => {
    machines = [machineRow()];
    setTools({ claude: null, pi: null, opencode: null, codex: null, agy: null });

    const view = renderView();

    const note = view.getByTestId("machine-no-harness");
    expect(note.textContent).toContain("no Harness found");
    const link = note.querySelector("a");
    expect(link?.getAttribute("href")).toBe(HARNESSES_DOCS_URL);
    expect(link?.getAttribute("target")).toBe("_blank");
  });

  it("shows the version of a found CLI and no note", () => {
    machines = [machineRow()];
    setTools({ claude: "2.1.300", pi: null, opencode: null, codex: null, agy: null });

    const view = renderView();

    expect(view.getByTestId("machine-tool-claude").textContent).toBe("2.1.300");
    expect(view.getByTestId("machine-tool-pi").textContent).toBe("not installed");
    expect(view.queryByTestId("machine-no-harness")).toBeNull();
  });

  it("shows no note while the Outpost has reported nothing", () => {
    machines = [machineRow()];
    setStatus(true);

    const view = renderView();

    expect(view.queryByTestId("machine-no-harness")).toBeNull();
  });
});

describe("the Machine dashboard's failed upgrade", () => {
  it("shows the Outpost's error from the status poll and nothing without one", () => {
    machines = [machineRow()];
    setStatus(true);

    const without = renderView();
    expect(without.queryByTestId("machine-upgrade-failure")).toBeNull();
    cleanup();

    if (!statusData) throw new Error("no status");
    statusData.outpost_upgrade_failures[String(MACHINE_ID)] = {
      version: "1.5.0",
      error: "the download failed: the server answered 502",
    };
    const view = renderView();

    expect(view.getByTestId("machine-upgrade-failure").textContent).toBe(
      "upgrade to 1.5.0 failed: the download failed: the server answered 502",
    );
  });
});

describe("the Machine dashboard's editor section", () => {
  it("offers disable while the tunnel is enabled and connected", () => {
    machines = [machineRow()];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("running", {}),
    });

    const view = renderView();

    const disable = view.getByTestId("machine-tunnel-disable");
    expect(isDisabled(disable)).toBe(false);
    fireEvent.click(disable);
    expect(disableMutate).toHaveBeenCalledTimes(1);
    expect(disableMutate.mock.calls[0][0]).toBe(MACHINE_ID);
  });

  it("offers neither control while the Outpost is disconnected", () => {
    machines = [machineRow({ connected: false })];
    setStatus(false, OFF);

    const view = renderView();

    expect(isDisabled(view.getByTestId("machine-tunnel-enable"))).toBe(true);
    expect(view.getByTestId("machine-editor-disconnected").textContent).toContain(
      "disconnected",
    );
  });

  it("says so honestly while the Outpost has reported nothing yet", () => {
    machines = [machineRow()];
    setStatus(true, { enabled: true, name: "cc-atlas", report: null });

    const view = renderView();

    expect(view.getByTestId("machine-tunnel").textContent).toContain("no report yet");
    expect(view.queryByTestId("machine-tunnel-enable")).toBeNull();
    expect(view.getByTestId("machine-tunnel-disable")).toBeTruthy();
  });

  it("renders the failure with the Outpost's own error", () => {
    machines = [machineRow()];
    setStatus(true, {
      enabled: false,
      name: "",
      report: tunnelReport("failed", { error: "download failed: 403" }),
    });

    const view = renderView();

    expect(view.getByTestId("machine-tunnel-error").textContent).toContain(
      "download failed: 403",
    );
    expect(view.getByTestId("machine-tunnel-enable")).toBeTruthy();
  });

  it("offers retry beside the disable once an enabled tunnel has failed", () => {
    machines = [machineRow()];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("failed", { error: "login timed out" }),
    });

    const view = renderView();

    expect(view.getByTestId("machine-tunnel-disable")).toBeTruthy();
    fireEvent.click(view.getByTestId("machine-tunnel-retry"));
    expect(enableMutate).toHaveBeenCalledTimes(1);
    expect(enableMutate.mock.calls[0][0]).toBe(MACHINE_ID);
    expect(disableMutate).not.toHaveBeenCalled();
  });

  it("restarts a running tunnel without re-running the enable", () => {
    machines = [machineRow()];
    setStatus(true, {
      enabled: true,
      name: "cc-atlas",
      report: tunnelReport("running", {}),
    });

    const view = renderView();

    fireEvent.click(view.getByTestId("machine-tunnel-restart"));
    expect(restartMutate).toHaveBeenCalledTimes(1);
    expect(restartMutate.mock.calls[0][0]).toBe(MACHINE_ID);
    expect(enableMutate).not.toHaveBeenCalled();
  });

  it("prints a refused enable inline", () => {
    machines = [machineRow()];
    setStatus(true, OFF);
    enableMutate.mockImplementation(
      (_id: number, options: { onError: (error: Error) => void }) =>
        options.onError(new Error("Machine is offline.")),
    );

    const view = renderView();
    fireEvent.click(view.getByTestId("machine-tunnel-enable"));

    expect(view.getByTestId("machine-tunnel-action-error").textContent).toContain(
      "Machine is offline.",
    );
  });
});

describe("the install command of a minted enrollment", () => {
  const COMMAND = `sh -c 'script=$(curl -fsS "$1/outpost/install.sh") && sh -c "$script" install.sh --token "$2" --url "$1"' enroll http://localhost:8000 one-time`;

  function enrollment(thisMachineOnly: boolean): MachineEnrollment {
    return {
      machine_id: MACHINE_ID,
      name: "atlas",
      enroll_token: "one-time",
      install_command: COMMAND,
      this_machine_only: thisMachineOnly,
    };
  }

  const MINT_BUTTONS = [
    { where: "the enroll checklist", enrolled: false, testId: "mint-token" },
    { where: "the re-enroll row", enrolled: true, testId: "re-enroll" },
  ];

  for (const { where, enrolled, testId } of MINT_BUTTONS) {
    it(`${where} notes that a localhost URL works on this machine only and links to the three ways`, () => {
      machines = [machineRow({ enrolled })];
      setStatus(false);
      mintedEnrollment = enrollment(true);
      const view = renderView();

      fireEvent.click(view.getByTestId(testId));

      expect(view.getByTestId("install-command").textContent).toBe(COMMAND);
      const note = view.getByTestId("install-this-machine-only");
      expect(note.textContent).toContain("this machine only");
      expect(note.querySelector("a")?.getAttribute("href")).toBe(NETWORK_DOCS_URL);
    });

    it(`${where} shows no note for a URL other Machines reach`, () => {
      machines = [machineRow({ enrolled })];
      setStatus(false);
      mintedEnrollment = enrollment(false);
      const view = renderView();

      fireEvent.click(view.getByTestId(testId));

      expect(view.getByTestId("install-command").textContent).toBe(COMMAND);
      expect(view.queryByTestId("install-this-machine-only")).toBeNull();
    });
  }
});
