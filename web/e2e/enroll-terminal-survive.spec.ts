import { existsSync } from "node:fs";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine, RunningOutpost } from "./support/machine";
import { enrollCommandFor, type RunningServer } from "./support/server";
import { openTheFirstTerminal } from "./support/terminal";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const PROJECT_NAME = "notes";
const FOREGROUND_COMMAND = "~/.customcode/outpost/outpost run";

type BufferOfLines = {
  length: number;
  getLine(y: number): { translateToString(trimRight: boolean): string } | undefined;
};
type PaneWithItsTerminal = { __terminal?: { buffer: { active: BufferOfLines } } };

function terminalText(page: Page): Promise<string> {
  return page.getByTestId("terminal-pane").evaluate((pane) => {
    const terminal = (pane as unknown as PaneWithItsTerminal).__terminal;
    if (!terminal) return "";
    const buffer = terminal.buffer.active;
    const lines: string[] = [];
    for (let y = 0; y < buffer.length; y++) {
      lines.push(buffer.getLine(y)?.translateToString(true) ?? "");
    }
    return lines.join("\n");
  });
}

async function expectInTerminal(page: Page, text: string): Promise<void> {
  await expect.poll(() => terminalText(page)).toContain(text);
}

async function typeLine(page: Page, line: string): Promise<void> {
  await page.getByTestId("terminal-pane").click();
  await page.keyboard.type(line);
  await page.keyboard.press("Enter");
}

class HeldBackOutput {
  constructor(
    private readonly machine: Machine,
    private readonly name: string,
  ) {}

  async typeInto(page: Page): Promise<void> {
    await typeLine(
      page,
      `echo ${this.name}-waits-$((1+1)); until [ -e ~/release-${this.name} ]; do sleep 0.1; done; echo ${this.name}-$((700+77)); touch ~/printed-${this.name}`,
    );
    await expectInTerminal(page, `${this.name}-waits-2`);
  }

  get text(): string {
    return `${this.name}-777`;
  }

  async releaseAndWaitUntilPrinted(): Promise<void> {
    await writeFile(join(this.machine.home, `release-${this.name}`), "");
    await expect
      .poll(() => existsSync(join(this.machine.home, `printed-${this.name}`)))
      .toBe(true);
  }
}

async function enrollWithThePrintedCommand(
  page: Page,
  machine: Machine,
): Promise<RunningOutpost> {
  await page.getByTestId("session-next-action").click();
  await page.getByLabel("Machine name").fill(MACHINE_NAME);
  await page.getByRole("button", { name: "Create" }).click();
  const command = (await page.getByTestId("install-command").textContent()) ?? "";

  const enrolling = await machine.run(command);
  expect(enrolling.stderr).toBe("");
  expect(enrolling.exitCode).toBe(0);
  expect(enrolling.stdout).toContain(`Enrolled this Machine as "${MACHINE_NAME}".`);
  expect(existsSync(machine.outpostConfig)).toBe(true);
  if (process.platform === "linux") {
    expect(enrolling.stdout).toContain(FOREGROUND_COMMAND);
    expect(await machine.serviceManagerCalls()).toEqual([
      "systemctl --user show-environment",
    ]);
  }
  await expect(page.getByTestId("enroll-waiting")).toBeVisible();

  const outpost = machine.startOutpostInTheForeground();
  await expect(page.getByTestId("enroll-connected")).toBeVisible();
  await expect(page.getByTestId("machine-connected-dot")).toHaveAttribute(
    "title",
    "Outpost connected",
  );
  return outpost;
}

async function openATerminalInANewProject(page: Page): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT_NAME);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await openTheFirstTerminal(page);
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

async function expectTheShellToAnswer(page: Page, word: string): Promise<void> {
  await typeLine(page, `echo ${word}-$((40+2))`);
  await expectInTerminal(page, `${word}-42`);
}

async function reopenTheProject(page: Page, server: RunningServer): Promise<void> {
  await page.goto(server.url);
  await page.getByTestId("project-row").getByText(PROJECT_NAME).click();
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

test("one command enrolls a Machine and its Terminal survives a closed tab and a server restart", async ({
  page,
  context,
  server,
  startServer,
  machine,
}) => {
  await createAccount(page, server);
  const outpost = await enrollWithThePrintedCommand(page, machine);
  await openATerminalInANewProject(page);
  await expectTheShellToAnswer(page, "typed");
  await typeLine(page, "survivor=$((1200+34))");

  const whileNobodyLooked = new HeldBackOutput(machine, "unwatched");
  await whileNobodyLooked.typeInto(page);
  await page.close();
  await whileNobodyLooked.releaseAndWaitUntilPrinted();
  const reopened = await context.newPage();
  await reopenTheProject(reopened, server);
  await expectInTerminal(reopened, whileNobodyLooked.text);

  const duringTheRestart = new HeldBackOutput(machine, "restarting");
  await duringTheRestart.typeInto(reopened);
  await server.stop();
  await expect.poll(() => outpost.logged(/msg=disconnected/).length).toBe(1);
  await duringTheRestart.releaseAndWaitUntilPrinted();
  await startServer({ port: server.port });

  await expectInTerminal(reopened, duringTheRestart.text);
  await typeLine(reopened, "echo same-shell-$survivor");
  await expectInTerminal(reopened, "same-shell-1234");
});

test("a Terminal survives its Outpost socket being cut while the server keeps running", async ({
  page,
  startServer,
  relay,
  machine,
}) => {
  const server = await startServer({ url: relay.url });
  relay.forwardTo(server.port);
  await createAccount(page, server);
  const outpost = await enrollWithThePrintedCommand(page, machine);
  await openATerminalInANewProject(page);
  await expectTheShellToAnswer(page, "typed");
  await typeLine(page, "survivor=$((1200+34))");

  const duringTheOutage = new HeldBackOutput(machine, "cut-off");
  await duringTheOutage.typeInto(page);
  relay.cutOutpostsOff();
  await expect.poll(() => outpost.logged(/msg=disconnected/).length).toBe(1);
  await expect(page.getByTestId("terminal-unreachable")).toBeVisible();
  await duringTheOutage.releaseAndWaitUntilPrinted();
  relay.letOutpostsBackIn();

  await expectInTerminal(page, duringTheOutage.text);
  await expect(page.getByTestId("terminal-unreachable")).toHaveCount(0);
  await typeLine(page, "echo same-shell-$survivor");
  await expectInTerminal(page, "same-shell-1234");
});

test("the command printed by enroll-command connects a Machine to the running server", async ({
  page,
  server,
  machine,
}) => {
  await createAccount(page, server);
  const command = await enrollCommandFor(server, "vm");
  expect(command).toContain(
    `sh -c "$script" install.sh --token "$2" --url "$1"' enroll ${server.url} `,
  );

  const enrolling = await machine.run(command);
  expect(enrolling.exitCode).toBe(0);
  expect(enrolling.stdout).toContain('Enrolled this Machine as "vm".');
  machine.startOutpostInTheForeground();

  const row = page.getByTestId("machine-row").filter({ hasText: "vm" });
  await expect(row.getByTestId("machine-connected-dot")).toHaveAttribute(
    "title",
    "Outpost connected",
  );
});
