// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EditorTunnel } from "@/api/types";
import { OUTBOUND_DOCS_URL } from "@/lib/docs";
import { tunnelReport } from "@/workspace/editor-tunnel-fixture";
import { EditorTunnelRows } from "@/workspace/machine-rows";

const OFF: EditorTunnel = { enabled: false, name: "", report: null };

function renderRows(tunnel: EditorTunnel | undefined, connected = true) {
  const onEnable = vi.fn();
  const view = render(
    <EditorTunnelRows
      tunnel={tunnel}
      connected={connected}
      showState
      onEnable={onEnable}
      onRestart={vi.fn()}
      onDisable={vi.fn()}
    />,
  );
  return { view, onEnable };
}

afterEach(cleanup);

describe("the editor tunnel's download disclosure", () => {
  it("states beside the enable control that enabling fetches Microsoft's code CLI", () => {
    const { view, onEnable } = renderRows(OFF);

    const disclosure = view.getByTestId("machine-tunnel-disclosure");
    expect(disclosure.textContent).toContain(
      "Enabling downloads Microsoft's code CLI to this Machine",
    );
    expect(disclosure.textContent).toContain("update.code.visualstudio.com");
    expect(disclosure.querySelector("code")?.textContent).toBe("code");
    expect(view.getByTestId("machine-tunnel-enable")).toBeTruthy();
    expect(onEnable).not.toHaveBeenCalled();
  });

  it("comes before the enable control in the document", () => {
    const { view } = renderRows(OFF);

    const disclosure = view.getByTestId("machine-tunnel-disclosure");
    const enable = view.getByTestId("machine-tunnel-enable");
    expect(
      disclosure.compareDocumentPosition(enable) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("links the list of outbound connections in a new tab", () => {
    const { view } = renderRows(OFF);

    const links = view.getByTestId("machine-tunnel-disclosure").querySelectorAll("a");
    expect(links.length).toBe(1);
    expect(links[0].getAttribute("href")).toBe(OUTBOUND_DOCS_URL);
    expect(links[0].getAttribute("target")).toBe("_blank");
    expect(links[0].getAttribute("rel")).toBe("noreferrer");
  });

  it("stands while the Outpost is disconnected and enable is inert", () => {
    const { view, onEnable } = renderRows(OFF, false);

    expect(view.getByTestId("machine-tunnel-disclosure")).toBeTruthy();
    fireEvent.click(view.getByTestId("machine-tunnel-enable"));
    expect(onEnable).not.toHaveBeenCalled();
  });

  it("stands on an off tunnel the Outpost reported", () => {
    const { view } = renderRows({
      enabled: false,
      name: "",
      report: tunnelReport("off"),
    });

    expect(view.getByTestId("machine-tunnel-disclosure")).toBeTruthy();
  });

  it("is gone once the tunnel is enabled", () => {
    for (const state of ["installing", "awaiting_login", "running", "failed", "off"]) {
      const { view } = renderRows({
        enabled: true,
        name: "cc-laptop",
        report: tunnelReport(state),
      });

      expect(view.queryByTestId("machine-tunnel-disclosure")).toBeNull();
      cleanup();
    }
  });

  it("is absent while the tunnel's state has not arrived, as enable is", () => {
    const { view } = renderRows(undefined);

    expect(view.queryByTestId("machine-tunnel-disclosure")).toBeNull();
    expect(view.queryByTestId("machine-tunnel-enable")).toBeNull();
  });
});

describe("the editor tunnel's device code", () => {
  it("shows the code and the verification URL while awaiting login", () => {
    const { view } = renderRows({
      enabled: true,
      name: "cc-laptop",
      report: tunnelReport("awaiting_login", {
        device_code: "ABCD-1234",
        verification_url: "https://github.com/login/device",
      }),
    });

    const login = view.getByTestId("machine-tunnel-login");
    expect(login.querySelector("code")?.textContent).toBe("ABCD-1234");
    const link = login.querySelector("a");
    expect(link?.getAttribute("href")).toBe("https://github.com/login/device");
    expect(link?.textContent).toBe("github.com/login/device");
  });
});
