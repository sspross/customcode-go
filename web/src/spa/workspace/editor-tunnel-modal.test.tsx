// @vitest-environment jsdom

import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EditorTunnel } from "@/api/types";
import type { EditorOpenProject } from "@/workspace/editor-tunnel";
import {
  FIXTURE_MACHINE_ID,
  FIXTURE_PROJECT_ID,
  tunnelPoll,
  tunnelReport,
} from "@/workspace/editor-tunnel-fixture";
import { EditorTunnelModal } from "@/workspace/editor-tunnel-modal";

const PROJECT: EditorOpenProject = {
  id: FIXTURE_PROJECT_ID,
  machine_id: FIXTURE_MACHINE_ID,
};

const awaitingLogin = (deviceCode: string): EditorTunnel => ({
  enabled: true,
  name: "cc-atlas",
  report: tunnelReport("awaiting_login", {
    device_code: deviceCode,
    verification_url: "https://github.com/login/device",
  }),
});

const running: EditorTunnel = {
  enabled: true,
  name: "cc-atlas",
  report: tunnelReport("running"),
};

const failed: EditorTunnel = {
  enabled: true,
  name: "cc-atlas",
  report: tunnelReport("failed", { error: "download failed: 503" }),
};

afterEach(cleanup);

describe("the ⌘O modal", () => {
  it("follows the tunnel from a pending login to Open, without being reopened", () => {
    const onOpen = vi.fn();
    const view = render(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: awaitingLogin("ABCD-1234") })}
        onOpen={onOpen}
        onClose={vi.fn()}
      />,
    );

    expect(view.getByTestId("editor-tunnel-device-code").textContent).toContain(
      "ABCD-1234",
    );
    expect(view.queryByTestId("editor-tunnel-open")).toBeNull();

    view.rerender(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: awaitingLogin("WXYZ-9876") })}
        onOpen={onOpen}
        onClose={vi.fn()}
      />,
    );
    expect(view.getByTestId("editor-tunnel-device-code").textContent).toContain(
      "WXYZ-9876",
    );

    view.rerender(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: running })}
        onOpen={onOpen}
        onClose={vi.fn()}
      />,
    );
    expect(view.queryByTestId("editor-tunnel-device-code")).toBeNull();
    expect(view.getByTestId("editor-tunnel-ready")).toBeTruthy();

    fireEvent.click(view.getByTestId("editor-tunnel-open"));
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(onOpen.mock.calls[0][0]).toBe(
      "vscode://vscode-remote/tunnel+cc-atlas/home/user/dev/foo",
    );
  });

  it("never opens on its own: the tunnel comes up, the user still clicks", () => {
    const onOpen = vi.fn();
    render(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: running })}
        onOpen={onOpen}
        onClose={vi.fn()}
      />,
    );

    expect(onOpen).not.toHaveBeenCalled();
  });

  it("offers Open on a disconnected Machine whose last report was a failure", () => {
    const view = render(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: failed, connected: false })}
        onOpen={vi.fn()}
        onClose={vi.fn()}
      />,
    );

    expect(view.getByTestId("editor-tunnel-open")).toBeTruthy();
    expect(view.queryByTestId("editor-tunnel-reason")).toBeNull();
  });

  it("names the reason, and its recovery action, when there is nothing to open", () => {
    const view = render(
      <EditorTunnelModal
        project={PROJECT}
        status={tunnelPoll({ tunnel: failed })}
        onOpen={vi.fn()}
        onClose={vi.fn()}
      />,
    );

    const reason = view.getByTestId("editor-tunnel-reason").textContent ?? "";
    expect(reason).toContain("download failed: 503");
    expect(reason).toContain("retry");
    expect(view.queryByTestId("editor-tunnel-open")).toBeNull();
  });
});
