import { useEffect, useState } from "react";
import { dataBoundary } from "@/common/apollo/data-boundary";
import { useCapabilities } from "@/features/capabilities/capabilities-provider";
import { recoveryAvailable } from "@/common/hooks/recovery-coordinator";
import {
  useRecovery,
  useRecoveryEnvironment,
} from "@/common/hooks/use-recovery";
import type { LogFilters } from "./types";
import { LogSession, type LogSessionSnapshot } from "./log-session";

export function useLogSession(
  session: LogSession,
  filters: LogFilters,
): LogSessionSnapshot {
  const [snapshot, setSnapshot] = useState(session.snapshot());
  const environment = useRecoveryEnvironment();
  const capabilities = useCapabilities();
  const allowed = capabilities.allows("can_view_logs");
  const { reconnectStream, cancel } = useRecovery({
    attempt: async () => {
      if (!capabilities.allows("can_view_logs")) return;
      await session.start(filters);
    },
    maxAttempts: 1,
  });
  useEffect(() => session.subscribe(setSnapshot), [session]);
  useEffect(
    () => dataBoundary.registerResetHandler(() => session.stop(true)),
    [session],
  );
  // Another filter, or access that must be checked again, stops the stream.
  // The lines stay: session.start keeps them when the filters are the same.
  useEffect(() => {
    if (!allowed) return;
    void reconnectStream();
    return () => {
      cancel();
      session.stop();
    };
  }, [allowed, cancel, filters, reconnectStream, session]);
  useEffect(() => () => session.stop(true), [session]);
  const available = recoveryAvailable(environment);
  useEffect(() => {
    if (!available) session.stop();
  }, [available, session]);
  return snapshot;
}
