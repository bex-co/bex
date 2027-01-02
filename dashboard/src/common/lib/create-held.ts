import type { Translate } from "@/common/hooks/use-translations";

/** Why Submit is held, by something that is no field to fill in. */
export interface CreateHeld {
  reason: string;
  /** Makes the reason a button that takes the user, and focus, there. */
  fieldId?: string | null;
  /** The summary is what is waited for: the reason stands in its place, as
   *  wide as its loading bar, so the bar keeps its height on a phone when the
   *  price arrives. */
  forSummary?: boolean;
}

/** A form with no plan to create on, yet or at all. */
export function heldByPlans(loading: boolean, t: Translate): CreateHeld {
  return loading
    ? { reason: t("common.createBlockedLoadingPlans"), forSummary: true }
    : { reason: t("common.createBlockedPlans") };
}
