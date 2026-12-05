import { useEffect, useEffectEvent, useRef, useState } from "react";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { useServiceInstances } from "@/features/services/hooks/use-service-instances";
import {
  instanceSuffix,
  listedInstance,
  NO_SHELL_INSTANCE,
  requestedInstance,
  settleShellInstance,
  type ShellInstanceNotice,
} from "@/features/services/lib/shell-instance";

export interface ShellInstance {
  /** The instances the Shell can be on, in the list's order. Null until they
   *  are known, while the Shell waits. */
  instances: readonly string[] | null;
  /** The instance the Shell is on; null while none runs. */
  selected: string | null;
  /** `selected` when it is one of several, so the URL and the `ssh` command
   *  name it. Only ever an id the server listed. */
  named: string | null;
  select: (instanceId: string) => void;
  /** The gateway found this instance gone. It is not offered again. */
  drop: (instanceId: string) => void;
  /** Reads the list again, as opening the picker does. */
  refresh: () => void;
}

/**
 * The instance a service's Shell is on (w1/m691): chosen, kept in the URL and
 * announced as Render's Shell does (docs/render-artifacts/shell-page.md
 * § Instances). Mount it per service, as its state is one service's.
 *
 * - The URL (`param`, an instance's suffix) names the instance while several
 *   run, and none otherwise.
 * - An instance a drop leaves no other for makes the Shell wait for a new
 *   list. That switch is not announced.
 * - The instance the Shell is on stays while it is listed, even when it stops
 *   accepting a shell, such as for one failed health check. The gateway
 *   decides when a live session ends, and `drop` then moves the Shell.
 * - The list is read when the page opens, when the picker opens, after an
 *   instance is found gone, and when the tab is shown again, at most once
 *   every 30 seconds. It is not polled, as Render's is not (w1/199).
 */
export function useShellInstance({
  serviceId,
  param,
  skip,
  announce,
  onParamChange,
}: {
  serviceId: string;
  /** The instance the URL names, if any. */
  param: string | undefined;
  /** True for a service with no Shell. */
  skip: boolean;
  /** Whether the caller may open a shell. A switch is announced once they
   *  may, since nothing is connected before. */
  announce: boolean;
  /** Replaces the URL with the one naming this instance, or none. */
  onParamChange: (param: string | undefined) => void;
}): ShellInstance {
  const { t } = useTranslations();
  const { listed, answered, refetch } = useServiceInstances(serviceId, {
    skip,
    poll: false,
  });
  useRelistWhenShown(refetch, !skip);
  const [state, setState] = useState(NO_SHELL_INSTANCE);
  const [gone, setGone] = useState<readonly string[]>([]);
  const [relisting, setRelisting] = useState(false);
  const lastRelist = useRef<Promise<unknown>>(Promise.resolve());

  const running = listed
    .filter(
      ({ id, acceptsShell }) =>
        (acceptsShell || id === state.selected) && !gone.includes(id),
    )
    .map(({ id }) => id);
  const known = answered && !(relisting && running.length === 0);
  const requested = listedInstance(
    requestedInstance(serviceId, param),
    listed.map(({ id }) => id),
  );
  const settled = known
    ? settleShellInstance(state, running, requested)
    : state;
  if (settled !== state) setState(settled);
  const { selected, notice } = settled;

  const named = running.length > 1 ? selected : null;
  const namedParam = named ? instanceSuffix(named) : undefined;
  const changeParam = useEffectEvent(onParamChange);
  useEffect(() => {
    if (known && param !== namedParam) changeParam(namedParam);
  }, [known, param, namedParam]);

  const announced = useRef<ShellInstanceNotice | null>(null);
  useEffect(() => {
    if (!announce || notice === null || announced.current === notice) return;
    announced.current = notice;
    toast.info(
      t("services.shellInstanceUnavailable", {
        instance: instanceSuffix(notice.unavailable),
      }),
      {
        description: t("services.shellInstanceConnected", {
          instance: instanceSuffix(notice.connected),
        }),
        duration: Infinity,
        closeButton: true,
      },
    );
  }, [announce, notice, t]);

  return {
    instances: known ? running : null,
    selected: known ? selected : null,
    named,
    select: (instanceId) =>
      setState((current) => ({ ...current, selected: instanceId })),
    drop: (instanceId) => {
      setGone((ids) => [...ids, instanceId]);
      if (running.every((id) => id === instanceId)) {
        setState((current) => ({ ...current, selected: null }));
        setRelisting(true);
      }
      // After the read before it, whose list is older than this drop: the
      // client would answer both with that one.
      const relist = lastRelist.current
        .then(() => refetch())
        .catch(() => undefined)
        .finally(() => {
          if (lastRelist.current === relist) setRelisting(false);
        });
      lastRelist.current = relist;
    },
    refresh: () => void refetch().catch(() => undefined),
  };
}

/** Render's floor between two of the Shell's reads of its list when the tab
 *  is shown again, counted from when the page opened (w1/199). */
export const SHOWN_RELIST_COOLDOWN_MS = 30_000;

/**
 * Reads the list again when the tab is shown, as Render's Shell does: at most
 * once every `SHOWN_RELIST_COOLDOWN_MS`, counted from the last such read or
 * from when the page opened, and never while one of these reads is out.
 */
function useRelistWhenShown(refetch: () => Promise<unknown>, enabled: boolean) {
  const relist = useEffectEvent(refetch);
  useEffect(() => {
    if (!enabled) return;
    let last = Date.now();
    let reading = false;
    const onShown = () => {
      if (document.visibilityState !== "visible" || reading) return;
      if (Date.now() - last < SHOWN_RELIST_COOLDOWN_MS) return;
      last = Date.now();
      reading = true;
      void relist()
        .catch(() => undefined)
        .finally(() => {
          reading = false;
        });
    };
    document.addEventListener("visibilitychange", onShown);
    return () => document.removeEventListener("visibilitychange", onShown);
  }, [enabled]);
}
