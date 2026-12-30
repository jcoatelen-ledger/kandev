"use client";

import { useTranslation } from "react-i18next";
import {
  CIAutomationHelpButton,
  CIAutomationRow,
  prAutomationScopeKey,
} from "@/components/github/pr-ci-automation-rows";
import type { TaskAutoArchivePreference } from "@/hooks/domains/task/use-task-auto-archive-on-prs-merged";
import type { TaskPR } from "@/lib/types/github";

/** Automation switches that apply to the whole task rather than to one PR. */
export function TaskAutomationSection({
  pr,
  autoArchive,
}: {
  pr: TaskPR;
  autoArchive: TaskAutoArchivePreference;
}) {
  const { t } = useTranslation();
  const id = `task-auto-archive-${prAutomationScopeKey(pr)}`;
  const helpID = `${id}-description`;
  const help = t("github:autoArchiveHelp");
  return (
    <div
      data-testid="task-auto-archive-section"
      className="flex flex-col gap-1 border-t border-border/50 pt-1"
    >
      <div className="px-1 text-[11px] text-muted-foreground">
        {t("github:taskAutomationScope")}
      </div>
      <span id={helpID} className="sr-only">
        {help}
      </span>
      <CIAutomationRow
        id={id}
        label={t("github:autoArchiveWhenAllPrsMerge")}
        describedBy={helpID}
        checked={autoArchive.enabled}
        disabled={autoArchive.saving}
        onCheckedChange={autoArchive.setEnabled}
        help={
          <CIAutomationHelpButton
            testId="task-auto-archive-help"
            ariaLabel={t("github:explainAutoArchive")}
          >
            {help}
          </CIAutomationHelpButton>
        }
      />
    </div>
  );
}
