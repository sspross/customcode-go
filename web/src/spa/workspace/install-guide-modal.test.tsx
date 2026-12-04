// @vitest-environment jsdom

import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { InstallGuideModal } from "@/workspace/install-guide-modal";
import { AGENT_TOOL_FIELDS } from "@/workspace/machine-status";

const NPM_INSTALLABLE = AGENT_TOOL_FIELDS.filter((tool) => tool !== "antigravity");

afterEach(cleanup);

function installCommands(): string[] {
  const options = within(screen.getByTestId("install-guide")).getAllByRole("code");
  return options.map((option) => option.textContent ?? "");
}

describe("a Harness install guide", () => {
  for (const tool of NPM_INSTALLABLE) {
    it(`offers ${tool} the curl installer first and npm as the alternative`, () => {
      render(<InstallGuideModal tool={tool} onClose={() => {}} />);

      const [recommended, alternative, ...rest] = installCommands();
      expect(recommended).toMatch(/^curl -fsSL https:\/\/\S+ \| (sh|bash)$/);
      expect(alternative).toMatch(/^npm i -g --prefix ~\/\.local /);
      expect(rest).toEqual([]);

      expect(screen.getByTestId(`copy-${tool}`)).toBeTruthy();
    });
  }
});

describe("pi's guide", () => {
  it("pipes the installer to sh, the shell upstream's script is written for", () => {
    render(<InstallGuideModal tool="pi" onClose={() => {}} />);
    expect(installCommands()[0]).toBe("curl -fsSL https://pi.dev/install.sh | sh");
  });

  it("keeps --ignore-scripts on the npm alternative, note intact", () => {
    render(<InstallGuideModal tool="pi" onClose={() => {}} />);
    expect(installCommands()[1]).toContain("--ignore-scripts");
    expect(
      screen.getByText(/--ignore-scripts is upstream's own recommendation/),
    ).toBeTruthy();
  });
});

describe("antigravity's guide", () => {
  it("installs agy with the official script and nothing else", () => {
    render(<InstallGuideModal tool="antigravity" onClose={() => {}} />);
    expect(installCommands()).toEqual([
      "curl -fsSL https://antigravity.google/cli/install.sh | bash",
    ]);
    expect(screen.getByText("Install agy")).toBeTruthy();
  });

  it("signs in by running agy, with the pasted code a remote Machine needs", () => {
    render(<InstallGuideModal tool="antigravity" onClose={() => {}} />);
    expect(screen.getByTestId("copy-agy")).toBeTruthy();
    expect(screen.getByText(/customcode Terminal/)).toBeTruthy();
    expect(screen.getByText(/paste the code/)).toBeTruthy();
  });
});

describe("codex's guide", () => {
  it("logs in with a device code, since the Machine's localhost callback cannot be reached", () => {
    render(<InstallGuideModal tool="codex" onClose={() => {}} />);
    const commands = screen.getAllByRole("code").map((node) => node.textContent);
    expect(commands).toContain("codex login --device-auth");
    expect(screen.getByTestId("copy-codex")).toBeTruthy();
    expect(screen.getByText(/customcode Terminal/)).toBeTruthy();
    expect(screen.getByText(/account or workspace settings/)).toBeTruthy();
  });
});

describe("the login hints of Codex and Antigravity", () => {
  for (const tool of ["codex", "antigravity"] as const) {
    it(`words the browserless case of ${tool} as a condition, not as a fact`, () => {
      render(<InstallGuideModal tool={tool} onClose={() => {}} />);
      const guide = screen.getByTestId("install-guide").textContent ?? "";
      expect(guide).toContain("If this Machine has no browser");
      expect(guide).not.toContain("The Machine has no browser");
      expect(guide).not.toContain("which your browser cannot reach from here");
    });
  }
});
