import type { Machine, MachineStatus, OsUpdates, Tools } from "@/api/types";
import {
  HARNESS_CLI,
  HARNESS_SECTIONS,
  type HarnessSection,
} from "@/workspace/config-section";

export interface MachineLive {
  connected: boolean;
  rtt_ms: number | null;
  outpost_hash: string;
  tools: Tools | null;
}

export function liveMachine(
  machine: Pick<Machine, "connected" | "rtt_ms" | "outpost_hash" | "tools"> | null,
  statusEntry: MachineStatus | null | undefined,
): MachineLive | null {
  if (statusEntry) return statusEntry;
  if (machine) {
    return {
      connected: machine.connected,
      rtt_ms: machine.rtt_ms,
      outpost_hash: machine.outpost_hash,
      tools: machine.tools,
    };
  }
  return null;
}

export function formatRtt(rttMs: number | null): string | null {
  if (rttMs == null) return null;
  return rttMs < 1 ? "<1 ms" : `${Math.round(rttMs)} ms`;
}

export function connectionLabel(live: MachineLive | null, enrolled: boolean): string {
  if (!enrolled) return "never enrolled";
  if (!live?.connected) return "disconnected";
  const rtt = formatRtt(live.rtt_ms);
  return rtt ? `connected · ${rtt}` : "connected";
}

export type OutpostState = "current" | "stale" | "unknown";

export function outpostState(
  outpostHash: string,
  serverOutpostHash: string | null,
): OutpostState {
  if (!outpostHash || !serverOutpostHash) return "unknown";
  return outpostHash === serverOutpostHash ? "current" : "stale";
}

export type ToolCheck =
  | { kind: "installed"; version: string }
  | { kind: "missing" }
  | { kind: "unknown" };

export const AGENT_TOOL_FIELDS: readonly HarnessSection[] = HARNESS_SECTIONS;
export type AgentToolField = HarnessSection;

export type ToolField = AgentToolField | "gh";

const CLI_CHECK_FIELDS: readonly ToolField[] = [...AGENT_TOOL_FIELDS, "gh"];

export function toolLabel(field: ToolField): string {
  return field === "gh" ? field : HARNESS_CLI[field];
}

export function configDirLabel(harness: HarnessSection): string {
  return `config dir · ${harness}`;
}

export const MACHINE_CHECKS: readonly string[] = [
  ...CLI_CHECK_FIELDS.map(toolLabel),
  ...HARNESS_SECTIONS.map(configDirLabel),
];

export function toolCheck(tools: Tools | null, field: ToolField): ToolCheck {
  if (!tools) return { kind: "unknown" };
  if (field === "gh") {
    return tools.gh == null
      ? { kind: "missing" }
      : { kind: "installed", version: tools.gh };
  }
  const cli = HARNESS_CLI[field];
  if (!Object.hasOwn(tools.agents, cli)) return { kind: "unknown" };
  const version = tools.agents[cli];
  return version == null ? { kind: "missing" } : { kind: "installed", version };
}

export function noHarnessFound(tools: Tools | null): boolean {
  return AGENT_TOOL_FIELDS.every((field) => toolCheck(tools, field).kind === "missing");
}

export type ConfigDirCheck =
  | { kind: "current" }
  | { kind: "failed"; error: string }
  | { kind: "pending" }
  | { kind: "unknown" };

export function configDirCheck(
  tools: Tools | null,
  harness: HarnessSection,
): ConfigDirCheck {
  if (!tools) return { kind: "unknown" };
  const state = tools.config[harness];
  if (!state) return { kind: "unknown" };
  if (state.verdict === "failed") return { kind: "failed", error: state.error ?? "" };
  return { kind: state.verdict };
}

function missingToolCount(tools: Tools): number {
  const ghMissing = toolCheck(tools, "gh").kind === "missing" ? 1 : 0;
  const agentChecks = AGENT_TOOL_FIELDS.map((field) => toolCheck(tools, field).kind);
  const noAgentInstalled =
    agentChecks.includes("missing") && !agentChecks.includes("installed");
  return ghMissing + (noAgentInstalled ? 1 : 0);
}

export interface MachineFitness {
  failed: number;
  total: number;
}

export function machineFitness(
  tools: Tools | null,
  connected: boolean,
): MachineFitness | null {
  if (!connected || !tools) return null;
  const missingTools = missingToolCount(tools);
  const unlandedConfigDirs = HARNESS_SECTIONS.filter((harness) => {
    const kind = configDirCheck(tools, harness).kind;
    return kind === "failed" || kind === "pending";
  }).length;
  const failed = missingTools + unlandedConfigDirs;
  return failed > 0 ? { failed, total: MACHINE_CHECKS.length } : null;
}

export type MachineAccent = "danger" | "attention";

export const MACHINE_ACCENT_COLOR: Record<MachineAccent, string> = {
  danger: "var(--danger)",
  attention: "var(--attention)",
};

function unfitForWork(tools: Tools | null): boolean {
  if (!tools) return false;
  const missingTool = missingToolCount(tools) > 0;
  const failedConfigDir = HARNESS_SECTIONS.some(
    (harness) => configDirCheck(tools, harness).kind === "failed",
  );
  return missingTool || failedConfigDir;
}

export function machineAccent(
  live: MachineLive | null,
  serverOutpostHash: string | null,
): MachineAccent | null {
  if (!live) return null;
  if (!live.connected) return "danger";
  if (unfitForWork(live.tools)) return "danger";
  if (outpostState(live.outpost_hash, serverOutpostHash) === "stale")
    return "attention";
  return null;
}

export function machineAccentColor(
  live: MachineLive | null,
  serverOutpostHash: string | null,
): string | null {
  const accent = machineAccent(live, serverOutpostHash);
  return accent && MACHINE_ACCENT_COLOR[accent];
}

export type OsUpdatesCheck =
  | { kind: "ok" }
  | { kind: "warning"; lines: string[]; commands: string[] }
  | { kind: "unknown" };

export const AUTO_UPDATES_FIX_COMMAND =
  "sudo bash -euxc 'export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a; " +
  "apt-get -o DPkg::Lock::Timeout=600 update; " +
  "apt-get -o DPkg::Lock::Timeout=600 install -y unattended-upgrades needrestart; " +
  'printf "APT::Periodic::Update-Package-Lists \\"1\\";\\nAPT::Periodic::Unattended-Upgrade \\"1\\";\\n" > /etc/apt/apt.conf.d/20auto-upgrades; ' +
  "systemctl enable --now apt-daily.timer apt-daily-upgrade.timer; " +
  "systemctl start --no-block apt-daily.service apt-daily-upgrade.service'";

export const REBOOT_COMMAND = "sudo reboot";

type OsUpdatesReason = OsUpdates["reasons"][number];

const DAY_MS = 24 * 60 * 60 * 1000;

function autoUpdatesStaleLine(lastAutoUpdateAt: number | null | undefined): string {
  if (lastAutoUpdateAt == null) return "Automatic updates never ran";
  const days = Math.floor((Date.now() - lastAutoUpdateAt * 1000) / DAY_MS);
  return `Automatic updates last ran ${days} days ago`;
}

function osUpdatesReasonLine(reason: OsUpdatesReason, osUpdates: OsUpdates): string {
  switch (reason) {
    case "reboot_required": {
      const packages = osUpdates.report?.reboot_required_packages ?? [];
      return packages.length > 0
        ? `Reboot required (${packages.join(", ")})`
        : "Reboot required";
    }
    case "auto_updates_off":
      return "Automatic updates off";
    case "auto_updates_stale":
      return autoUpdatesStaleLine(osUpdates.report?.last_auto_update_at);
  }
}

export function osUpdatesCheck(osUpdates: OsUpdates | undefined): OsUpdatesCheck {
  if (!osUpdates || osUpdates.verdict === "unknown") return { kind: "unknown" };
  if (osUpdates.verdict === "ok") return { kind: "ok" };
  return {
    kind: "warning",
    lines: osUpdates.reasons.map((reason) => osUpdatesReasonLine(reason, osUpdates)),
    commands: osUpdatesCommands(osUpdates.reasons),
  };
}

function osUpdatesCommands(reasons: OsUpdatesReason[]): string[] {
  const commands: string[] = [];
  if (reasons.includes("auto_updates_off") || reasons.includes("auto_updates_stale")) {
    commands.push(AUTO_UPDATES_FIX_COMMAND);
  }
  if (reasons.includes("reboot_required")) commands.push(REBOOT_COMMAND);
  return commands;
}

export function osUpdatesWarning(osUpdates: OsUpdates | undefined): boolean {
  return osUpdates?.verdict === "warning";
}
