// One request for all the readers of a resource's action projection. A page's
// controls each read it (a Key Value's Info page has six), and asking one by
// one spent a token of the 500-a-minute budget each, at every permission check
// (w3-routine/296). Only a request still running is shared: an answer is held
// by the readers that waited for it, and the next one to ask sends a new one.

import type { ApolloClient } from "@apollo/client";
import {
  queryProjection,
  type ProjectionField,
} from "@/features/capabilities/api/query-projection";
import { getAccessGeneration } from "@/features/capabilities/lib/access-generation";
import type { ResourceActionInput } from "@/features/capabilities/lib/resource-actions";

/** What a reader of a projection asks about. */
export interface ProjectionQuestion {
  field: ProjectionField;
  resourceId: string;
  workspaceId: string;
  /** The receipt of the shared capability check that prompted it. */
  checkedAt: number | null;
  /** The resource's state as the reader renders it, if its decisions read it. */
  state?: boolean | string;
}

/** One reader's share in a request. */
export interface ProjectionReading {
  /** Rejects as `queryProjection` does. */
  rows: Promise<ResourceActionInput[] | undefined>;
  /** Stops reading. The last reader to leave aborts the request. */
  leave: () => void;
}

interface SharedRequest {
  rows: ProjectionReading["rows"];
  controller: AbortController;
  readers: number;
  /** The states it was asked under. */
  states: Set<boolean | string>;
  /** Still in the task that sent it, so no reader's state is newer. */
  sending: boolean;
}

/** The newest running request for each question, by its key. */
const running = new WeakMap<object, Map<string, SharedRequest>>();

/**
 * Whether `request` may answer a reader that shows `state`. One sent before
 * the resource came to that state may answer for the old one, so a reader that
 * mounts with it (Resume, once a suspend is through) must not take it: Resume
 * would read "not suspended" until the next poll (w4/m578).
 */
function answersFor(request: SharedRequest, state?: boolean | string) {
  return request.sending || state === undefined || request.states.has(state);
}

/**
 * Joins the running request for `question`, or sends one. `anew` always sends
 * one, which later readers join in place of the older.
 */
export function readProjection(
  client: Pick<ApolloClient, "query">,
  question: ProjectionQuestion,
  { anew }: { anew: boolean },
): ProjectionReading {
  const { field, resourceId, workspaceId, checkedAt, state } = question;
  const key = JSON.stringify([
    field,
    resourceId,
    workspaceId,
    getAccessGeneration(),
    checkedAt,
  ]);
  const requests = running.get(client) ?? new Map<string, SharedRequest>();
  running.set(client, requests);

  function retire(request: SharedRequest) {
    if (requests.get(key) === request) requests.delete(key);
  }
  function send(): SharedRequest {
    const controller = new AbortController();
    const sent: SharedRequest = {
      rows: queryProjection(
        client,
        field,
        resourceId,
        workspaceId,
        controller.signal,
      ),
      controller,
      readers: 0,
      states: new Set(),
      sending: true,
    };
    requests.set(key, sent);
    queueMicrotask(() => {
      sent.sending = false;
    });
    const settled = () => retire(sent);
    sent.rows.then(settled, settled);
    return sent;
  }

  const newest = requests.get(key);
  const request =
    newest && !anew && answersFor(newest, state) ? newest : send();
  request.readers += 1;
  if (state !== undefined) request.states.add(state);

  let reading = true;
  return {
    rows: request.rows,
    leave: () => {
      if (!reading) return;
      reading = false;
      request.readers -= 1;
      if (request.readers > 0) return;
      retire(request);
      request.controller.abort();
    },
  };
}
