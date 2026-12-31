import { act, waitFor } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import { expect, type Mock } from "vitest";

/** A promise the test settles. */
export function held<T>() {
  let release: (value: T) => void = () => {};
  const promise = new Promise<T>((resolve) => {
    release = resolve;
  });
  return { promise, release };
}

/**
 * Enter in a create page's field creates once (w3-routine/351), pressed again
 * while the create is sent and while the page it opens still loads.
 */
export async function expectEnterCreatesOnce({
  user,
  field,
  create,
  created,
}: {
  user: UserEvent;
  field: HTMLElement;
  create: Mock;
  /** What the create answers with. */
  created: unknown;
}) {
  const answer = held<unknown>();
  create.mockReturnValueOnce(answer.promise);
  await user.type(field, "{Enter}");
  await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
  await user.keyboard("{Enter}");
  await act(async () => answer.release(created));
  await user.keyboard("{Enter}");
  expect(create).toHaveBeenCalledTimes(1);
}
