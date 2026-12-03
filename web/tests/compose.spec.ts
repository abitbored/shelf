import { test, expect } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { resolve } from "node:path";

const live = process.env.SHELF_COMPOSE_SMOKE === "1";
test.use({ video: live && process.env.SHELF_EVIDENCE_DIR ? "on" : "off" });
test.skip(
  !live,
  "Enable SHELF_COMPOSE_SMOKE for the disposable local Dex and PostgreSQL stack.",
);

test("local Dex, four media, spoiler review, list and import", async ({
  page,
}) => {
  test.setTimeout(120_000);
  const evidence = process.env.SHELF_EVIDENCE_DIR;
  if (evidence) await mkdir(evidence, { recursive: true });
  await page.goto("http://localhost:8080/demo");
  await expect(
    page.getByRole("heading", { name: "Demo library" }),
  ).toBeVisible();
  if (evidence)
    await page.screenshot({
      path: resolve(evidence, "demo-library.png"),
      fullPage: true,
    });
  await page.getByRole("link", { name: "Start your shelf" }).click();
  const connector = page.getByText("Local fixture identity", { exact: true });
  if (await connector.isVisible()) await connector.click();
  await expect(
    page.getByRole("link", { name: "Search", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Search", exact: true }).click();
  await page.getByRole("searchbox").fill("loom");
  for (const kind of ["movie", "series", "book", "game"]) {
    await page.getByRole("combobox", { name: "Media type" }).selectOption(kind);
    const result = page
      .locator("article")
      .filter({ has: page.getByRole("button", { name: "Save", exact: true }) })
      .first();
    await result.getByRole("button", { name: "Save", exact: true }).click();
    await expect(
      page.getByRole("button", { name: "Saved", exact: true }).first(),
    ).toBeVisible();
  }
  await page.getByRole("link", { name: "Library", exact: true }).click();
  await page
    .getByRole("link", { name: "The Paper Loomhouse", exact: true })
    .click();
  await page.getByRole("button", { name: "Edit tracking" }).click();
  const dialog = page.getByRole("dialog");
  await dialog
    .getByRole("combobox", { name: "Status" })
    .selectOption("in_progress");
  await dialog.getByRole("spinbutton", { name: "Percent read" }).fill("42");
  await dialog.getByRole("combobox", { name: "Rating" }).selectOption("9");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText(/42% read/)).toBeVisible();
  const body = "The red thread leads back to the opening chapter.";
  await page.getByRole("textbox", { name: "Review", exact: true }).fill(body);
  await page
    .getByRole("combobox", { name: "Visibility" })
    .selectOption("public");
  await page.getByRole("checkbox", { name: "Contains spoilers" }).check();
  await page.getByRole("button", { name: "Save review" }).click();
  await page.getByRole("link", { name: "Open public review" }).click();
  await expect(page.getByText(body, { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Reveal spoiler" }).click();
  await expect(page.getByText(body, { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Lists", exact: true }).click();
  const name = "Field notes " + Date.now();
  await page.getByRole("textbox", { name: "New list name" }).fill(name);
  await page.getByRole("button", { name: "Create list" }).click();
  await page
    .getByRole("button", { name: "The Paper Loomhouse · Book" })
    .click();
  await page.getByRole("button", { name: "Save list" }).click();
  await expect(page.getByText("List saved.")).toBeVisible();
  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await page.getByRole("link", { name: "Import library" }).click();
  await page.getByLabel("Shelf JSON file").setInputFiles({
    name: "shelf-fixture.json",
    mimeType: "application/json",
    buffer: Buffer.from(
      JSON.stringify({
        version: 1,
        entries: [{ kind: "game", title: "The Copper Loom" }],
      }),
    ),
  });
  await page.getByRole("button", { name: "Preview import" }).click();
  await page.getByRole("button", { name: "Confirm import" }).click();
  await expect(page.getByText(/\d+ added, \d+ skipped/)).toBeVisible();
  await page.getByRole("link", { name: "Library", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "The Copper Loom" }),
  ).toBeVisible();
  if (evidence)
    await page.screenshot({
      path: resolve(evidence, "signed-in-library.png"),
      fullPage: true,
    });
});
