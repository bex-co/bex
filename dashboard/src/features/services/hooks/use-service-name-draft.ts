import { useState } from "react";
import { repoNameSlug, gitUrlSlug, imageSlug } from "@/common/lib/utils/slug";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";
import { useServiceNameAvailability } from "@/features/services/hooks/use-service-name-availability";
import { useResourceSlug } from "@/features/services/hooks/use-resource-slug";
import type { BuildSourceOption } from "@/features/services/hooks/use-build-sources";

/**
 * The create-service name field: auto-filled from the chosen source, checked
 * for availability, and swapped to a free name when the derived one is taken.
 * A typed name stays while its repository does (`useRepoField`).
 *
 * The three steps are order-dependent — the auto-fill sets `name`, the
 * availability check reads it, and the swap reacts to that check — so they are
 * kept in one hook rather than spread across the form.
 */
export function useServiceNameDraft({
  tab,
  selectedRepo,
  gitUrl,
  image,
  selectedBuildSource = null,
}: FormSource & {
  image: string;
  selectedBuildSource?: BuildSourceOption | null;
}) {
  const [filledName, setFilledName] = useState("");
  const { value: typedName, update: updateTypedName } = useRepoField<
    string | null
  >({ tab, selectedRepo, gitUrl }, { start: null });
  const nameEdited = typedName !== null;
  const name = typedName ?? filledName;

  // Auto-fill the name from the source when the user hasn't manually typed one,
  // on the first render and whenever the source or `nameEdited` changes.
  // A cleared name counts as none (editName), so selecting a new source after
  // clearing re-enables fill.
  // Adjusted during render, like the swap below, so no commit shows a source
  // with the previous source's name.
  const fillInputs = {
    tab,
    selectedRepo,
    gitUrl,
    image,
    selectedBuildSource,
    nameEdited,
  };
  const [filledFor, setFilledFor] = useState<typeof fillInputs | null>(null);
  const fillInputsChanged =
    filledFor === null ||
    filledFor.tab !== tab ||
    filledFor.selectedRepo !== selectedRepo ||
    filledFor.gitUrl !== gitUrl ||
    filledFor.image !== image ||
    filledFor.selectedBuildSource !== selectedBuildSource ||
    filledFor.nameEdited !== nameEdited;
  if (fillInputsChanged) {
    setFilledFor(fillInputs);
    if (!nameEdited) {
      if (tab === "github" && selectedRepo) {
        setFilledName(repoNameSlug(selectedRepo.fullName));
      } else if (tab === "git" && gitUrl) {
        const slug = gitUrlSlug(gitUrl);
        if (slug) setFilledName(slug);
      } else if (tab === "image" && image) {
        const slug = imageSlug(image);
        if (slug) setFilledName(slug);
      } else if (tab === "build-source" && selectedBuildSource) {
        setFilledName(selectedBuildSource.name);
      }
    }
  }

  // Any name but an empty one, sent as typed (w6/465): bex-api derives the
  // resource name from it, and compares the name itself for availability.
  const nameValid = name !== "";
  const resourceName = useResourceSlug(name);
  const {
    taken: nameTaken,
    suggestion: nameSuggestion,
    checking: checkingName,
  } = useServiceNameAvailability(name);

  // Same repo connected twice (or any other auto-filled slug that's already
  // taken): prefill the suggested free name instead of leaving the user to
  // notice and fix it by hand — the auto-fill above just set `name` to a taken
  // slug, this swaps it for the free alternative once the check settles. Never
  // fires once the user has actually typed (nameEdited), nor in a pass that
  // just re-filled: that pass's `name` is the one being replaced, and React
  // re-renders at once with the new one.
  // Adjusted during render — React's own "store information from previous
  // renders" pattern (state, not a ref: refs can't be read/written during
  // render either) — rather than a useEffect, so it swaps at most once per
  // taken name instead of looping.
  const [lastAutoSwappedName, setLastAutoSwappedName] = useState<string | null>(
    null,
  );
  if (
    !fillInputsChanged &&
    !nameEdited &&
    nameTaken &&
    nameSuggestion &&
    name !== nameSuggestion &&
    lastAutoSwappedName !== name
  ) {
    setLastAutoSwappedName(name);
    setFilledName(nameSuggestion);
  }

  return {
    name,
    nameValid,
    /** The resource name bex-api derives from the name; `null` while unknown. */
    resourceName,
    /** The resource name, when it differs from the name —
     *  the form's "Resource name: …" preview; `null` otherwise. */
    resourceNamePreview:
      resourceName !== null && resourceName !== name ? resourceName : null,
    nameTaken,
    nameSuggestion,
    checkingName,
    /** A keystroke in the name field. Clearing it re-enables auto-fill. */
    editName(value: string) {
      updateTypedName(() => value || null);
      if (value === "") setFilledName("");
    },
    /** The user accepted the suggested free name; treat it as hand-typed. */
    acceptSuggestion() {
      if (nameSuggestion) updateTypedName(() => nameSuggestion);
    },
  };
}
