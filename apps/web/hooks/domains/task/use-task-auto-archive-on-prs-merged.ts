"use client";

import { useCallback, useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { useTaskById } from "@/hooks/domains/kanban/use-task-by-id";
import { updateTaskAutoArchiveOnPRsMerged } from "@/lib/api/domains/kanban-api";

export type TaskAutoArchivePreference = {
  enabled: boolean;
  saving: boolean;
  setEnabled: (enabled: boolean) => void;
};

/**
 * The task-wide "archive once every linked PR/MR merged" preference. A save is
 * shown optimistically until the task record reports a new value.
 */
export function useTaskAutoArchiveOnPRsMerged(
  taskId: string,
  errorMessage: string,
): TaskAutoArchivePreference {
  const task = useTaskById(taskId);
  const overviewMetadata = useAppStore((state) => state.taskOverview.byId[taskId]?.metadata);
  const metadata = task?.metadata ?? overviewMetadata;
  const persisted = metadata?.auto_archive_on_prs_merged === true;
  const [pending, setPending] = useState<boolean | null>(null);
  const [saving, setSaving] = useState(false);
  const { toast } = useToast();

  useEffect(() => {
    setPending(null);
  }, [persisted, taskId]);

  const setEnabled = useCallback(
    (enabled: boolean) => {
      setPending(enabled);
      setSaving(true);
      updateTaskAutoArchiveOnPRsMerged(taskId, enabled)
        .catch(() => {
          setPending(null);
          toast({ description: errorMessage, variant: "error" });
        })
        .finally(() => setSaving(false));
    },
    [errorMessage, taskId, toast],
  );

  return { enabled: pending ?? persisted, saving, setEnabled };
}
