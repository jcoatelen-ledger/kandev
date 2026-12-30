import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { HydrationState } from "@/lib/state/store";

const apiMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/kanban-api", () => ({
  updateTaskAutoArchiveOnPRsMerged: (...args: unknown[]) => apiMock(...args),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: toastMock }),
}));

import { useTaskAutoArchiveOnPRsMerged } from "./use-task-auto-archive-on-prs-merged";

const initialState = {
  kanban: {
    workflowId: "wf-1",
    steps: [],
    tasks: [
      {
        id: "task-1",
        title: "Task",
        workflowStepId: "step-1",
        position: 0,
        metadata: { auto_archive_on_prs_merged: false },
      },
    ],
  },
} as unknown as HydrationState;

function wrapper({ children }: { children: ReactNode }) {
  return <StateProvider initialState={initialState}>{children}</StateProvider>;
}

function renderPreference() {
  return renderHook(
    () => ({
      preference: useTaskAutoArchiveOnPRsMerged("task-1", "Save failed"),
      store: useAppStoreApi(),
    }),
    { wrapper },
  );
}

beforeEach(() => {
  apiMock.mockReset().mockResolvedValue({});
  toastMock.mockReset();
});

afterEach(cleanup);

describe("useTaskAutoArchiveOnPRsMerged", () => {
  it("reads the task preference and saves a change optimistically", async () => {
    const { result } = renderPreference();
    expect(result.current.preference.enabled).toBe(false);

    act(() => result.current.preference.setEnabled(true));

    expect(result.current.preference.enabled).toBe(true);
    expect(apiMock).toHaveBeenCalledWith("task-1", true);
    await waitFor(() => expect(result.current.preference.saving).toBe(false));
    expect(result.current.preference.enabled).toBe(true);
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("rolls back and reports a failed save", async () => {
    apiMock.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderPreference();

    act(() => result.current.preference.setEnabled(true));

    await waitFor(() => expect(result.current.preference.saving).toBe(false));
    expect(result.current.preference.enabled).toBe(false);
    expect(toastMock).toHaveBeenCalledWith({ description: "Save failed", variant: "error" });
  });

  it("follows a task update from another client", async () => {
    const { result } = renderPreference();

    act(() => {
      result.current.store.setState((state) => ({
        kanban: {
          ...state.kanban,
          tasks: state.kanban.tasks.map((task) => ({
            ...task,
            metadata: { auto_archive_on_prs_merged: true },
          })),
        },
      }));
    });

    await waitFor(() => expect(result.current.preference.enabled).toBe(true));
  });
});
