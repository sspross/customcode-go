import type { EditorTunnel, Project, StatusResult } from "@/api/types";

export type TunnelView =
  | { kind: "unknown" }
  | { kind: "off" }
  | { kind: "pending" }
  | { kind: "installing" }
  | { kind: "awaiting_login"; deviceCode: string; verificationUrl: string }
  | { kind: "running"; name: string }
  | { kind: "failed"; error: string };

export function tunnelView(tunnel: EditorTunnel | null | undefined): TunnelView {
  if (!tunnel) return { kind: "unknown" };
  const report = tunnel.report;
  if (!report) return tunnel.enabled ? { kind: "pending" } : { kind: "off" };
  switch (report.state) {
    case "installing":
      return { kind: "installing" };
    case "awaiting_login":
      return {
        kind: "awaiting_login",
        deviceCode: report.device_code,
        verificationUrl: report.verification_url,
      };
    case "running":
      return { kind: "running", name: tunnel.name };
    case "failed":
      return { kind: "failed", error: report.error };
    case "off":
      return { kind: "off" };
    default:
      return { kind: "unknown" };
  }
}

export type TunnelAction = "enable" | "restart" | "retry" | "disable";

export function tunnelActions(tunnel: EditorTunnel | null | undefined): TunnelAction[] {
  if (!tunnel) return [];
  const view = tunnelView(tunnel);
  const stalled = view.kind === "failed" || view.kind === "off";
  if (tunnel.enabled) {
    if (view.kind === "running") return ["restart", "disable"];
    if (view.kind === "failed") return ["restart", "retry", "disable"];
    return stalled ? ["retry", "disable"] : ["disable"];
  }
  return stalled ? ["enable"] : [];
}

export function tunnelUri(name: string, absolutePath: string | null): string {
  const authority = `vscode://vscode-remote/tunnel+${name}`;
  if (!absolutePath) return authority;
  const segments = absolutePath.split("/").map(encodeURIComponent).join("/");
  return `${authority}${segments.startsWith("/") ? "" : "/"}${segments}`;
}

export type EditorOpen =
  | { kind: "open"; uri: string }
  | { kind: "device-code"; deviceCode: string; verificationUrl: string }
  | { kind: "unavailable"; reason: string };

const ENABLE_HINT =
  "Enable it in the Inspector's machine section, or on the Machine's own view.";

const RETRY_HINT =
  "Press restart or retry in the Inspector's machine section, or on the Machine's own view.";

export function editorOpen({
  tunnel,
  machineLinked,
  machineConnected,
  absolutePath,
}: {
  tunnel: EditorTunnel | null | undefined;
  machineLinked: boolean;
  machineConnected: boolean;
  absolutePath: string | null;
}): EditorOpen {
  if (!machineLinked) {
    return {
      kind: "unavailable",
      reason: "This Project isn't linked to a Machine, so there's no editor tunnel.",
    };
  }
  if (!tunnel) {
    return {
      kind: "unavailable",
      reason: "This Machine's editor tunnel state hasn't arrived yet, one moment.",
    };
  }
  if (!tunnel.enabled || !tunnel.name) {
    return {
      kind: "unavailable",
      reason: `This Machine has no editor tunnel enabled. ${ENABLE_HINT}`,
    };
  }
  const open: EditorOpen = { kind: "open", uri: tunnelUri(tunnel.name, absolutePath) };
  const view = tunnelView(tunnel);
  if (!machineConnected && view.kind !== "awaiting_login") return open;
  switch (view.kind) {
    case "awaiting_login":
      return {
        kind: "device-code",
        deviceCode: view.deviceCode,
        verificationUrl: view.verificationUrl,
      };
    case "installing":
      return {
        kind: "unavailable",
        reason:
          "The Machine is still installing the editor tunnel. This dialog follows it and offers Open once the tunnel is up.",
      };
    case "failed":
      return {
        kind: "unavailable",
        reason: `The Machine's editor tunnel failed: ${view.error}. ${RETRY_HINT}`,
      };
    case "off":
      return {
        kind: "unavailable",
        reason: `The Machine reports its editor tunnel is not running. ${RETRY_HINT}`,
      };
    case "running":
    case "pending":
    case "unknown":
      return open;
  }
}

export type EditorOpenPoll = Pick<StatusResult, "machines" | "repos" | "tunnels">;

export type EditorOpenProject = Pick<Project, "id" | "machine_id">;

export function editorOpenForProject({
  status,
  project,
}: {
  status: EditorOpenPoll | undefined;
  project: EditorOpenProject;
}): EditorOpen {
  const machineKey = project.machine_id != null ? String(project.machine_id) : null;
  return editorOpen({
    tunnel: machineKey === null ? undefined : status?.tunnels[machineKey],
    machineLinked: machineKey !== null,
    machineConnected:
      machineKey === null ? false : (status?.machines[machineKey]?.connected ?? false),
    absolutePath: status?.repos[String(project.id)]?.absolute_dir ?? null,
  });
}

export function verificationUrlLabel(url: string): string {
  return url.replace(/^https?:\/\//, "");
}
