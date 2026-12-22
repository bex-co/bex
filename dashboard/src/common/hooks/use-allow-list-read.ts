import { useMemo } from "react";
import { useLastAnswer } from "@/common/hooks/use-last-answer";
import { toIPAllowListDrafts } from "@/common/lib/ip-allow-list";

type AllowListEntries = Parameters<typeof toIPAllowListDrafts>[0];

/**
 * What a polled read says about a datastore's IP allowlist (w35/m1144). A list
 * nobody could read is not "no rules": a save replaces the whole list, so one
 * built on it would drop the rules the page never showed.
 *
 * `resource` is the last one read with a list for `id`, kept when a later poll
 * fails. `allowList` is its rules, null until a read has answered; `pending`
 * tells a first read still in flight from one that failed.
 */
export function useAllowListRead<
  T extends { ipAllowListEntries: AllowListEntries },
>(id: string, answered: T | null | undefined, loading: boolean) {
  const resource =
    useLastAnswer(id, answered?.ipAllowListEntries ? [answered] : null)?.[0] ??
    null;
  const allowList = useMemo(
    () => toIPAllowListDrafts(resource?.ipAllowListEntries),
    [resource],
  );
  return { resource, allowList, pending: allowList === null && loading };
}
