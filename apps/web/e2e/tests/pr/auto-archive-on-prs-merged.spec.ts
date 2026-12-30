import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  ARCHIVE_TIMEOUT,
  AUTO_ARCHIVE_SWITCH,
  autoArchivePreference,
  createTaskWithOpenPRs,
  isArchived,
  publishTaskPR,
  sessionState,
  setupAutoArchiveRepo,
  waitForIdleSession,
} from "../../helpers/auto-archive-prs";

async function openAutomationPopover(testPage: Page, taskId: string) {
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.prTopbarButton()).toBeVisible({ timeout: 15_000 });
  await session.hoverPRTopbar();
  const popover = session.prTopbarPopover();
  await popover.hover();
  const trigger = popover.getByTestId("pr-ci-automation-trigger");
  if ((await trigger.getAttribute("aria-expanded")) !== "true") {
    await trigger.click();
  }
  return popover;
}

test.describe("auto-archive when all PRs merge", () => {
  test("archives only after every linked PR merges following enablement", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await setupAutoArchiveRepo(apiClient, seedData);
    const taskId = await createTaskWithOpenPRs(apiClient, seedData, "Auto-archive", [201, 202]);
    const partialId = await createTaskWithOpenPRs(apiClient, seedData, "One PR open", [203, 204]);
    const earlyId = await createTaskWithOpenPRs(apiClient, seedData, "Merged early", [205]);
    for (const id of [taskId, partialId, earlyId]) await waitForIdleSession(apiClient, id);

    const mergedBeforeEnable = new Date(Date.now() - 60_000).toISOString();
    await publishTaskPR(apiClient, seedData, {
      taskId: earlyId,
      prNumber: 205,
      state: "merged",
      mergedAt: mergedBeforeEnable,
    });
    await apiClient.setTaskAutoArchiveOnPRsMerged(earlyId, true);
    await apiClient.setTaskAutoArchiveOnPRsMerged(partialId, true);

    const popover = await openAutomationPopover(testPage, taskId);
    const toggle = popover.getByRole("switch", { name: AUTO_ARCHIVE_SWITCH });
    await expect(toggle).not.toBeChecked();
    await toggle.click();
    await expect(toggle).toBeChecked();
    await expect(popover.getByTestId("pr-ci-automation-summary")).toHaveText("1 enabled");
    await expect.poll(() => autoArchivePreference(apiClient, taskId)).toBe(true);

    const reloaded = await openAutomationPopover(testPage, taskId);
    await expect(reloaded.getByRole("switch", { name: AUTO_ARCHIVE_SWITCH })).toBeChecked();

    // A later refresh of the early merge and a partial merge must not archive.
    await publishTaskPR(apiClient, seedData, {
      taskId: earlyId,
      prNumber: 205,
      state: "merged",
      mergedAt: mergedBeforeEnable,
    });
    await publishTaskPR(apiClient, seedData, { taskId: partialId, prNumber: 203, state: "merged" });
    await publishTaskPR(apiClient, seedData, { taskId: taskId, prNumber: 201, state: "merged" });
    await publishTaskPR(apiClient, seedData, { taskId: taskId, prNumber: 202, state: "merged" });

    await expect.poll(() => isArchived(apiClient, taskId), { timeout: ARCHIVE_TIMEOUT }).toBe(true);
    // Both controls were signalled first, so they had at least as long to archive.
    expect(await isArchived(apiClient, partialId)).toBe(false);
    expect(await isArchived(apiClient, earlyId)).toBe(false);
  });

  test("waits for the running turn before archiving", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(180_000);
    await setupAutoArchiveRepo(apiClient, seedData);
    const taskId = await createTaskWithOpenPRs(
      apiClient,
      seedData,
      "Auto-archive while busy",
      [206],
      "/slow 20s",
    );
    const popover = await openAutomationPopover(testPage, taskId);
    const toggle = popover.getByRole("switch", { name: AUTO_ARCHIVE_SWITCH });
    await toggle.click();
    await expect.poll(() => autoArchivePreference(apiClient, taskId)).toBe(true);
    await expect.poll(() => sessionState(apiClient, taskId)).toBe("RUNNING");

    await publishTaskPR(apiClient, seedData, { taskId: taskId, prNumber: 206, state: "merged" });
    await waitForIdleSession(apiClient, taskId);
    expect(await isArchived(apiClient, taskId)).toBe(false);

    await expect.poll(() => isArchived(apiClient, taskId), { timeout: ARCHIVE_TIMEOUT }).toBe(true);
  });
});
