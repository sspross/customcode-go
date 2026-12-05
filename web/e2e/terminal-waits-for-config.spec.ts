import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { openTheFirstTerminal } from "./support/terminal";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const PROJECT_NAME = "notes";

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

async function addAProject(page: Page): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT_NAME);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
}

test("a Terminal is offered only once the Machine applied its Config Dirs", async ({
  page,
  startServer,
  relay,
  machine,
}) => {
  const server = await startServer({ url: relay.url });
  relay.forwardTo(server.port);
  relay.holdConfigDirFetches();
  const refusedTerminals: number[] = [];
  page.on("response", (response) => {
    const opensATerminal = /\/api\/sessions\/\d+\/terminals$/.test(response.url());
    if (opensATerminal && !response.ok()) refusedTerminals.push(response.status());
  });
  await createAccount(page, server);
  await enrollAndConnect(page, machine);
  await addAProject(page);
  await expect.poll(() => relay.heldConfigDirFetchCount).toBeGreaterThan(0);

  const waiting = page.getByTestId("session-terminal-waits");
  await expect(waiting).toContainText(`${MACHINE_NAME} is applying its config`);
  await expect(page.getByTestId("session-open-terminal")).toBeDisabled();
  expect(refusedTerminals).toEqual([]);

  relay.letConfigDirFetchesThrough();

  await openTheFirstTerminal(page);
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
  await expect(waiting).toHaveCount(0);
  expect(refusedTerminals).toEqual([]);
});
