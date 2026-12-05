import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import type { RunningServer } from "./support/server";
import { openTheFirstTerminal } from "./support/terminal";
import { tokenOfTheOnlyTerminal } from "./support/terminal-token";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const PROJECT_NAME = "notes";
const TERMINAL_TOKEN_HEADER = "X-Customcode-Terminal";
const TODO_FROM_THE_AGENT = "Check the field report 4711";
const PROMPT_FROM_THE_AGENT = "Summarise the open branch";
const CREATED = 201;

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

async function createAsTheAgent(
  server: RunningServer,
  token: string,
  item: { type: "todo" | "prompt"; title: string; body?: string; scope?: "global" },
): Promise<number> {
  const answer = await fetch(`${server.url}/api/notebook`, {
    method: "POST",
    headers: { "Content-Type": "application/json", [TERMINAL_TOKEN_HEADER]: token },
    body: JSON.stringify(item),
  });
  return answer.status;
}

test("an item an agent creates with its terminal token appears in the open Notebook without a reload", async ({
  page,
  server,
  machine,
}) => {
  await createAccount(page, server);
  await enrollAndConnect(page, machine);
  await openATerminalInANewProject(page);
  await page.getByRole("button", { name: "Toggle the Notebook" }).click();
  const ofTheProject = page.getByTestId("notebook-project-section");
  const global = page.getByTestId("notebook-global-section");
  await expect(ofTheProject).toBeVisible();
  await expect(page.getByTestId("notebook-todo")).toHaveCount(0);
  const token = tokenOfTheOnlyTerminal(server.dataDirectory) ?? "";
  expect(token).toMatch(/^[0-9a-f]{64}$/);
  let documentsLoaded = 0;
  page.on("load", () => {
    documentsLoaded += 1;
  });

  await expect
    .poll(() =>
      createAsTheAgent(server, token, { type: "todo", title: TODO_FROM_THE_AGENT }),
    )
    .toBe(CREATED);

  await expect(ofTheProject.getByTestId("notebook-todo").first()).toContainText(
    TODO_FROM_THE_AGENT,
  );
  await expect(global.getByTestId("notebook-todo")).toHaveCount(0);

  expect(
    await createAsTheAgent(server, token, {
      type: "prompt",
      title: PROMPT_FROM_THE_AGENT,
      body: "Read the diff and report.",
      scope: "global",
    }),
  ).toBe(CREATED);

  await expect(global.getByTestId("notebook-prompt")).toContainText(
    PROMPT_FROM_THE_AGENT,
  );
  await expect(ofTheProject.getByTestId("notebook-prompt")).toHaveCount(0);
  expect(documentsLoaded).toBe(0);
});
