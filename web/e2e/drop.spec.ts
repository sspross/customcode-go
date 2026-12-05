import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { openTheFirstTerminal } from "./support/terminal";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const PROJECT_NAME = "notes";
const DROP_DIRECTORY_UNDER_HOME = "dropped";
const DROPPED_NAME = "Field Notes.TXT";
const DROPPED_CONTENT = "the dropped file holds 4711\n";
const STAMPED_REMOTE_NAME = /^\d{8}-\d{6}-[0-9a-f]{6}-field-notes\.txt$/;

type BufferOfLines = {
  length: number;
  getLine(y: number): { translateToString(trimRight: boolean): string } | undefined;
};
type PaneWithItsTerminal = { __terminal?: { buffer: { active: BufferOfLines } } };

function terminalTextWithoutLineWraps(page: Page): Promise<string> {
  return page.getByTestId("terminal-pane").evaluate((pane) => {
    const terminal = (pane as unknown as PaneWithItsTerminal).__terminal;
    if (!terminal) return "";
    const buffer = terminal.buffer.active;
    let text = "";
    for (let y = 0; y < buffer.length; y++) {
      text += buffer.getLine(y)?.translateToString(true) ?? "";
    }
    return text;
  });
}

async function enrollAndConnect(page: Page, machine: Machine): Promise<void> {
  await page.getByTestId("session-next-action").click();
  await page.getByLabel("Machine name").fill(MACHINE_NAME);
  await page.getByRole("button", { name: "Create" }).click();
  const command = (await page.getByTestId("install-command").textContent()) ?? "";
  const enrolling = await machine.run(command);
  expect(enrolling.stderr).toBe("");
  expect(enrolling.exitCode).toBe(0);
  machine.startOutpostInTheForeground();
  await expect(page.getByTestId("enroll-connected")).toBeVisible();
}

async function openATerminalInANewProject(page: Page): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT_NAME);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await openTheFirstTerminal(page);
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

async function typeAtThePrompt(page: Page, text: string): Promise<void> {
  await page.getByTestId("terminal-pane").click();
  await page.keyboard.type(text);
}

async function dropAFileOntoTheTerminal(page: Page): Promise<void> {
  const dragged = await page.evaluateHandle(
    ({ name, content }) => {
      const transfer = new DataTransfer();
      transfer.items.add(new File([content], name, { type: "text/plain" }));
      return transfer;
    },
    { name: DROPPED_NAME, content: DROPPED_CONTENT },
  );
  const pane = page.getByTestId("terminal-pane");
  await pane.dispatchEvent("dragover", { dataTransfer: dragged });
  await expect(page.getByTestId("terminal-drop-hint")).toBeVisible();
  await pane.dispatchEvent("drop", { dataTransfer: dragged });
}

function filesDroppedOnto(machine: Machine): string[] {
  try {
    return readdirSync(join(machine.home, DROP_DIRECTORY_UNDER_HOME));
  } catch {
    return [];
  }
}

test("a file dropped onto a Terminal lands on the Machine and its path waits at the prompt", async ({
  page,
  startServer,
  machine,
}) => {
  const server = await startServer({
    dropDirectory: `~/${DROP_DIRECTORY_UNDER_HOME}`,
  });
  await createAccount(page, server);
  await enrollAndConnect(page, machine);
  await openATerminalInANewProject(page);
  await typeAtThePrompt(page, "echo ready-$((40+2))\n");
  await expect.poll(() => terminalTextWithoutLineWraps(page)).toContain("ready-42");

  await typeAtThePrompt(page, "cat ");
  await dropAFileOntoTheTerminal(page);

  await expect.poll(() => filesDroppedOnto(machine)).toHaveLength(1);
  const [remoteName] = filesDroppedOnto(machine);
  expect(remoteName).toMatch(STAMPED_REMOTE_NAME);
  const landedPath = join(machine.home, DROP_DIRECTORY_UNDER_HOME, remoteName);
  expect(readFileSync(landedPath, "utf8")).toBe(DROPPED_CONTENT);
  await expect
    .poll(() => terminalTextWithoutLineWraps(page))
    .toContain(`cat ${landedPath}`);
  expect(await terminalTextWithoutLineWraps(page)).not.toContain(
    DROPPED_CONTENT.trim(),
  );

  await typeAtThePrompt(page, "/dev/null\n");

  await expect
    .poll(() => terminalTextWithoutLineWraps(page))
    .toContain(DROPPED_CONTENT.trim());
  expect(await terminalTextWithoutLineWraps(page)).not.toContain("No such file");
});
