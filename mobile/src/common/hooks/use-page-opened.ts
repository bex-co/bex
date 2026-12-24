import { useEffect, useRef } from "react";
import { useNavigationContainerRef } from "expo-router";

type Screens = {
  index?: number;
  routes: readonly { key?: string; state?: Screens }[];
};

/** The keys of the screens in front, from the root down to the page. */
function inFront(screens: Screens | undefined): string {
  if (!screens) return "";
  const { index = screens.routes.length - 1, routes } = screens;
  return `${routes[index].key}/${inFront(routes[index].state)}`;
}

/**
 * Calls back when a link, an alert or the app itself opens a page, also the
 * page that is already in front. Screens that are put up at the start, or
 * taken down for a workspace switch, open no page.
 */
export function usePageOpened(onOpened: () => void): void {
  const navigation = useNavigationContainerRef();
  const latest = useRef(onOpened);
  latest.current = onOpened;
  useEffect(() => {
    let shown = inFront(navigation.getRootState());
    return navigation.addListener("state", () => {
      const before = shown;
      shown = inFront(navigation.getRootState());
      const nested = shown.startsWith(before) || before.startsWith(shown);
      if (shown === before || !nested) latest.current();
    });
  }, [navigation]);
}
