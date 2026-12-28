import { SetStartCommandDocument } from "@/graphql/definitions";
import { useFieldMutation } from "@/features/services/hooks/use-field-mutation";

export interface UseStartCommandResult {
  setStartCommand: (id: string, command: string) => Promise<boolean>;
  busy: boolean;
}

/**
 * Wires the Build & Deploy Start/Docker Command editor to bex-api. The toasts
 * name the field the card shows (w4/357).
 */
export function useStartCommand(toasts: {
  success: string;
  error: string;
}): UseStartCommandResult {
  const { run, busy } = useFieldMutation(
    SetStartCommandDocument,
    (id: string, command: string) => ({ id, command }),
    toasts,
    (data) => data.setStartCommand,
  );

  return { setStartCommand: run, busy };
}
