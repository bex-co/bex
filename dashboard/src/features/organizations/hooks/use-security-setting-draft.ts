import { useRef, useState, type RefObject } from "react";
import { useFocusNext } from "@/common/hooks/use-focus-next";

/** A Security setting's state: idle, editing, or one of its dialogs. */
export type SecuritySettingState<Dialog extends string> =
  "idle" | "editing" | Dialog;

/**
 * What both org Security settings share (w1/m792), as Render's sections do:
 * the saved value while idle, a draft from Edit, Save only once the draft
 * differs, and Cancel or a dialog's Close putting the saved value back. Back
 * to idle, the keyboard is on Edit (w3-routine/396).
 */
export function useSecuritySettingDraft<Value, Dialog extends string>(
  saved: Value,
) {
  const [state, setState] = useState<SecuritySettingState<Dialog>>("idle");
  const [draft, setDraft] = useState<Value>(saved);
  const [error, setError] = useState<string | null>(null);
  const editRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const value = state === "idle" ? saved : draft;
  const close = () => {
    setState("idle");
    focusNext(() => editRef.current);
  };
  return {
    editRef,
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
    /** A written change: idle again. */
    close,
    /** Cancel and Close: the saved value back, and idle. */
    cancel: () => {
      close();
      setError(null);
    },
  };
}

/** What a setting's form and buttons read from its hook. */
export interface SecuritySettingSection {
  /** Edit, while the setting is idle. Its dialogs give the focus back to it:
   *  they open from Save, which has gone by then. */
  editRef: RefObject<HTMLButtonElement | null>;
  state: string;
  canSave: boolean;
  submitting: boolean;
  /** The failure line under the setting. */
  error: string | null;
  edit: () => void;
  cancel: () => void;
  save: () => void;
}
