import type { Page } from "@playwright/test";
import type { RunningServer } from "./server";

export const OWNER = { username: "owner", password: "correct horse battery staple" };

export async function createAccount(page: Page, server: RunningServer): Promise<void> {
  await page.goto(await server.setupLink());
  const form = page.getByTestId("setup-form");
  await form.getByLabel("Username").fill(OWNER.username);
  await form.getByLabel("Password").fill(OWNER.password);
  await form.getByRole("button", { name: "Create account" }).click();
  await page.waitForURL(`${server.url}/`);
}

export async function logIn(
  page: Page,
  credentials: { username: string; password: string } = OWNER,
): Promise<void> {
  const form = page.getByTestId("login-form");
  await form.getByLabel("Username").fill(credentials.username);
  await form.getByLabel("Password").fill(credentials.password);
  await form.getByRole("button", { name: "Log in" }).click();
}
