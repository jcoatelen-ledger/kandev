import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  ARCHIVE_TIMEOUT,
  AUTO_ARCHIVE_SWITCH,
  autoArchivePreference,
  createTaskWithOpenPRs,
  isArchived,
  publishTaskPR,
  setupAutoArchiveRepo,
  waitForIdleSession,
} from "../../helpers/auto-archive-prs";

test.describe("mobile auto-archive when all PRs merge", () => {
  test("enables the option in the PR drawer and archives after the merge", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    await setupAutoArchiveRepo(apiClient, seedData);
    const taskId = await createTaskWithOpenPRs(apiClient, seedData, "Mobile auto-archive", [207]);
    await waitForIdleSession(apiClient, taskId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await waitForFiniteAnimations(drawer);
    const trigger = drawer.getByTestId("pr-ci-automation-trigger");
    if ((await trigger.getAttribute("aria-expanded")) !== "true") await trigger.tap();

    const toggle = drawer.getByRole("switch", { name: AUTO_ARCHIVE_SWITCH });
    await expect(toggle.locator("..")).toHaveCSS("min-height", "44px");
    await drawer.getByTestId("task-auto-archive-help").tap();
    await expect(
      drawer.locator('[data-slot="popover-content"]').getByText("only to future merges"),
    ).toBeVisible();
    await testPage.keyboard.press("Escape");
    await toggle.tap();
    await expect(toggle).toBeChecked();
    await expect.poll(() => autoArchivePreference(apiClient, taskId)).toBe(true);
    const overflow = await drawer.evaluate((node) => node.scrollWidth - node.clientWidth);
    expect(overflow).toBeLessThanOrEqual(0);

    await publishTaskPR(apiClient, seedData, { taskId: taskId, prNumber: 207, state: "merged" });

    await expect.poll(() => isArchived(apiClient, taskId), { timeout: ARCHIVE_TIMEOUT }).toBe(true);
  });
});
