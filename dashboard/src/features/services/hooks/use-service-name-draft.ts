import { useState } from "react";
import { repoNameSlug, gitUrlSlug, imageSlug } from "@/common/lib/utils/slug";
import { useNameField } from "@/features/services/hooks/use-name-field";
import type { FormSource } from "@/features/services/hooks/use-repo-field";
import { useServiceNameAvailability } from "@/features/services/hooks/use-service-name-availability";
import { useResourceSlug } from "@/features/services/hooks/use-resource-slug";
import type { BuildSourceOption } from "@/features/services/hooks/use-build-sources";

/** What the chosen source names itself; empty while it has no name to give. */
function sourceName(
  { tab, selectedRepo, gitUrl, image }: FormSource,
  selectedBuildSource: BuildSourceOption | null,
): string {
  switch (tab) {
    case "github":
      return selectedRepo ? repoNameSlug(selectedRepo.fullName) : "";
    case "git":
      return gitUrlSlug(gitUrl);
    case "image":
      return imageSlug(image ?? "");
    case "build-source":
      return selectedBuildSource?.name ?? "";
  }
}

/**
 * The create-service name field: auto-filled from the chosen source, checked
 * for availability, and swapped to a free name when the derived one is taken.
 * A typed name, or an emptied one, stays while its source does
 * (`useNameField`).
 *
 * The three steps are order-dependent — the auto-fill sets `name`, the
 * availability check reads it, and the swap reacts to that check — so they are
 * kept in one hook rather than spread across the form.
 */
export function useServiceNameDraft({
  selectedBuildSource = null,
  ...source
}: FormSource & {
  selectedBuildSource?: BuildSourceOption | null;
}) {
  const { name, edited, propose, edit } = useNameField(
    source,
    sourceName(source, selectedBuildSource),
  );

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
  // fires once the user has edited the name.
  // Adjusted during render — React's own "store information from previous
  // renders" pattern (state, not a ref: refs can't be read/written during
  // render either) — rather than a useEffect, so it swaps at most once per
  // taken name instead of looping.
  const [lastAutoSwappedName, setLastAutoSwappedName] = useState<string | null>(
    null,
  );
  if (
    !edited &&
    nameTaken &&
    nameSuggestion &&
    name !== nameSuggestion &&
    lastAutoSwappedName !== name
  ) {
    setLastAutoSwappedName(name);
    propose(nameSuggestion);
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
    /** A keystroke in the name field. */
    editName: edit,
    /** The user accepted the suggested free name; treat it as hand-typed. */
    acceptSuggestion() {
      if (nameSuggestion) edit(nameSuggestion);
    },
  };
}
