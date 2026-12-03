import { test, expect } from "@playwright/test";

test("browse the read-only demo at 320 CSS pixels using the keyboard", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 680 });
  const entry = {
    mediaId: "a0aa0000-0000-4000-8000-000000000004",
    kind: "book",
    title: "The Paper Loomhouse",
    year: 2018,
    creator: "Neri Venn",
    status: "in_progress",
    revision: 1,
    percent: 35,
    completedAt: null,
  };
  await page.route("**/api/v1/me", (r) => r.fulfill({ status: 401, json: {} }));
  await page.route("**/api/v1/demo", (r) =>
    r.fulfill({ json: { entries: [entry] } }),
  );
  await page.goto("/");
  await page.getByRole("link", { name: "Explore demo" }).focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("heading", { name: "Demo library" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Book", exact: true }).click();
  await page.getByRole("link", { name: "The Paper Loomhouse" }).click();
  await expect(page.getByText(/35% read/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(
    0,
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});
