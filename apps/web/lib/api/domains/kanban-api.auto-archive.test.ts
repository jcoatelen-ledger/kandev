import { afterEach, describe, expect, it, vi } from "vitest";
import { updateTaskAutoArchiveOnPRsMerged } from "./kanban-api";

const API_BASE_URL = "http://api.test";

afterEach(() => vi.unstubAllGlobals());

describe("updateTaskAutoArchiveOnPRsMerged", () => {
  it("patches only the task-scoped auto-archive endpoint", async () => {
    const fetchSpy = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ id: "task-1" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchSpy);

    await updateTaskAutoArchiveOnPRsMerged("task-1", true, { baseUrl: API_BASE_URL });

    const [url, init] = fetchSpy.mock.calls[0];
    expect(url).toBe(`${API_BASE_URL}/api/v1/tasks/task-1/auto-archive-on-prs-merged`);
    expect(init).toMatchObject({ method: "PATCH", body: JSON.stringify({ enabled: true }) });
  });
});
