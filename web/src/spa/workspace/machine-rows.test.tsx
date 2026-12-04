// @vitest-environment jsdom

import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Outpost } from "@/api/types";
import {
  ConnectionRow,
  OutpostHashRows,
  OutpostRow,
  OutpostUpgradeFailureRow,
} from "@/workspace/machine-rows";
import type { MachineLive } from "@/workspace/machine-status";

const RUNNING_HASH = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08";
const OFFERED_HASH = "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae";

const reported: Outpost = {
  state: "current",
  version: "1.4.0",
  os: "linux",
  arch: "arm64",
  hash: RUNNING_HASH,
  offered_hash: OFFERED_HASH,
  reenroll_needed: false,
};

function live(outpost: Outpost, connected = true): MachineLive {
  return { connected, rtt_ms: 12, outpost, tools: null };
}

const noop = () => {};

afterEach(cleanup);

describe("the outpost row", () => {
  it("reads current with the version the Outpost reported", () => {
    const { getByTestId } = render(
      <OutpostRow live={live(reported)} onUpgrade={noop} />,
    );

    expect(getByTestId("machine-outpost").textContent).toBe("current · 1.4.0");
  });

  it("reads outdated on the server's verdict, whatever the two hashes say", () => {
    const outdated: Outpost = {
      ...reported,
      state: "outdated",
      version: "1.3.9",
      offered_hash: RUNNING_HASH,
      reenroll_needed: false,
    };
    const { getByTestId } = render(
      <OutpostRow live={live(outdated)} onUpgrade={noop} />,
    );

    expect(getByTestId("machine-outpost").textContent).toBe("outdated · 1.3.9");
  });

  it("reads current although the two hashes differ", () => {
    const { getByTestId } = render(
      <OutpostRow live={live(reported)} onUpgrade={noop} />,
    );

    expect(getByTestId("machine-outpost").textContent).toContain("current");
  });

  it("reads outdated without a version for an Outpost that reported none", () => {
    const silent: Outpost = {
      state: "outdated",
      version: "",
      os: "",
      arch: "",
      hash: "",
      offered_hash: "",
      reenroll_needed: false,
    };
    const { getByTestId } = render(<OutpostRow live={live(silent)} onUpgrade={noop} />);

    expect(getByTestId("machine-outpost").textContent).toBe("outdated");
  });

  it("reads unknown before the first report", () => {
    const never: Outpost = { ...reported, state: "unknown", version: "" };
    const { getByTestId } = render(
      <OutpostRow live={live(never, false)} onUpgrade={noop} />,
    );

    expect(getByTestId("machine-outpost").textContent).toBe("unknown");
  });

  it("reads unknown while the Machine list has not loaded", () => {
    const { getByTestId } = render(<OutpostRow live={null} onUpgrade={noop} />);

    expect(getByTestId("machine-outpost").textContent).toBe("unknown");
  });

  it("names no Python script in any of its texts", () => {
    const outdated: Outpost = { ...reported, state: "outdated", version: "1.3.9" };
    const { container } = render(<OutpostRow live={live(outdated)} onUpgrade={noop} />);

    expect(container.innerHTML).not.toContain("outpost.py");
  });
});

describe("the outpost hash rows", () => {
  it("show the running binary's hash beside the hash of the build for its platform", () => {
    const { getByTestId } = render(<OutpostHashRows live={live(reported)} />);

    expect(getByTestId("machine-outpost-hash").textContent).toBe(RUNNING_HASH);
    expect(getByTestId("machine-outpost-offered-hash").textContent).toBe(OFFERED_HASH);
    expect(getByTestId("machine-outpost-platform").textContent).toBe("linux/arm64");
  });

  it("show a dash for each hash that is not known", () => {
    const silent: Outpost = {
      ...reported,
      os: "",
      arch: "",
      hash: "",
      offered_hash: "",
      reenroll_needed: false,
    };
    const { getByTestId } = render(<OutpostHashRows live={live(silent)} />);

    expect(getByTestId("machine-outpost-hash").textContent).toBe("—");
    expect(getByTestId("machine-outpost-offered-hash").textContent).toBe("—");
    expect(getByTestId("machine-outpost-platform").textContent).toBe("—");
  });
});

describe("the connection row", () => {
  it("says re-enroll for a Machine that was offline during a URL change", () => {
    const missedTheChange: Outpost = { ...reported, reenroll_needed: true };

    const { getByTestId } = render(
      <ConnectionRow machine={null} live={live(missedTheChange, false)} />,
    );

    expect(getByTestId("machine-connection").textContent).toBe(
      "disconnected · re-enroll",
    );
    expect(getByTestId("machine-reenroll-needed").getAttribute("title")).toContain(
      "URL changed while this Machine was offline",
    );
  });

  it("says nothing about re-enrolling for any other disconnected Machine", () => {
    const { getByTestId, queryByTestId } = render(
      <ConnectionRow machine={null} live={live(reported, false)} />,
    );

    expect(getByTestId("machine-connection").textContent).toBe("disconnected");
    expect(queryByTestId("machine-reenroll-needed")).toBeNull();
  });
});

describe("the failed upgrade row", () => {
  it("shows the version and the Outpost's own error text", () => {
    const { getByTestId } = render(
      <OutpostUpgradeFailureRow
        failure={{ version: "1.5.0", error: "the self-test of the new build failed" }}
      />,
    );
    expect(getByTestId("machine-upgrade-failure").textContent).toBe(
      "upgrade to 1.5.0 failed: the self-test of the new build failed",
    );
  });

  it("renders nothing without a reported failure", () => {
    const { container } = render(<OutpostUpgradeFailureRow failure={undefined} />);
    expect(container.textContent).toBe("");
  });
});
