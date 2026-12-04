import type { ReactNode } from "react";
import { CommandRow } from "@/components/ui/command-row";
import type { ToolField } from "@/workspace/machine-status";
import { Modal } from "@/workspace/modal";

export type InstallTool = ToolField;

interface InstallGuide {
  title: string;
  intro: string;
  install: { label: string; command: string; note?: ReactNode }[];
  auth: { commands: { label: string; command: string }[]; hint: ReactNode };
}

const GUIDES: Record<InstallTool, InstallGuide> = {
  claude: {
    title: "Install claude",
    intro:
      "customcode carries Claude Code's config, never the CLI itself — install it once on this Machine:",
    install: [
      { label: "install", command: "curl -fsSL https://claude.ai/install.sh | bash" },
      {
        label: "or via npm",
        command: "npm i -g --prefix ~/.local @anthropic-ai/claude-code",
      },
    ],
    auth: {
      commands: [{ label: "then", command: "claude" }],
      hint: (
        <>
          Run <code className="text-mid">claude</code> once on this Machine and use{" "}
          <code className="text-mid">/login</code> — auth is machine-local, stored on
          the Machine, never held by customcode.
        </>
      ),
    },
  },
  pi: {
    title: "Install pi",
    intro:
      "customcode carries Pi's config, never the CLI itself. Install it once on this Machine:",
    install: [
      { label: "install", command: "curl -fsSL https://pi.dev/install.sh | sh" },
      {
        label: "or via npm",
        command:
          "npm i -g --prefix ~/.local --ignore-scripts @earendil-works/pi-coding-agent",
        note: (
          <span className="text-[10px] text-dim">
            --ignore-scripts is upstream's own recommendation: pi needs no install
            scripts
          </span>
        ),
      },
    ],
    auth: {
      commands: [{ label: "then", command: "pi" }],
      hint: (
        <>
          Run <code className="text-mid">pi</code> once on this Machine and use{" "}
          <code className="text-mid">/login</code> to pick a provider (or export an API
          key in its shell first). Auth is machine-local, stored on the Machine, never
          held by customcode.
        </>
      ),
    },
  },
  opencode: {
    title: "Install opencode",
    intro:
      "customcode carries opencode's config, never the CLI itself. Install it once on this Machine:",
    install: [
      { label: "install", command: "curl -fsSL https://opencode.ai/install | bash" },
      { label: "or via npm", command: "npm i -g --prefix ~/.local opencode-ai" },
    ],
    auth: {
      commands: [{ label: "then", command: "opencode auth login" }],
      hint: (
        <>
          Run <code className="text-mid">opencode auth login</code> once on this Machine
          to pick a provider (or export an API key in its shell first). Auth is
          machine-local, stored on the Machine, never held by customcode.
        </>
      ),
    },
  },
  codex: {
    title: "Install codex",
    intro:
      "customcode carries Codex's config, never the CLI itself. Install it once on this Machine:",
    install: [
      {
        label: "install",
        command: "curl -fsSL https://chatgpt.com/codex/install.sh | sh",
      },
      { label: "or via npm", command: "npm i -g --prefix ~/.local @openai/codex" },
    ],
    auth: {
      commands: [{ label: "then", command: "codex login --device-auth" }],
      hint: (
        <>
          Run it in a customcode Terminal on this Machine, so the credentials land in
          the carried <code className="text-mid">CODEX_HOME</code>.{" "}
          <code className="text-mid">--device-auth</code> because plain{" "}
          <code className="text-mid">codex login</code> returns through the Machine's
          own localhost, which your browser cannot reach from here; the device flow
          prints a code you enter on any device. It may need enabling in your ChatGPT
          account or workspace settings. Auth is machine-local, stored on the Machine,
          never held by customcode.
        </>
      ),
    },
  },
  antigravity: {
    title: "Install agy",
    intro:
      "customcode carries Antigravity's config, never the CLI itself. Install it once on this Machine:",
    install: [
      {
        label: "install",
        command: "curl -fsSL https://antigravity.google/cli/install.sh | bash",
      },
    ],
    auth: {
      commands: [{ label: "then", command: "agy" }],
      hint: (
        <>
          Run <code className="text-mid">agy</code> once in a customcode Terminal on
          this Machine and sign in with Google. The Machine has no browser of its own,
          so agy prints a URL: open it on any device, sign in, and paste the code it
          shows back into the Terminal. Auth is machine-local, stored on the Machine,
          never held by customcode.
        </>
      ),
    },
  },
  gh: {
    title: "Install gh",
    intro: "Install the GitHub CLI on this Machine (cli.github.com):",
    install: [
      { label: "homebrew", command: "brew install gh" },
      {
        label: "debian / ubuntu",
        command: "sudo apt update && sudo apt install gh",
        note: (
          <span className="text-[10px] text-dim">
            add GitHub's apt repo first per the steps at cli.github.com
          </span>
        ),
      },
    ],
    auth: {
      commands: [
        { label: "then", command: "gh auth login" },
        { label: "and", command: "gh auth setup-git" },
        {
          label: "optional",
          command:
            'git config --global url."https://github.com/".insteadOf git@github.com:',
        },
      ],
      hint: (
        <>
          Authenticate once on this Machine, then wire git to it:{" "}
          <code className="text-mid">setup-git</code> points git's credential helper at
          gh, so plain <code className="text-mid">git clone</code> /{" "}
          <code className="text-mid">git push</code> over HTTPS use the gh token.
          Machines have no GitHub ssh key — use HTTPS remotes; the optional rewrite
          makes pasted <code className="text-mid">git@github.com:</code> URLs clone over
          HTTPS too.
        </>
      ),
    },
  },
};

export function InstallGuideModal({
  tool,
  onClose,
}: {
  tool: InstallTool;
  onClose: () => void;
}) {
  const guide = GUIDES[tool];
  return (
    <Modal title={guide.title} onClose={onClose} widthClass="w-[560px]">
      <p className="text-[11px] leading-relaxed text-dim">{guide.intro}</p>
      <div className="flex flex-col gap-2.5" data-testid="install-guide">
        {guide.install.map((option) => (
          <CommandRow
            key={option.command}
            label={option.label}
            command={option.command}
            note={option.note}
          />
        ))}
      </div>

      <p className="text-[11px] leading-relaxed text-dim">{guide.auth.hint}</p>
      {guide.auth.commands.map((step) => (
        <CommandRow key={step.command} label={step.label} command={step.command} />
      ))}

      <p className="text-[10px] leading-relaxed text-faint">
        This check refreshes when the Outpost reconnects.
      </p>
    </Modal>
  );
}
