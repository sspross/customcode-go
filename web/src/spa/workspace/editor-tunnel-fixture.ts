import type { EditorTunnel, EditorTunnelReport } from "@/api/types";
import type { EditorOpenPoll } from "@/workspace/editor-tunnel";

export const FIXTURE_MACHINE_ID = 7;
export const FIXTURE_PROJECT_ID = 3;

export function tunnelReport(
  state: string,
  over: Partial<EditorTunnelReport> = {},
): EditorTunnelReport {
  return {
    state,
    device_code: "",
    verification_url: "",
    error: "",
    reported_at: "2026-09-01T12:00:00Z",
    ...over,
  };
}

export function tunnelPoll({
  tunnel,
  connected = true,
  absoluteDir = "/home/user/dev/foo",
}: {
  tunnel: EditorTunnel;
  connected?: boolean;
  absoluteDir?: string | null;
}): EditorOpenPoll {
  return {
    machines: {
      [String(FIXTURE_MACHINE_ID)]: {
        connected,
        rtt_ms: 4,
        outpost: {
          state: "current",
          version: "1.4.0",
          os: "linux",
          arch: "arm64",
          hash: "hash",
          offered_hash: "hash",
          reenroll_needed: false,
        },
        tools: null,
        fitness: { verdict: "fit", refusal: null },
      },
    },
    repos: absoluteDir
      ? {
          [String(FIXTURE_PROJECT_ID)]: {
            state: "ok",
            error: "",
            absolute_dir: absoluteDir,
          },
        }
      : {},
    tunnels: { [String(FIXTURE_MACHINE_ID)]: tunnel },
  };
}
