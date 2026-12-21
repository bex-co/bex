import { useCallback, useState } from "react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

export type RevealKind = "env" | "file";

export interface SensitiveReveals {
  /**
   * The revealed plaintext, or undefined while the value is still masked.
   * The same function until a value is revealed or masked, so a memo can
   * depend on it.
   */
  value: (kind: RevealKind, name: string) => string | undefined;
  /** True while this one value's reveal request is in flight. */
  busy: (kind: RevealKind, name: string) => boolean;
  /** Reveals the value, or re-masks it when it is already showing. */
  toggle: (kind: RevealKind, name: string) => void;
  /** Re-masks every revealed value, or only one kind when one card saves. */
  clear: (kind?: RevealKind) => void;
}

type RevealedValues = Readonly<Record<string, string>>;

type RevealStore = {
  generation: number;
  values: RevealedValues;
  pending: string | null;
};

const NO_VALUES: RevealedValues = {};

/**
 * Reveal state for the masked env-var and secret-file rows. Both kinds are one
 * name→plaintext map under a composite key, so the reveal/hide/in-flight rules
 * are written once instead of once per kind. Access-generation bumps and loss of
 * can_view_sensitive clear every reveal (w6/m144) by discarding a stale store
 * without an effect-driven reset.
 */
export function useSensitiveReveals(
  reveal: Record<RevealKind, (name: string) => Promise<string>>,
  onError: (kind: RevealKind, err: unknown) => void,
): SensitiveReveals {
  const { generation, canViewSensitive } = useCapabilities();
  const [store, setStore] = useState<RevealStore>({
    generation,
    values: {},
    pending: null,
  });

  const active =
    canViewSensitive && store.generation === generation
      ? store
      : { generation, values: NO_VALUES, pending: null };

  const values = active.values;
  const value = useCallback(
    (kind: RevealKind, name: string) => values[`${kind}:${name}`],
    [values],
  );

  return {
    value,
    busy: (kind, name) => active.pending === `${kind}:${name}`,
    clear: (kind) =>
      setStore((current) => {
        if (!canViewSensitive || current.generation !== generation || !kind) {
          return current.generation === generation &&
            current.pending === null &&
            Object.keys(current.values).length === 0
            ? current
            : { generation, values: {}, pending: null };
        }
        const prefix = `${kind}:`;
        const hadPending = current.pending?.startsWith(prefix) ?? false;
        const entries = Object.entries(current.values);
        const kept = entries.filter(([key]) => !key.startsWith(prefix));
        if (!hadPending && kept.length === entries.length) return current;
        return {
          generation,
          pending: hadPending ? null : current.pending,
          values: Object.fromEntries(kept),
        };
      }),
    toggle: (kind, name) => {
      if (!canViewSensitive) return;
      const id = `${kind}:${name}`;
      if (active.values[id] !== undefined) {
        setStore({
          generation,
          pending: null,
          values: Object.fromEntries(
            Object.entries(active.values).filter(([key]) => key !== id),
          ),
        });
        return;
      }
      setStore({ generation, values: active.values, pending: id });
      void reveal[kind](name)
        .then((value) =>
          setStore((current) => {
            if (current.generation !== generation) {
              return { generation, values: {}, pending: null };
            }
            return {
              generation,
              pending: null,
              values: { ...current.values, [id]: value },
            };
          }),
        )
        .catch((err: unknown) => {
          onError(kind, err);
          setStore((current) =>
            current.generation === generation
              ? { ...current, pending: null }
              : { generation, values: {}, pending: null },
          );
        });
    },
  };
}
