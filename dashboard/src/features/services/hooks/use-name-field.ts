import { useState } from "react";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";

/**
 * A create form's Name: the one the form proposes for its source until the
 * customer edits it. Emptying it is an edit too, so it stays empty for that
 * source, whatever is proposed meanwhile (w3-routine/389). Another source
 * starts it afresh (`useRepoField`).
 */
export function useNameField(
  source: FormSource,
  /** The form's name for the source; empty while it has none. */
  proposal: string,
) {
  const {
    value: own,
    origin,
    update,
  } = useRepoField<string | null>(source, { start: null });

  // A tab without a source keeps the last proposal. Adjusted during render
  // (React's "storing information from previous renders"), so no commit shows
  // a source without its own name.
  const [proposed, setProposed] = useState({
    origin,
    proposal,
    name: proposal,
  });
  let { name } = proposed;
  if (proposed.origin !== origin || proposed.proposal !== proposal) {
    name = proposal || name;
    setProposed({ origin, proposal, name });
  }
  const propose = (next: string) =>
    setProposed({ origin, proposal, name: next });

  return {
    name: own ?? name,
    edited: own !== null,
    /** Another name for the same source, in place of the proposal. */
    propose,
    edit(value: string) {
      // With no source to stay empty for, the first one still fills it.
      update(() => (value === "" && origin === "" ? null : value));
      if (value === "") propose("");
    },
  };
}
