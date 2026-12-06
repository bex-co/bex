import { useState } from "react";

/** A Security setting's state: idle, editing, or one of its dialogs. */
export type SecuritySettingState<Dialog extends string> =
  | "idle"
  | "editing"
  | Dialog;

/**
 * What both org Security settings share (w1/m792), as Render's sections do:
 * the saved value while idle, a draft from Edit, Save only once the draft
 * differs, and Cancel or a dialog's Close putting the saved value back.
 */
export function useSecuritySettingDraft<Value, Dialog extends string>(
  saved: Value,
) {
  const [state, setState] = useState<SecuritySettingState<Dialog>>("idle");
  const [draft, setDraft] = useState<Value>(saved);
  const [error, setError] = useState<string | null>(null);
  const value = state === "idle" ? saved : draft;
  return {
    state,
    setState,
    draft,
    error,
    setError,
    /** What the control shows: the saved value while idle. */
    value,
    saved,
    canSave: value !== saved,
    change: setDraft,
    edit: () => {
      setDraft(saved);
      setError(null);
      setState("editing");
    },
    /** Cancel and Close: the saved value back, and idle. */
    cancel: () => {
      setState("idle");
      setError(null);
    },
  };
}

/** What a setting's form and buttons read from its hook. */
export interface SecuritySettingSection {
  state: string;
  canSave: boolean;
  submitting: boolean;
  /** The failure line under the setting. */
  error: string | null;
  edit: () => void;
  cancel: () => void;
  save: () => void;
}
