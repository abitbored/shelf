import { expect, test } from "@playwright/test";

test("editing an episode preserves the season and a concurrently changed status", async ({ page }) => {
  const id = "a0aa0000-0000-4000-8000-000000000003";
  let entry = { mediaId: id, title: "Loom at Low Tide", kind: "series", status: "in_progress", season: 0, episode: 2, revision: 1, completedAt: null };
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/me")) return route.fulfill({json:{handle:"reader", csrf:"fixture"}});
    if (path.endsWith("/library")) return route.fulfill({json:{entries:[entry],nextCursor:null}});
    if (request.method() === "PATCH") {
      if (entry.revision === 1) {
        entry = {...entry, status:"paused", revision:2};
        return route.fulfill({status:412,json:{code:"stale_revision"}});
      }
      expect(request.postDataJSON()).toMatchObject({season:0,episode:3,status:"paused"});
      entry = {...entry, episode:3,revision:3};
    }
    return route.fulfill({json:entry});
  });
  await page.goto("/library");
  await page.getByRole("button", {name:"Edit Loom at Low Tide"}).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Last episode").fill("3");
  await dialog.getByRole("button", {name:"Save changes"}).click();
  await expect(dialog.getByRole("combobox", {name:"Status", exact:true})).toHaveValue("paused");
  await dialog.getByRole("button", {name:"Save changes"}).click();
  await expect(dialog).toHaveCount(0);
});

test("save a movie and keep the edit draft after a revision conflict", async ({
  page,
}) => {
  const id = "a0aa0000-0000-4000-8000-000000000001";
  const item = {
    id,
    title: "Loom at Low Tide",
    kind: "movie",
    creator: "Mira Pell",
    year: 2014,
    reference: {
      provider: "fixture-catalog",
      namespace: "movie",
      externalId: "17",
    },
  };
  let entry = {
    ...item,
    mediaId: id,
    status: "planned",
    revision: 1,
    completedAt: null,
  };
  let saved = false;
  await page.route("**/api/v1/**", async (route) => {
    const req = route.request(),
      path = new URL(req.url()).pathname.split("/api/v1")[1];
    if (path === "/me")
      return route.fulfill({ json: { csrf: "fixture", handle: "reader" } });
    if (path === "/search")
      return route.fulfill({ json: { results: [item], sources: [] } });
    if (path === "/library" && req.method() === "POST") {
      expect(req.headers()["x-csrf-token"]).toBe("fixture");
      saved = true;
      return route.fulfill({ status: 201, json: entry });
    }
    if (path === "/library")
      return route.fulfill({
        json: { entries: saved ? [entry] : [], nextCursor: null },
      });
    if (path === "/library/" + id && req.method() === "PATCH") {
      if (entry.revision === 1) {
        entry = { ...entry, revision: 2 };
        return route.fulfill({ status: 412, json: { code: "stale_revision" } });
      }
      expect(req.headers()["if-match"]).toBe('"2"');
      entry = { ...entry, status: req.postDataJSON().status, revision: 3 };
    }
    if (path === "/library/" + id) return route.fulfill({ json: entry });
    return route.fulfill({ status: 404, json: {} });
  });
  await page.goto("/search");
  await page.getByRole("searchbox").fill("loom");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Saved", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Library", exact: true }).click();
  const edit = page.getByRole("button", { name: "Edit Loom at Low Tide" });
  await edit.click();
  await page
    .getByRole("dialog")
    .getByRole("combobox", { name: "Status", exact: true })
    .selectOption("completed");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("alert")).toContainText("draft");
  await expect(
    page
      .getByRole("dialog")
      .getByRole("combobox", { name: "Status", exact: true }),
  ).toHaveValue("completed");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(edit).toHaveText("Completed");
});
