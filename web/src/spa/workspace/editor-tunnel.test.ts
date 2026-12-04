import { describe, expect, it } from "vitest";
import type { EditorTunnel } from "@/api/types";
import type { EditorOpenPoll, EditorOpenProject } from "@/workspace/editor-tunnel";
import {
  editorOpen,
  editorOpenForProject,
  tunnelActions,
  tunnelUri,
  tunnelView,
  verificationUrlLabel,
} from "@/workspace/editor-tunnel";
import {
  FIXTURE_MACHINE_ID,
  FIXTURE_PROJECT_ID,
  tunnelReport as report,
  tunnelPoll,
} from "@/workspace/editor-tunnel-fixture";

type Report = NonNullable<EditorTunnel["report"]>;

const off: EditorTunnel = { enabled: false, name: "", report: null };
const enabledUnreported: EditorTunnel = {
  enabled: true,
  name: "cc-atlas",
  report: null,
};
const enabled = (r: Report): EditorTunnel => ({
  enabled: true,
  name: "cc-atlas",
  report: r,
});
const disabled = (r: Report): EditorTunnel => ({ enabled: false, name: "", report: r });

describe("tunnelView", () => {
  it("is unknown before the poll carries an entry", () => {
    expect(tunnelView(undefined)).toEqual({ kind: "unknown" });
    expect(tunnelView(null)).toEqual({ kind: "unknown" });
  });

  it("is off when not enabled and nothing was reported", () => {
    expect(tunnelView(off)).toEqual({ kind: "off" });
  });

  it("tells 'enabled, no report yet' from a reported state", () => {
    expect(tunnelView(enabledUnreported)).toEqual({ kind: "pending" });
  });

  it("renders every reported state", () => {
    expect(tunnelView(enabled(report("installing")))).toEqual({ kind: "installing" });
    expect(
      tunnelView(
        enabled(
          report("awaiting_login", {
            device_code: "ABCD-1234",
            verification_url: "https://github.com/login/device",
          }),
        ),
      ),
    ).toEqual({
      kind: "awaiting_login",
      deviceCode: "ABCD-1234",
      verificationUrl: "https://github.com/login/device",
    });
    expect(tunnelView(enabled(report("running")))).toEqual({
      kind: "running",
      name: "cc-atlas",
    });
    expect(
      tunnelView(enabled(report("failed", { error: "download failed: 503" }))),
    ).toEqual({ kind: "failed", error: "download failed: 503" });
    expect(tunnelView(disabled(report("off")))).toEqual({ kind: "off" });
  });

  it("shows the report over the flag, so a teardown in progress reads as what it is", () => {
    expect(tunnelView(disabled(report("running")))).toEqual({
      kind: "running",
      name: "",
    });
  });

  it("is unknown for a state this client does not know", () => {
    expect(tunnelView(enabled(report("hibernating")))).toEqual({ kind: "unknown" });
  });
});

describe("tunnelActions", () => {
  it("offers nothing before the poll carries an entry", () => {
    expect(tunnelActions(undefined)).toEqual([]);
  });

  it("offers enable only while the tunnel is off, or its enable failed", () => {
    expect(tunnelActions(off)).toEqual(["enable"]);
    expect(tunnelActions(disabled(report("off")))).toEqual(["enable"]);
    expect(tunnelActions(disabled(report("failed", { error: "boom" })))).toEqual([
      "enable",
    ]);
  });

  it("offers disable whenever the tunnel is enabled, whatever the report", () => {
    expect(tunnelActions(enabledUnreported)).toEqual(["disable"]);
    expect(tunnelActions(enabled(report("installing")))).toEqual(["disable"]);
    expect(tunnelActions(enabled(report("awaiting_login")))).toEqual(["disable"]);
  });

  it("offers restart beside the disable while an enabled tunnel runs", () => {
    expect(tunnelActions(enabled(report("running")))).toEqual(["restart", "disable"]);
  });

  it("offers retry beside the disable while an enabled tunnel is stalled", () => {
    expect(tunnelActions(enabled(report("failed", { error: "boom" })))).toEqual([
      "restart",
      "retry",
      "disable",
    ]);
    expect(tunnelActions(enabled(report("off")))).toEqual(["retry", "disable"]);
  });

  it("offers nothing while a disabled tunnel's teardown is still reported in progress", () => {
    expect(tunnelActions(disabled(report("running")))).toEqual([]);
    expect(tunnelActions(disabled(report("installing")))).toEqual([]);
  });
});

describe("tunnelUri", () => {
  it("addresses the Project's folder when the absolute path is known", () => {
    expect(tunnelUri("cc-atlas", "/home/user/dev/customcode")).toBe(
      "vscode://vscode-remote/tunnel+cc-atlas/home/user/dev/customcode",
    );
  });

  it("percent-encodes path segments so a space or a `#` survives URI parsing", () => {
    expect(tunnelUri("cc-atlas", "/home/user/my repo")).toBe(
      "vscode://vscode-remote/tunnel+cc-atlas/home/user/my%20repo",
    );
    expect(tunnelUri("cc-atlas", "/srv/a#b/ünï")).toBe(
      "vscode://vscode-remote/tunnel+cc-atlas/srv/a%23b/%C3%BCn%C3%AF",
    );
  });

  it("addresses the tunnel alone while the absolute path is unknown", () => {
    expect(tunnelUri("cc-atlas", null)).toBe("vscode://vscode-remote/tunnel+cc-atlas");
  });

  it("keeps a path without its leading slash off the tunnel name", () => {
    expect(tunnelUri("cc-atlas", "home/user")).toBe(
      "vscode://vscode-remote/tunnel+cc-atlas/home/user",
    );
  });

  it("carries the name the poll shipped, whatever it is", () => {
    expect(tunnelUri("cc-box-2", null)).toBe("vscode://vscode-remote/tunnel+cc-box-2");
  });
});

describe("editorOpen", () => {
  const decide = (
    tunnel: EditorTunnel | null | undefined,
    absolutePath: string | null = null,
  ) =>
    editorOpen({ tunnel, machineLinked: true, machineConnected: true, absolutePath });

  const decideDisconnected = (tunnel: EditorTunnel | null | undefined) =>
    editorOpen({
      tunnel,
      machineLinked: true,
      machineConnected: false,
      absolutePath: null,
    });

  it("opens the tunnel URI whenever the tunnel is enabled and nothing says otherwise", () => {
    for (const tunnel of [
      enabled(report("running")),
      enabledUnreported,
      enabled(report("hibernating")),
    ]) {
      expect(decide(tunnel)).toEqual({
        kind: "open",
        uri: "vscode://vscode-remote/tunnel+cc-atlas",
      });
    }
  });

  it("opens the Project's folder once its absolute path is known", () => {
    expect(decide(enabled(report("running")), "/home/user/dev/customcode")).toEqual({
      kind: "open",
      uri: "vscode://vscode-remote/tunnel+cc-atlas/home/user/dev/customcode",
    });
  });

  it("opens the tunnel alone until the Machine's reading carries the folder", () => {
    const tunnel = enabled(report("running"));
    expect(decide(tunnel, null)).toEqual({
      kind: "open",
      uri: "vscode://vscode-remote/tunnel+cc-atlas",
    });
    expect(decide(tunnel, "/home/user/dev/foo")).toEqual({
      kind: "open",
      uri: "vscode://vscode-remote/tunnel+cc-atlas/home/user/dev/foo",
    });
  });

  it("shows the device code while the login is pending", () => {
    expect(
      decide(
        enabled(
          report("awaiting_login", {
            device_code: "ABCD-1234",
            verification_url: "https://github.com/login/device",
          }),
        ),
      ),
    ).toEqual({
      kind: "device-code",
      deviceCode: "ABCD-1234",
      verificationUrl: "https://github.com/login/device",
    });
  });

  it("points at the enable action when no tunnel is enabled", () => {
    for (const tunnel of [off, disabled(report("running"))]) {
      expect(decide(tunnel)).toEqual({
        kind: "unavailable",
        reason: expect.stringContaining("machine section"),
      });
    }
  });

  it("says the state has not arrived rather than naming a gap it cannot see", () => {
    for (const tunnel of [undefined, null]) {
      expect(decide(tunnel)).toEqual({
        kind: "unavailable",
        reason: expect.stringContaining("hasn't arrived yet"),
      });
    }
  });

  it("names an unlinked Project rather than a missing tunnel", () => {
    expect(
      editorOpen({
        tunnel: undefined,
        machineLinked: false,
        machineConnected: false,
        absolutePath: null,
      }),
    ).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("linked to a Machine"),
    });
  });

  it("names a tunnel that is installing, failed, or reported off, and how to recover it", () => {
    expect(decide(enabled(report("installing")))).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("installing"),
    });
    expect(
      decide(enabled(report("failed", { error: "download failed: 503" }))),
    ).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("download failed: 503"),
    });
    expect(decide(enabled(report("failed", { error: "boom" })))).toMatchObject({
      reason: expect.stringContaining("retry"),
    });
    expect(decide(enabled(report("off")))).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("not running"),
    });
    expect(decide(enabled(report("off")))).toMatchObject({
      reason: expect.stringContaining("retry"),
    });
  });

  it("opens optimistically on a disconnected Machine, whatever its last report said", () => {
    for (const tunnel of [
      enabled(report("installing")),
      enabled(report("failed", { error: "download failed: 503" })),
      enabled(report("off")),
      enabled(report("running")),
      enabledUnreported,
    ]) {
      expect(decideDisconnected(tunnel)).toEqual({
        kind: "open",
        uri: "vscode://vscode-remote/tunnel+cc-atlas",
      });
    }
  });

  it("still shows a pending login while the Machine is disconnected", () => {
    expect(
      decideDisconnected(
        enabled(
          report("awaiting_login", {
            device_code: "ABCD-1234",
            verification_url: "https://github.com/login/device",
          }),
        ),
      ),
    ).toEqual({
      kind: "device-code",
      deviceCode: "ABCD-1234",
      verificationUrl: "https://github.com/login/device",
    });
  });

  it("keeps naming an unenabled tunnel while the Machine is disconnected", () => {
    expect(decideDisconnected(off)).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("Enable it"),
    });
  });

  it("returns exactly one of a URI and a modal, for every state", () => {
    const tunnels: Array<EditorTunnel | null | undefined> = [
      undefined,
      null,
      off,
      enabledUnreported,
      enabled(report("installing")),
      enabled(report("awaiting_login", { device_code: "A-1" })),
      enabled(report("running")),
      enabled(report("failed", { error: "boom" })),
      enabled(report("off")),
      disabled(report("running")),
      { enabled: true, name: "", report: null },
    ];
    for (const tunnel of tunnels) {
      for (const machineLinked of [true, false]) {
        for (const machineConnected of [true, false]) {
          const decision = editorOpen({
            tunnel,
            machineLinked,
            machineConnected,
            absolutePath: null,
          });
          const opensUri = decision.kind === "open";
          const showsModal =
            decision.kind === "device-code" || decision.kind === "unavailable";
          expect(opensUri).toBe(!showsModal);
        }
      }
    }
  });
});

describe("editorOpenForProject", () => {
  const PROJECT: EditorOpenProject = {
    id: FIXTURE_PROJECT_ID,
    machine_id: FIXTURE_MACHINE_ID,
  };

  it("reads the Machine's tunnel and the Project's expanded folder off the poll", () => {
    expect(
      editorOpenForProject({
        status: tunnelPoll({ tunnel: enabled(report("running")) }),
        project: PROJECT,
      }),
    ).toEqual({
      kind: "open",
      uri: "vscode://vscode-remote/tunnel+cc-atlas/home/user/dev/foo",
    });
  });

  it("carries the Machine's connection state, so a stale report cannot refuse ⌘O", () => {
    const tunnel = enabled(report("off"));
    expect(
      editorOpenForProject({ status: tunnelPoll({ tunnel }), project: PROJECT }),
    ).toMatchObject({ kind: "unavailable" });
    expect(
      editorOpenForProject({
        status: tunnelPoll({ tunnel, connected: false }),
        project: PROJECT,
      }),
    ).toMatchObject({ kind: "open" });
  });

  it("treats a Machine the poll carries no row for as not connected", () => {
    expect(
      editorOpenForProject({
        status: {
          ...tunnelPoll({ tunnel: enabled(report("off")) }),
          machines: {},
        },
        project: PROJECT,
      }),
    ).toMatchObject({ kind: "open" });
  });

  it("says the state has not arrived before the first poll lands", () => {
    expect(editorOpenForProject({ status: undefined, project: PROJECT })).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("hasn't arrived yet"),
    });
  });

  it("names an unlinked Project rather than a missing tunnel", () => {
    expect(
      editorOpenForProject({
        status: tunnelPoll({ tunnel: enabled(report("running")) }),
        project: { id: FIXTURE_PROJECT_ID, machine_id: null },
      }),
    ).toEqual({
      kind: "unavailable",
      reason: expect.stringContaining("linked to a Machine"),
    });
  });
});

describe("verificationUrlLabel", () => {
  it("drops the scheme and keeps the path", () => {
    expect(verificationUrlLabel("https://github.com/login/device")).toBe(
      "github.com/login/device",
    );
    expect(verificationUrlLabel("github.com/login/device")).toBe(
      "github.com/login/device",
    );
  });
});
