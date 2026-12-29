import { shownName } from "@/common/lib/utils/shown-name";
import { useRef, useState, type ReactNode, type RefObject } from "react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { PLACEHOLDER_SENTINEL } from "@/common/lib/i18n-placeholder";
import {
  deriveServiceType,
  SERVICE_TYPE_LABEL,
  serviceSudoPhrase,
} from "@/features/services/lib/service-type";
import type { ServiceView, LifecycleAction } from "@/features/services/types";
import type { ProtectedActionResult } from "@/features/services/lib/protected-confirmation";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import {
  useBoundActionConfirm,
  type ActionConfirmBinding,
} from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { NamedToast } from "@/features/services/components/named-toast";

export interface ServiceLifecycleControlProps {
  service: ServiceView;
  pending: LifecycleAction | null;
  onRun: (
    action: LifecycleAction,
    service: ServiceView,
    confirmation?: string,
  ) => Promise<ProtectedActionResult>;
}

export interface SuspendServiceDialogOptions extends ServiceLifecycleControlProps {
  /** Whether the caller's own controls need the service's serverActions while
   *  the dialog is closed: Settings' button always, a row only while its menu
   *  is open (w22/135). The open dialog asks either way. */
  asking: boolean;
  /** Where focus returns on close, when the control that opened the dialog is
   *  gone by then (a menu item). */
  returnFocusRef?: RefObject<HTMLElement | null>;
}

export interface SuspendServiceDialog {
  /** Why `verb` cannot run now, from the one serverActions answer the dialog
   *  and the caller's controls share; "Checking…" while nothing asks. */
  reason: (verb: "suspend" | "resume") => string | undefined;
  /** The permission recheck or the suspend itself is in flight. */
  busy: boolean;
  openDialog: () => void;
  dialog: ReactNode;
}

/**
 * Render's "Suspend <Type>" dialog, one for Settings' button (w1/m1200) and a
 * service row's menu item (w1/292): "Please confirm you would like to suspend
 * <name>.", whose confirm waits for "sudo suspend <type words>
 * <name>". A protected environment's server-issued phrase replaces Render's in
 * the same dialog when the server asks. The confirmation follows serverActions
 * (w6/m143) and is rechecked before it dispatches (w4/m159).
 *
 * The dialog asks serverActions while it is open, and while `asking` says the
 * caller's controls need it: a row's menu closes as its Suspend opens this
 * dialog, and the confirm waits on the answer (w22/135).
 */
export function useSuspendServiceDialog({
  service,
  pending,
  onRun,
  asking,
  returnFocusRef,
}: SuspendServiceDialogOptions): SuspendServiceDialog {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const {
    pending: confirmBinding,
    blockedReason,
    openConfirm,
    clearConfirm,
    recheckBeforeDispatch,
    isIntentCurrent,
  } = useBoundActionConfirm({ resourceId: service.id });
  const open = confirmBinding?.action === "suspend";
  const actions = useServerActions(
    asking || open ? service.id : null,
    service.suspended,
  );
  const reason = (verb: "suspend" | "resume") =>
    projectionReason(actions, currentWorkspaceId, service.id, verb, t);
  // Not the caller's current verb: an open Suspend dialog outlives the row's
  // item turning into Resume when someone else suspends the service.
  const permissionReason = reason("suspend");
  const [typed, setTyped] = useState("");
  const phraseField = useRef<HTMLInputElement>(null);
  // The phrase a protected environment issued for the open confirmation; it
  // replaces Render's own until the dialog closes.
  const [storedRequired, setRequired] = useState<{
    binding: ActionConfirmBinding;
    confirmation: string;
  } | null>(null);
  const requiredConfirmation =
    storedRequired?.binding === confirmBinding
      ? storedRequired.confirmation
      : null;
  const [checking, setChecking] = useState(false);
  const busy = pending !== null || checking;

  // An open confirmation survives a routine permission refresh but cannot
  // dispatch until access is fresh again (w4/m159). Once dispatched, the
  // action's own success re-asks the projection (the state changed), so its
  // new answer says nothing about the call in flight (w4/m578).
  const confirmBlocked = blockedReason ?? (busy ? undefined : permissionReason);
  const label = t("services.suspendServiceType", {
    type: t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)]),
  });
  const expected =
    requiredConfirmation ?? serviceSudoPhrase("suspend", service);

  function closeConfirm() {
    clearConfirm();
    setRequired(null);
    setTyped("");
  }

  async function runSuspend() {
    const binding = confirmBinding;
    if (!binding || busy || binding.action !== "suspend") return;
    if (!sudoCommandMatches(typed, expected)) return;
    setChecking(true);
    try {
      const { ok } = await recheckBeforeDispatch(binding);
      if (!ok) return;
      const result = requiredConfirmation
        ? await onRun("suspend", service, requiredConfirmation)
        : await onRun("suspend", service);
      // The mutation already ran: follow its result unless the context
      // changed. A protected re-prompt still rechecks before it dispatches.
      if (!isIntentCurrent(binding)) return;
      if (result.status === "confirmation_required") {
        setRequired({ binding, confirmation: result.confirmation });
        setTyped("");
      } else if (result.status === "success" || !requiredConfirmation) {
        closeConfirm();
      }
    } finally {
      setChecking(false);
    }
  }

  return {
    reason,
    busy,
    openDialog: () => {
      if (busy || permissionReason) return;
      // An access change closes the dialog without closeConfirm.
      setTyped("");
      openConfirm("suspend");
    },
    dialog: (
      <ConfirmDialog
        open={open}
        onOpenChange={(open) => !open && closeConfirm()}
        title={label}
        description={
          requiredConfirmation ? (
            t("services.protectedConfirmationBody", {
              name: shownName(service.name, service.id),
            })
          ) : (
            <NamedToast
              text={t("services.suspendConfirmBody", {
                name: PLACEHOLDER_SENTINEL,
              })}
              name={shownName(service.name, service.id)}
            />
          )
        }
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={label}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={
          !!confirmBlocked || !sudoCommandMatches(typed, expected)
        }
        onConfirm={() => void runSuspend()}
        initialFocusRef={phraseField}
        returnFocusRef={returnFocusRef}
      >
        <SudoCommandField
          id="service-suspend-confirm"
          promptKey={
            requiredConfirmation
              ? "services.protectedConfirmationPrompt"
              : "services.suspendConfirmPrompt"
          }
          phrase={expected}
          value={typed}
          onValueChange={setTyped}
          hideLabel
          inputRef={phraseField}
        />
        <ConfirmGateStatus reason={confirmBlocked} />
      </ConfirmDialog>
    ),
  };
}
