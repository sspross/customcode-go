import type { Locator, Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { openTheFirstTerminal } from "./support/terminal";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const TICKED_PROJECT = "notes";
const OTHER_PROJECT = "site";
const VARIABLE_NAME = "DEPLOY_TARGET";
const VARIABLE_VALUE = "staging";
const PRINT_THE_VARIABLE = `echo target-is-\${${VARIABLE_NAME}:-unset}-$((40+2))`;

type BufferOfLines = {
  length: number;
  getLine(y: number): { translateToString(trimRight: boolean): string } | undefined;
};
type PaneWithItsTerminal = { __terminal?: { buffer: { active: BufferOfLines } } };

function shownTerminal(page: Page): Locator {
  return page.getByTestId("terminal-pane").filter({ visible: true });
}

function terminalTextWithoutLineWraps(page: Page): Promise<string> {
  return shownTerminal(page).evaluate((pane) => {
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

function projectRow(page: Page, name: string): Locator {
  return page.getByTestId("project-row").filter({ hasText: name });
}

async function addProject(page: Page, name: string): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await expect(projectRow(page, name)).toBeVisible();
}

async function giveTheTickedProjectTheVariable(page: Page): Promise<void> {
  await page.getByTestId("open-rucksack").click();
  await page.getByTestId("rucksack-tab-environment").click();
  await page.getByTestId("env-new-variable").click();
  await page.getByTestId("env-edit-name").fill(VARIABLE_NAME);
  await page.getByTestId("env-edit-value").fill(VARIABLE_VALUE);
  await page.getByTestId("env-edit-save").click();
  await expect(page.getByTestId("env-edit-line")).toHaveCount(0);

  const reachSaved = page.waitForResponse(
    (response) =>
      response.request().method() === "PUT" &&
      new URL(response.url()).pathname.endsWith("/projects") &&
      response.ok(),
  );
  await page.getByLabel(`Give ${TICKED_PROJECT} the ${VARIABLE_NAME} variable`).click();
  await reachSaved;
}

async function printTheVariableInANewTerminalOf(
  page: Page,
  project: string,
): Promise<string> {
  await projectRow(page, project).click();
  await openTheFirstTerminal(page);
  await expect(shownTerminal(page)).toBeVisible();
  await shownTerminal(page).click();
  await page.keyboard.type(`${PRINT_THE_VARIABLE}\n`);
  await expect
    .poll(() => terminalTextWithoutLineWraps(page))
    .toMatch(/target-is-\w+-42/);
  return terminalTextWithoutLineWraps(page);
}

test("a variable ticked for one Project is set in its new Terminal and absent in another Project's", async ({
  page,
  server,
  machine,
}) => {
  await createAccount(page, server);
  await enrollAndConnect(page, machine);
  await addProject(page, TICKED_PROJECT);
  await addProject(page, OTHER_PROJECT);
  await giveTheTickedProjectTheVariable(page);

  const inTheTickedProject = await printTheVariableInANewTerminalOf(
    page,
    TICKED_PROJECT,
  );
  const inTheOtherProject = await printTheVariableInANewTerminalOf(page, OTHER_PROJECT);

  expect(inTheTickedProject).toContain(`target-is-${VARIABLE_VALUE}-42`);
  expect(inTheOtherProject).toContain("target-is-unset-42");
  expect(inTheOtherProject).not.toContain(VARIABLE_VALUE);
});
