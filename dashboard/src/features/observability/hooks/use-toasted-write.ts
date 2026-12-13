import { useCallback, useState } from "react";
import { toast } from "sonner";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

/**
 * Runs one write with a busy flag. It resolves null once the write is done
 * (toasted), else the reason, which the calling dialog shows in itself.
 */
export function useToastedWrite() {
  const [busy, setBusy] = useState(false);
  const run = useCallback(
    async (
      work: () => Promise<unknown>,
      success: string,
      failure: string,
    ): Promise<string | null> => {
      setBusy(true);
      try {
        await work();
        toast.success(success);
        return null;
      } catch (err) {
        return mutationErrorMessage(err, failure);
      } finally {
        setBusy(false);
      }
    },
    [],
  );
  return { run, busy };
}
