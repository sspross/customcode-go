import { existsSync } from "node:fs";
import { dirname } from "node:path";
import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { enrollCommandFor, type RunningServer } from "./support/server";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const UNINSTALL_COMMAND = "~/.customcode/outpost/outpost uninstall";

async function enroll(page: Page, server: RunningServer, machine: Machine) {
  await createAccount(page, server);
  const enrolling = await machine.run(await enrollCommandFor(server, MACHINE_NAME));
  expect(enrolling.exitCode).toBe(0);
  expect(existsSync(machine.outpostConfig)).toBe(true);
  await page.reload();
  await expect(machineRow(page)).toBeVisible();
}

function machineRow(page: Page) {
  return page.getByTestId("machine-row").filter({ hasText: MACHINE_NAME });
}

async function openTheRemoveDialog(page: Page): Promise<void> {
  await machineRow(page).hover();
  await machineRow(page).getByTitle("Machine menu").click();
  await page.getByRole("menuitem", { name: "Remove Machine…" }).click();
  await expect(page.getByRole("dialog", { name: "Remove Machine" })).toBeVisible();
}

test("removing a connected Machine uninstalls its Outpost there and the row is gone", async ({
  page,
  server,
  machine,
}) => {
  await enroll(page, server, machine);
  const outpost = machine.startOutpostInTheForeground();
  await expect(machineRow(page).getByTestId("machine-connected-dot")).toHaveAttribute(
    "title",
    "Outpost connected",
  );

  await openTheRemoveDialog(page);
  await expect(
    page.getByLabel("Also uninstall the Outpost on this Machine"),
  ).toBeChecked();
  await page.getByTestId("remove-machine-confirm").click();

  await expect(page.getByTestId("remove-machine-uninstalling")).toContainText(
    "Its Outpost answered and is uninstalling itself on that Machine.",
  );
  await page.getByTestId("remove-machine-done").click();
  await expect(page.getByTestId("modal-dialog")).toHaveCount(0);
  await expect(page.getByTestId("machine-row")).toHaveCount(0);
  await expect.poll(() => outpost.exitCode).toBe(0);
  expect(outpost.logged(/uninstall requested by the server/)).toHaveLength(1);
  expect(existsSync(dirname(machine.outpostBinary))).toBe(false);
});

test("removing a connected Machine with the checkbox cleared leaves its Outpost installed", async ({
  page,
  server,
  machine,
}) => {
  await enroll(page, server, machine);
  const outpost = machine.startOutpostInTheForeground();
  await expect(machineRow(page).getByTestId("machine-connected-dot")).toHaveAttribute(
    "title",
    "Outpost connected",
  );

  await openTheRemoveDialog(page);
  await page.getByLabel("Also uninstall the Outpost on this Machine").uncheck();
  await page.getByTestId("remove-machine-confirm").click();

  await expect(page.getByTestId("modal-dialog")).toHaveCount(0);
  await expect(page.getByTestId("machine-row")).toHaveCount(0);
  expect(outpost.logged(/uninstall requested by the server/)).toHaveLength(0);
  expect(existsSync(machine.outpostBinary)).toBe(true);
});

test("removing a disconnected Machine shows the command that uninstalls its Outpost there later", async ({
  page,
  server,
  machine,
}) => {
  await enroll(page, server, machine);

  await openTheRemoveDialog(page);
  await expect(page.getByTestId("remove-machine-uninstall")).toHaveCount(0);
  await page.getByTestId("remove-machine-confirm").click();

  await expect(page.getByTestId("machine-row")).toHaveCount(0);
  await expect(
    page.getByTestId("remove-machine-uninstall-command").locator("code"),
  ).toHaveText(UNINSTALL_COMMAND);
  expect(existsSync(machine.outpostBinary)).toBe(true);

  const uninstalling = await machine.run(UNINSTALL_COMMAND);
  expect(uninstalling.exitCode).toBe(0);
  expect(existsSync(dirname(machine.outpostBinary))).toBe(false);
  await page.getByTestId("remove-machine-done").click();
  await expect(page.getByTestId("modal-dialog")).toHaveCount(0);
});
