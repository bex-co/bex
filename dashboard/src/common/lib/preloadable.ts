import {
  createElement,
  useEffect,
  useState,
  type ComponentType,
  type ReactNode,
} from "react";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";

/** Share an import across hover, navigation and mount. A failed speculative
 * request must leave the next attempt free to start a new import. */
export function createPreloadable<T>(load: () => Promise<T>) {
  let loaded: T | null = null;
  let pending: Promise<T> | undefined;
  const preload = () =>
    (pending ??= load().then(
      (value) => (loaded = value),
      (error) => {
        pending = undefined;
        throw error;
      },
    ));
  return { preload, read: () => loaded };
}

/** Use the server placeholder during hydration. Later navigations can render
 * the preloaded component synchronously without an intermediate fallback. */
export function createClientChunk<P extends object>(
  load: (() => Promise<ComponentType<P>>) | undefined,
) {
  const chunk = load && createPreloadable(load);
  function Component({ fallback, ...props }: P & { fallback: ReactNode }) {
    const hydrated = useIsHydrated();
    const [component, setComponent] = useState(() => chunk?.read() ?? null);
    const [failure, setFailure] = useState<Error>();
    useEffect(() => {
      if (!chunk || component) return;
      let mounted = true;
      // A pending hover import can fail after the click. Retry once for a
      // mounted page, then surface the error through the route boundary.
      void chunk
        .preload()
        .catch(() => (mounted ? chunk.preload() : null))
        .then(
          (value) => {
            if (mounted && value) setComponent(() => value);
          },
          (error) => {
            if (mounted)
              setFailure(
                error instanceof Error ? error : new Error(String(error)),
              );
          },
        );
      return () => {
        mounted = false;
      };
    }, [component]);
    if (failure) throw failure;
    return hydrated && component
      ? createElement(component, props as P)
      : fallback;
  }
  return {
    preload: () => chunk?.preload().catch(() => undefined),
    ready: () => !!chunk?.read(),
    Component,
  };
}
