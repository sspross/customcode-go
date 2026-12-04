import { describe, expect, it } from "vitest";
import type { OsUpdates, Outpost, Tools } from "@/api/types";
import {
  AGENT_TOOL_FIELDS,
  AUTO_UPDATES_FIX_COMMAND,
  configDirCheck,
  configDirLabel,
  connectionLabel,
  formatRtt,
  liveMachine,
  MACHINE_CHECKS,
  type MachineLive,
  machineAccent,
  machineAccentColor,
  machineFitness,
  noHarnessFound,
  osUpdatesCheck,
  osUpdatesWarning,
  outpostPlatform,
  REBOOT_COMMAND,
  toolCheck,
  toolLabel,
} from "@/workspace/machine-status";

type ConfigState = Tools["config"][string];
const applied: ConfigState = { verdict: "current", hash: "9f2b", error: null };
const unreported: ConfigState = { verdict: "unknown", hash: null, error: null };

const fit: Tools = {
  agents: {
    claude: "2.1.12",
    pi: "0.84.3",
    opencode: "0.4.2",
    codex: "0.55.0",
    agy: "1.5.11",
  },
  gh: "2.62.0",
  config: {
    claude: applied,
    pi: applied,
    opencode: applied,
    codex: applied,
    antigravity: applied,
  },
};

function withConfig(
  harness: "claude" | "pi" | "opencode" | "codex" | "antigravity",
  state: ConfigState,
): Tools {
  return { ...fit, config: { ...fit.config, [harness]: state } };
}

const unprobed: Tools = { ...fit, agents: {} };

const oldOutpost: Tools = {
  agents: {},
  gh: "2.62.0",
  config: {
    claude: unreported,
    pi: unreported,
    opencode: unreported,
    codex: unreported,
    antigravity: unreported,
  },
};

const withUnreadKey: Tools = { ...fit, agents: { ...fit.agents, retired: "0.55.0" } };

const current: Outpost = {
  state: "current",
  version: "1.4.0",
  os: "linux",
  arch: "arm64",
  hash: "aaa1111",
  offered_hash: "aaa1111",
  reenroll_needed: false,
};

const outdated: Outpost = { ...current, state: "outdated", version: "1.3.9" };

describe("the fit-for-work check list", () => {
  it("covers every Harness's CLI, gh and every Harness's Config Dir, in row order", () => {
    expect(MACHINE_CHECKS).toEqual([
      "claude",
      "pi",
      "opencode",
      "codex",
      "agy",
      "gh",
      "config dir · claude",
      "config dir · pi",
      "config dir · opencode",
      "config dir · codex",
      "config dir · antigravity",
    ]);
  });

  it("counts each Agent customcode carries as a check of its own", () => {
    expect(AGENT_TOOL_FIELDS).toEqual([
      "claude",
      "pi",
      "opencode",
      "codex",
      "antigravity",
    ]);
  });

  it("labels a CLI row with the binary to install, which Antigravity's key is not", () => {
    expect(toolLabel("antigravity")).toBe("agy");
    expect(toolLabel("claude")).toBe("claude");
    expect(toolLabel("gh")).toBe("gh");
  });

  it("names the Harness in a Config Dir row's label, since the two states differ", () => {
    expect(configDirLabel("claude")).toBe("config dir · claude");
    expect(configDirLabel("pi")).toBe("config dir · pi");
  });
});

describe("liveMachine", () => {
  const row = {
    connected: false,
    rtt_ms: null,
    outpost: current,
    tools: null,
  };

  it("prefers the status-poll entry when it has landed", () => {
    const poll = {
      connected: true,
      rtt_ms: 12,
      outpost: outdated,
      tools: fit,
    };
    expect(liveMachine(row, poll)).toEqual(poll);
  });

  it("falls back to the list row (tools included) before the first poll", () => {
    const tools: Tools = { ...fit, gh: null, config: {} };
    expect(liveMachine({ ...row, tools }, undefined)).toEqual({
      connected: false,
      rtt_ms: null,
      outpost: current,
      tools,
    });
  });

  it("is null with neither source (machine list still loading)", () => {
    expect(liveMachine(null, undefined)).toBeNull();
  });
});

describe("toolCheck", () => {
  it("reads a detected version as installed", () => {
    expect(toolCheck(fit, "claude")).toEqual({ kind: "installed", version: "2.1.12" });
    expect(toolCheck(fit, "pi")).toEqual({ kind: "installed", version: "0.84.3" });
    expect(toolCheck(fit, "gh")).toEqual({ kind: "installed", version: "2.62.0" });
    expect(toolCheck(fit, "antigravity")).toEqual({
      kind: "installed",
      version: "1.5.11",
    });
  });

  it("reads a null field inside a present object as not installed", () => {
    expect(toolCheck({ ...fit, gh: null }, "gh")).toEqual({ kind: "missing" });
  });

  it("reads a probed-but-absent Agent as not installed", () => {
    expect(toolCheck({ ...fit, agents: { claude: null } }, "claude")).toEqual({
      kind: "missing",
    });
  });

  it("reads an Agent the Outpost never probed as unknown, not missing", () => {
    expect(toolCheck(unprobed, "claude")).toEqual({ kind: "unknown" });
    expect(toolCheck(unprobed, "gh")).toEqual({ kind: "installed", version: "2.62.0" });
  });

  it("reads the pi probe an older Outpost never sent as unknown", () => {
    const claudeOnly: Tools = { ...fit, agents: { claude: "2.1.12" } };
    expect(toolCheck(claudeOnly, "pi")).toEqual({ kind: "unknown" });
    expect(toolCheck(claudeOnly, "claude")).toEqual({
      kind: "installed",
      version: "2.1.12",
    });
  });

  it("reads a probed-but-absent pi as not installed", () => {
    expect(toolCheck({ ...fit, agents: { ...fit.agents, pi: null } }, "pi")).toEqual({
      kind: "missing",
    });
  });

  it("ignores Agent keys on the wire it does not read", () => {
    expect(toolCheck(withUnreadKey, "claude")).toEqual({
      kind: "installed",
      version: "2.1.12",
    });
  });

  it("reads a null tools object as unknown, not missing", () => {
    expect(toolCheck(null, "claude")).toEqual({ kind: "unknown" });
    expect(toolCheck(null, "gh")).toEqual({ kind: "unknown" });
  });
});

describe("configDirCheck", () => {
  it("renders the verdict the server shipped, per Harness", () => {
    expect(configDirCheck(fit, "claude")).toEqual({ kind: "current" });
    expect(configDirCheck(fit, "pi")).toEqual({ kind: "current" });
    expect(
      configDirCheck(
        withConfig("pi", { verdict: "pending", hash: null, error: null }),
        "pi",
      ),
    ).toEqual({ kind: "pending" });
    expect(configDirCheck(oldOutpost, "pi")).toEqual({ kind: "unknown" });
  });

  it("carries the real error of a failed reconcile, verbatim", () => {
    expect(
      configDirCheck(
        withConfig("pi", {
          verdict: "failed",
          hash: null,
          error: "[Errno 13] Permission denied: '/home/dev/.customcode/pi'",
        }),
        "pi",
      ),
    ).toEqual({
      kind: "failed",
      error: "[Errno 13] Permission denied: '/home/dev/.customcode/pi'",
    });
  });

  it("leaves the other Harness untouched when one apply fails", () => {
    const oneBroken = withConfig("claude", {
      verdict: "failed",
      hash: null,
      error: "disk full",
    });
    expect(configDirCheck(oneBroken, "claude")).toEqual({
      kind: "failed",
      error: "disk full",
    });
    expect(configDirCheck(oneBroken, "pi")).toEqual({ kind: "current" });
  });

  it("shows failed beside a surviving hash, without second-guessing the verdict", () => {
    expect(
      configDirCheck(
        withConfig("claude", { verdict: "failed", hash: "older", error: "disk full" }),
        "claude",
      ),
    ).toEqual({ kind: "failed", error: "disk full" });
  });

  it("is unknown with no report at all", () => {
    expect(configDirCheck(null, "claude")).toEqual({ kind: "unknown" });
  });

  it("is unknown for a Harness the payload has no state for", () => {
    const claudeOnly: Tools = { ...fit, config: { claude: applied } };
    expect(configDirCheck(claudeOnly, "pi")).toEqual({ kind: "unknown" });
    expect(configDirCheck(claudeOnly, "claude")).toEqual({ kind: "current" });
  });
});

describe("machineFitness", () => {
  it("counts the failing checks when connected and reported", () => {
    expect(
      machineFitness(
        {
          ...withConfig("claude", {
            verdict: "failed",
            hash: null,
            error: "read-only file system",
          }),
          gh: null,
        },
        true,
      ),
    ).toEqual({ failed: 2, total: 11 });
  });

  it("ignores a missing Agent CLI while another Harness is installed", () => {
    expect(
      machineFitness(
        { ...fit, agents: { ...fit.agents, pi: null, opencode: null } },
        true,
      ),
    ).toBeNull();
  });

  it("counts one failed check when no Agent CLI is installed", () => {
    const noAgents: Tools = {
      ...fit,
      agents: { claude: null, pi: null, opencode: null, codex: null },
    };
    expect(machineFitness(noAgents, true)).toEqual({ failed: 1, total: 11 });
  });

  it("counts a failed reconcile, so a wedged Machine shows on a collapsed section", () => {
    expect(
      machineFitness(
        withConfig("pi", { verdict: "failed", hash: null, error: "no space" }),
        true,
      ),
    ).toEqual({ failed: 1, total: 11 });
  });

  it("counts each Harness's failed reconcile separately", () => {
    const bothBroken: Tools = {
      ...fit,
      config: {
        claude: { verdict: "failed", hash: null, error: "no space" },
        pi: { verdict: "failed", hash: null, error: "no space" },
      },
    };
    expect(machineFitness(bothBroken, true)).toEqual({ failed: 2, total: 11 });
  });

  it("is null when every check passes", () => {
    expect(machineFitness(fit, true)).toBeNull();
  });

  it("neither counts nor trips over an Agent key it does not read", () => {
    expect(machineFitness(withUnreadKey, true)).toBeNull();
    expect(
      machineFitness(
        { ...withUnreadKey, agents: { claude: null, pi: null, retired: "0.55.0" } },
        true,
      ),
    ).toEqual({ failed: 1, total: 11 });
  });

  it("does not count an Agent the Outpost never probed", () => {
    expect(machineFitness(unprobed, true)).toBeNull();
  });

  it("counts a Config Dir the Machine says has not landed yet", () => {
    expect(
      machineFitness(
        withConfig("claude", { verdict: "pending", hash: null, error: null }),
        true,
      ),
    ).toEqual({ failed: 1, total: 11 });
  });

  it("stays silent for a Machine still holding the hash from before a save", () => {
    expect(
      machineFitness(
        {
          ...fit,
          config: {
            claude: {
              verdict: "current",
              hash: "hash-from-before-the-save",
              error: null,
            },
            pi: { verdict: "current", hash: "hash-from-before-the-save", error: null },
          },
        },
        true,
      ),
    ).toBeNull();
  });

  it("leaves a Machine on an older Outpost fit, its every state unknown", () => {
    expect(machineFitness(oldOutpost, true)).toBeNull();
  });

  it("is null when the Outpost has not reported (tools null)", () => {
    expect(machineFitness(null, true)).toBeNull();
  });

  it("is null while disconnected, even with a stale failing report", () => {
    expect(
      machineFitness(
        {
          agents: { claude: null, pi: null },
          gh: null,
          config: {
            claude: { verdict: "failed", hash: null, error: "boom" },
            pi: { verdict: "failed", hash: null, error: "boom" },
          },
        },
        false,
      ),
    ).toBeNull();
  });
});

describe("formatRtt", () => {
  it("rounds to whole milliseconds", () => {
    expect(formatRtt(12.4)).toBe("12 ms");
    expect(formatRtt(42.6)).toBe("43 ms");
  });

  it("reads sub-millisecond as <1 ms, not a fake 0", () => {
    expect(formatRtt(0.3)).toBe("<1 ms");
  });

  it("is null before the first pong", () => {
    expect(formatRtt(null)).toBeNull();
  });
});

describe("connectionLabel", () => {
  it("shows connected with the RTT", () => {
    expect(
      connectionLabel(
        { connected: true, rtt_ms: 12, outpost: current, tools: null },
        true,
      ),
    ).toBe("connected · 12 ms");
  });

  it("shows connected alone before the first pong", () => {
    expect(
      connectionLabel(
        { connected: true, rtt_ms: null, outpost: current, tools: null },
        true,
      ),
    ).toBe("connected");
  });

  it("shows disconnected when there is no live socket", () => {
    expect(
      connectionLabel(
        { connected: false, rtt_ms: null, outpost: current, tools: null },
        true,
      ),
    ).toBe("disconnected");
  });

  it("distinguishes never-enrolled from disconnected", () => {
    expect(connectionLabel(null, false)).toBe("never enrolled");
  });
});

const healthy: MachineLive = {
  connected: true,
  rtt_ms: 12,
  outpost: current,
  tools: fit,
};

describe("outpostPlatform", () => {
  it("names the operating system and architecture the Outpost reported", () => {
    expect(outpostPlatform(current)).toBe("linux/arm64");
  });

  it("is null while either half is unreported", () => {
    expect(outpostPlatform({ ...current, os: "" })).toBeNull();
    expect(outpostPlatform({ ...current, arch: "" })).toBeNull();
  });
});

describe("machineAccent", () => {
  it("is silent for a healthy, current Machine", () => {
    expect(machineAccent(healthy)).toBeNull();
  });

  it("is red when the Outpost is disconnected", () => {
    expect(machineAccent({ ...healthy, connected: false })).toBe("danger");
  });

  it("is red when gh is absent", () => {
    expect(machineAccent({ ...healthy, tools: { ...fit, gh: null } })).toBe("danger");
  });

  it("is silent when only some Agent CLIs are absent", () => {
    const noPi: Tools = { ...fit, agents: { ...fit.agents, pi: null } };
    expect(machineAccent({ ...healthy, tools: noPi })).toBeNull();
  });

  it("is red when no Agent CLI is installed", () => {
    const noAgents: Tools = {
      ...fit,
      agents: { claude: null, pi: null, opencode: null, codex: null },
    };
    expect(machineAccent({ ...healthy, tools: noAgents })).toBe("danger");
  });

  it("is red when a Harness's Config Dir apply failed", () => {
    const failed = withConfig("pi", {
      verdict: "failed",
      hash: null,
      error: "Read-only file system",
    });
    expect(machineAccent({ ...healthy, tools: failed })).toBe("danger");
  });

  it("takes the server's verdict and compares no hash itself", () => {
    const differentHashes: Outpost = { ...current, hash: "bbb2222" };
    expect(machineAccent({ ...healthy, outpost: differentHashes })).toBeNull();
    const sameHashes: Outpost = { ...outdated, hash: "aaa1111" };
    expect(machineAccent({ ...healthy, outpost: sameHashes })).toBe("attention");
  });

  it("is orange when the Outpost is outdated", () => {
    expect(machineAccent({ ...healthy, outpost: outdated })).toBe("attention");
  });

  it("lets red win when the Machine is both outdated and unreachable", () => {
    const both: MachineLive = { ...healthy, connected: false, outpost: outdated };
    expect(machineAccent(both)).toBe("danger");
  });

  it("is silent for a Config Dir still pending (a normal enroll never flashes red)", () => {
    const pending = withConfig("claude", {
      verdict: "pending",
      hash: null,
      error: null,
    });
    expect(machineAccent({ ...healthy, tools: pending })).toBeNull();
  });

  it("is silent when nothing is known: no report, no probe, no Outpost verdict", () => {
    expect(machineAccent({ ...healthy, tools: null })).toBeNull();
    expect(machineAccent({ ...healthy, tools: oldOutpost })).toBeNull();
    expect(
      machineAccent({ ...healthy, outpost: { ...current, state: "unknown" } }),
    ).toBeNull();
  });

  it("is silent with no live state at all (no Machine linked)", () => {
    expect(machineAccent(null)).toBeNull();
  });
});

describe("machineAccentColor", () => {
  it("resolves each level to a palette token, never raw hex", () => {
    expect(machineAccentColor({ ...healthy, connected: false })).toBe("var(--danger)");
    expect(machineAccentColor({ ...healthy, outpost: outdated })).toBe(
      "var(--attention)",
    );
    expect(machineAccentColor(healthy)).toBeNull();
  });
});

const HOUR_SECONDS = 3600;
const DAY_SECONDS = 24 * HOUR_SECONDS;
function secondsAgo(seconds: number): number {
  return Math.floor(Date.now() / 1000) - seconds;
}

const osUnknown: OsUpdates = { verdict: "unknown", reasons: [], report: null };
const osOk: OsUpdates = {
  verdict: "ok",
  reasons: [],
  report: {
    reboot_required: false,
    reboot_required_packages: [],
    auto_updates_enabled: true,
    last_auto_update_at: secondsAgo(3 * HOUR_SECONDS),
  },
};
const osRebootRequired: OsUpdates = {
  verdict: "warning",
  reasons: ["reboot_required"],
  report: {
    reboot_required: true,
    reboot_required_packages: ["linux-image-6.8.0-45", "libc6"],
    auto_updates_enabled: true,
    last_auto_update_at: secondsAgo(3 * HOUR_SECONDS),
  },
};
const osAutoUpdatesOff: OsUpdates = {
  verdict: "warning",
  reasons: ["auto_updates_off"],
  report: {
    reboot_required: false,
    reboot_required_packages: [],
    auto_updates_enabled: false,
    last_auto_update_at: null,
  },
};

describe("osUpdatesCheck", () => {
  it("names the packages that asked for the reboot", () => {
    expect(osUpdatesCheck(osRebootRequired)).toEqual({
      kind: "warning",
      lines: ["Reboot required (linux-image-6.8.0-45, libc6)"],
      commands: [REBOOT_COMMAND],
    });
  });

  it("offers the fix command when automatic updates are off", () => {
    expect(osUpdatesCheck(osAutoUpdatesOff)).toEqual({
      kind: "warning",
      lines: ["Automatic updates off"],
      commands: [AUTO_UPDATES_FIX_COMMAND],
    });
  });

  it("names every reason and offers the fix before the reboot", () => {
    const both: OsUpdates = {
      ...osAutoUpdatesOff,
      reasons: ["reboot_required", "auto_updates_off"],
      report: {
        reboot_required: true,
        reboot_required_packages: ["libc6"],
        auto_updates_enabled: false,
        last_auto_update_at: null,
      },
    };
    expect(osUpdatesCheck(both)).toEqual({
      kind: "warning",
      lines: ["Reboot required (libc6)", "Automatic updates off"],
      commands: [AUTO_UPDATES_FIX_COMMAND, REBOOT_COMMAND],
    });
  });

  it("drops the parentheses when no package asked for the reboot", () => {
    const unnamed: OsUpdates = {
      ...osRebootRequired,
      report: {
        reboot_required: true,
        reboot_required_packages: [],
        auto_updates_enabled: true,
        last_auto_update_at: secondsAgo(3 * HOUR_SECONDS),
      },
    };
    expect(osUpdatesCheck(unnamed)).toEqual({
      kind: "warning",
      lines: ["Reboot required"],
      commands: [REBOOT_COMMAND],
    });
  });

  it("says how many days ago stale automatic updates last ran", () => {
    const stale: OsUpdates = {
      ...osOk,
      verdict: "warning",
      reasons: ["auto_updates_stale"],
      report: {
        reboot_required: false,
        reboot_required_packages: [],
        auto_updates_enabled: true,
        last_auto_update_at: secondsAgo(5 * DAY_SECONDS + 3 * HOUR_SECONDS),
      },
    };
    expect(osUpdatesCheck(stale)).toEqual({
      kind: "warning",
      lines: ["Automatic updates last ran 5 days ago"],
      commands: [AUTO_UPDATES_FIX_COMMAND],
    });
  });

  it("says automatic updates never ran when there is no stamp", () => {
    const neverRan: OsUpdates = {
      ...osOk,
      verdict: "warning",
      reasons: ["auto_updates_stale"],
      report: {
        reboot_required: false,
        reboot_required_packages: [],
        auto_updates_enabled: true,
        last_auto_update_at: null,
      },
    };
    expect(osUpdatesCheck(neverRan)).toEqual({
      kind: "warning",
      lines: ["Automatic updates never ran"],
      commands: [AUTO_UPDATES_FIX_COMMAND],
    });
  });

  it("is ok on the server's ok", () => {
    expect(osUpdatesCheck(osOk)).toEqual({ kind: "ok" });
  });

  it("is unknown on the server's unknown and before the first poll", () => {
    expect(osUpdatesCheck(osUnknown)).toEqual({ kind: "unknown" });
    expect(osUpdatesCheck(undefined)).toEqual({ kind: "unknown" });
  });
});

describe("osUpdatesWarning", () => {
  it("marks a Machine only on the server's warning", () => {
    expect(osUpdatesWarning(osRebootRequired)).toBe(true);
    expect(osUpdatesWarning(osAutoUpdatesOff)).toBe(true);
    expect(osUpdatesWarning(osOk)).toBe(false);
    expect(osUpdatesWarning(osUnknown)).toBe(false);
    expect(osUpdatesWarning(undefined)).toBe(false);
  });
});

describe("whether a Machine has no Harness", () => {
  const none: Tools = {
    ...fit,
    agents: { claude: null, pi: null, opencode: null, codex: null, agy: null },
  };

  it("holds when the Outpost probed every Harness CLI and found none, gh or not", () => {
    expect(noHarnessFound(none)).toBe(true);
    expect(noHarnessFound({ ...none, gh: null })).toBe(true);
  });

  it("does not hold when one Harness CLI is installed", () => {
    expect(
      noHarnessFound({ ...none, agents: { ...none.agents, codex: "0.55.0" } }),
    ).toBe(false);
  });

  it("does not hold before a report, or for a report that leaves a Harness unprobed", () => {
    expect(noHarnessFound(null)).toBe(false);
    expect(noHarnessFound(unprobed)).toBe(false);
    expect(noHarnessFound({ ...none, agents: { claude: null } })).toBe(false);
  });
});
