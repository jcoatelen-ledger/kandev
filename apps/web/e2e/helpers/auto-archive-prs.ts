import { expect } from "@playwright/test";
import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";

const OWNER = "acme";
const REPO = "demo";

export const AUTO_ARCHIVE_SWITCH = "Auto-archive when all PRs merge";

/** Archiving waits for two idle checks five seconds apart. */
export const ARCHIVE_TIMEOUT = 45_000;

export async function setupAutoArchiveRepo(apiClient: ApiClient, seedData: SeedData) {
  await apiClient.updateRepository(seedData.repositoryId, {
    provider: "github",
    provider_host: "https://github.com",
    provider_owner: OWNER,
    provider_name: REPO,
  });
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  await apiClient.mockGitHubAddRepos(OWNER, [
    { full_name: `${OWNER}/${REPO}`, owner: OWNER, name: REPO },
  ]);
}

type PublishedPR = {
  taskId: string;
  prNumber: number;
  state: "open" | "merged";
  mergedAt?: string;
};

/** Links a PR to the task, or publishes its new state to the backend. */
export async function publishTaskPR(
  apiClient: ApiClient,
  seedData: SeedData,
  { taskId, prNumber, state, mergedAt = new Date().toISOString() }: PublishedPR,
) {
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: taskId,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: OWNER,
    repo: REPO,
    pr_number: prNumber,
    pr_url: `https://github.com/${OWNER}/${REPO}/pull/${prNumber}`,
    pr_title: `Auto-archive PR ${prNumber}`,
    head_branch: `feat/auto-archive-${prNumber}`,
    base_branch: "main",
    author_login: "test-user",
    state,
    ...(state === "merged" ? { merged_at: mergedAt } : {}),
  });
}

export async function createTaskWithOpenPRs(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  prNumbers: number[],
  description = "/e2e:simple-message",
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  for (const prNumber of prNumbers) {
    await publishTaskPR(apiClient, seedData, { taskId: task.id, prNumber, state: "open" });
  }
  return task.id;
}

export async function sessionState(apiClient: ApiClient, taskId: string) {
  const { sessions } = await apiClient.listTaskSessions(taskId);
  return (sessions.find((session) => session.is_primary) ?? sessions[0])?.state;
}

export async function waitForIdleSession(apiClient: ApiClient, taskId: string) {
  await expect
    .poll(() => sessionState(apiClient, taskId), { timeout: 60_000 })
    .toBe("WAITING_FOR_INPUT");
}

export async function isArchived(apiClient: ApiClient, taskId: string) {
  const task = (await apiClient.getTask(taskId)) as { archived_at?: string | null };
  return Boolean(task.archived_at);
}

export async function autoArchivePreference(apiClient: ApiClient, taskId: string) {
  const task = await apiClient.getTask(taskId);
  return task.metadata?.auto_archive_on_prs_merged;
}
