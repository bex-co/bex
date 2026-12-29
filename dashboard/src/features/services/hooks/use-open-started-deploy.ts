import { useCallback } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useServiceBase } from "@/features/services/lib/service-base";

/** What a save's answer says of the deploy it started (StartedDeployFields). */
export interface StartedDeploy {
  latestDeployId?: string | null;
  latestDeployWaits?: boolean | null;
}

/**
 * The deploy to open after a save: null when it started none, or one that waits
 * for the deploy in progress. Render's saves answer no deploy for the latter,
 * so its pages stay.
 */
export function deployToOpen(
  saved: StartedDeploy | null | undefined,
): string | null {
  return saved?.latestDeployWaits ? null : (saved?.latestDeployId ?? null);
}

/** The texts of a save's toast, by locale key. */
export interface SavedKeys {
  success: string;
  /** Says that a deploy started, for a setting whose toast does. */
  deploying?: string;
}

/**
 * The toast a save answers: only one whose deploy started may say so, not one
 * that waits for the deploy in progress or opened none (w7/122).
 */
export function savedKey(
  keys: SavedKeys,
  saved: StartedDeploy | null | undefined,
): string {
  return (deployToOpen(saved) && keys.deploying) || keys.success;
}

/** Opens the deploy a save of `serviceId` started; does nothing without one. */
export type OpenStartedDeploy = (
  serviceId: string,
  deployId: string | null | undefined,
) => void;

/**
 * Opens the deploy a save started, as Render's service pages do (w7/m1098,
 * docs/render-artifacts/service-settings-page.md § Which saves open their
 * deploy). Call the returned function as the save starts: as with
 * useOpenStarted, the deploy opens only while the owner is still on that page.
 * `fromAnyPage` opens it wherever they are by then, as Render does for Docker
 * Command and Root Directory (w7/120). It reads the page from the browser, so
 * a hook that uses it needs no router to render alone.
 */
export function useOpenStartedDeploy(): (
  fromAnyPage?: boolean,
) => OpenStartedDeploy {
  const navigate = useNavigate();
  const base = useServiceBase();
  return useCallback(
    (fromAnyPage = false) => {
      const from = window.location.pathname;
      return (serviceId, deployId) => {
        if (!deployId) return;
        if (!fromAnyPage && window.location.pathname !== from) return;
        void navigate({
          to: `${base}/$serviceId/deploys/$deployId`,
          params: { serviceId, deployId },
        });
      };
    },
    [navigate, base],
  );
}
