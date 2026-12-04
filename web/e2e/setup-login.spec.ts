import { createAccount, logIn, OWNER } from "./support/account";
import { expect, test } from "./support/test";

test("the setup link creates the account and login opens the empty workspace", async ({
  page,
  server,
}) => {
  await page.goto(server.url);
  await expect(page).toHaveURL(`${server.url}/accounts/login/?next=/`);

  await createAccount(page, server);
  await expect(page.getByTestId("empty-state-action")).toHaveText("Enroll a Machine");
  await expect(page.getByTestId("session-next-action")).toHaveText("Enroll a Machine");
  await expect(page.getByRole("contentinfo")).toContainText("owner");
  await page.getByTestId("shortcuts-button").click();
  const versionLink = page.getByTestId("shortcuts-version-link");
  await expect(versionLink).toHaveText("dev");
  await expect(versionLink).toHaveAttribute(
    "href",
    "https://github.com/sspross/customcode-go/releases",
  );
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "log out" }).click();
  await expect(page).toHaveURL(`${server.url}/accounts/login/`);
  await page.goto(server.url);
  await expect(page).toHaveURL(`${server.url}/accounts/login/?next=/`);

  await page.goto(await server.setupLink());
  await expect(page.getByText("This link is no longer valid.")).toBeVisible();
  await page.goto(server.url);

  await logIn(page, { username: OWNER.username, password: "not the password" });
  await expect(page.getByRole("alert")).toHaveText(
    "Please enter a correct username and password.",
  );

  await logIn(page);
  await expect(page).toHaveURL(`${server.url}/`);
  await expect(page.getByTestId("empty-state-action")).toHaveText("Enroll a Machine");
  await expect(page.getByTestId("session-next-action")).toHaveText("Enroll a Machine");
});
