import { describe, expect, it } from "vitest";
import type { Outpost } from "@/api/types";
import { terminalOffer } from "@/workspace/terminal-offer";

const CURRENT: Outpost = {
  state: "current",
  version: "0.3.0",
  os: "linux",
  arch: "arm64",
  hash: "ab12",
  offered_hash: "ab12",
  reenroll_needed: false,
};
const OUTDATED: Outpost = { ...CURRENT, state: "outdated", version: "0.2.0" };
const NOT_YET_SENTENCE =
  "This Machine has not reported an applied Config Dir yet. The reconcile runs when its Outpost connects; if its Outpost row reads outdated, press Upgrade.";
const FIT = { verdict: "fit", refusal: null } as const;
const NOT_YET = { verdict: "not_yet", refusal: NOT_YET_SENTENCE } as const;
const UNFIT = {
  verdict: "unfit",
  refusal: "This Machine's Config Dir did not land. Pi: disk full",
} as const;

describe("terminalOffer", () => {
  it("offers a Terminal on a Machine the server reads as fit", () => {
    expect(terminalOffer("laptop", { fitness: FIT, outpost: CURRENT }, null)).toEqual({
      kind: "open",
    });
  });

  it("offers a Terminal while nothing is known about the Machine yet", () => {
    expect(terminalOffer("laptop", null, undefined)).toEqual({ kind: "open" });
  });

  it("waits, naming the Machine, while its Config Dir applies are pending", () => {
    expect(
      terminalOffer("laptop", { fitness: NOT_YET, outpost: CURRENT }, null),
    ).toEqual({ kind: "applying", notice: "laptop is applying its config" });
  });

  it("names the upgrade when an outdated Outpost is why nothing applies", () => {
    expect(
      terminalOffer("laptop", { fitness: NOT_YET, outpost: OUTDATED }, null),
    ).toEqual({
      kind: "outdated",
      notice:
        "laptop's Outpost is outdated. Its config applies once it is upgraded on the Machine's page.",
    });
  });

  it("shows the server's own sentence after a failed apply", () => {
    expect(terminalOffer("laptop", { fitness: UNFIT, outpost: CURRENT }, null)).toEqual(
      {
        kind: "failed",
        notice: "This Machine's Config Dir did not land. Pi: disk full",
      },
    );
  });

  it("reads the status poll's verdict before the Machine list's older one", () => {
    expect(
      terminalOffer(
        "laptop",
        { fitness: NOT_YET, outpost: CURRENT },
        { fitness: FIT, outpost: CURRENT },
      ),
    ).toEqual({ kind: "open" });
  });
});
