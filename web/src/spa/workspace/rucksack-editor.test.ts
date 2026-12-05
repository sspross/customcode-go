import { describe, expect, it } from "vitest";
import type { EnvItem } from "@/api/types";
import { envErrorMessage, planEnvCommit } from "@/workspace/rucksack-editor";

const plain: EnvItem = {
  id: 1,
  name: "EDITOR",
  value: "vim",
  secret: false,
  project_ids: [],
};
const secret: EnvItem = {
  id: 2,
  name: "OPENAI_API_KEY",
  value: "",
  secret: true,
  project_ids: [],
};

describe("planEnvCommit — non-secret items", () => {
  it("does not commit an untouched item", () => {
    expect(
      planEnvCommit(plain, { name: "EDITOR", value: "vim", secret: false }),
    ).toEqual({
      commit: false,
    });
  });

  it("commits a changed value as a full replace", () => {
    expect(
      planEnvCommit(plain, { name: "EDITOR", value: "nano", secret: false }),
    ).toEqual({
      commit: true,
      draft: { name: "EDITOR", value: "nano", secret: false },
    });
  });

  it("commits a rename", () => {
    expect(
      planEnvCommit(plain, { name: "VISUAL", value: "vim", secret: false }),
    ).toEqual({ commit: true, draft: { name: "VISUAL", value: "vim", secret: false } });
  });

  it("commits an empty value (a deliberate blank is valid)", () => {
    expect(planEnvCommit(plain, { name: "EDITOR", value: "", secret: false })).toEqual({
      commit: true,
      draft: { name: "EDITOR", value: "", secret: false },
    });
  });

  it("turns a plaintext item into a secret carrying its known value", () => {
    expect(
      planEnvCommit(plain, { name: "EDITOR", value: "vim", secret: true }),
    ).toEqual({
      commit: true,
      draft: { name: "EDITOR", value: "vim", secret: true },
    });
  });
});

describe("planEnvCommit — secret items", () => {
  it("does not commit a secret left entirely untouched", () => {
    expect(
      planEnvCommit(secret, { name: "OPENAI_API_KEY", value: "", secret: true }),
    ).toEqual({ commit: false });
  });

  it("commits a re-typed secret value", () => {
    expect(
      planEnvCommit(secret, { name: "OPENAI_API_KEY", value: "sk-new", secret: true }),
    ).toEqual({
      commit: true,
      draft: { name: "OPENAI_API_KEY", value: "sk-new", secret: true },
    });
  });

  it("refuses to rename a secret without its value (a blank PUT would wipe it)", () => {
    const plan = planEnvCommit(secret, {
      name: "MOONSHOT_KEY",
      value: "",
      secret: true,
    });
    expect(plan.commit).toBe(false);
    expect(plan.error).toBeTruthy();
  });

  it("refuses to unmask a secret without re-entering its value", () => {
    const plan = planEnvCommit(secret, {
      name: "OPENAI_API_KEY",
      value: "",
      secret: false,
    });
    expect(plan.commit).toBe(false);
    expect(plan.error).toBeTruthy();
  });

  it("unmasks a secret when the value is re-entered", () => {
    expect(
      planEnvCommit(secret, { name: "OPENAI_API_KEY", value: "sk-old", secret: false }),
    ).toEqual({
      commit: true,
      draft: { name: "OPENAI_API_KEY", value: "sk-old", secret: false },
    });
  });
});

describe("planEnvCommit — the draft that creates", () => {
  it("commits a new variable as it stands", () => {
    expect(
      planEnvCommit(null, { name: "TZ", value: "Europe/Zurich", secret: false }),
    ).toEqual({
      commit: true,
      draft: { name: "TZ", value: "Europe/Zurich", secret: false },
    });
  });

  it("refuses a secret with no value: a masked blank reads back like a real key", () => {
    const plan = planEnvCommit(null, { name: "GH_TOKEN", value: "", secret: true });
    expect(plan.commit).toBe(false);
    expect(plan.error).toBeTruthy();
  });

  it("commits a new secret carrying its value", () => {
    expect(
      planEnvCommit(null, { name: "GH_TOKEN", value: "gh-1", secret: true }),
    ).toEqual({
      commit: true,
      draft: { name: "GH_TOKEN", value: "gh-1", secret: true },
    });
  });

  it("refuses a nameless row, created or edited", () => {
    expect(
      planEnvCommit(null, { name: "", value: "x", secret: false }).error,
    ).toBeTruthy();
    expect(
      planEnvCommit(plain, { name: "", value: "vim", secret: false }).error,
    ).toBeTruthy();
  });
});

describe("envErrorMessage", () => {
  it("reads a plain detail string (a reserved-name rejection)", () => {
    expect(envErrorMessage({ detail: "TERM is a reserved name" })).toBe(
      "TERM is a reserved name",
    );
  });

  it("joins a ninja 422 validation list", () => {
    expect(
      envErrorMessage({
        detail: [
          { loc: ["body", "name"], msg: "name is required" },
          { loc: ["body", "value"], msg: "value too long" },
        ],
      }),
    ).toBe("name is required; value too long");
  });

  it("reads a bare message field", () => {
    expect(envErrorMessage({ message: "network down" })).toBe("network down");
  });

  it("falls back for an unrecognized shape", () => {
    expect(envErrorMessage(null)).toMatch(/could not save/i);
    expect(envErrorMessage({})).toMatch(/could not save/i);
    expect(envErrorMessage({ detail: [] })).toMatch(/could not save/i);
  });
});
