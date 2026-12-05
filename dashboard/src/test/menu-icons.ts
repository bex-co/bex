import { screen } from "@testing-library/react";

/**
 * Each open menu item's words, its lucide icon and that icon's `aria-hidden`,
 * for a menu that marks every choice with an icon.
 */
export function menuItemIcons() {
  return screen.getAllByRole("menuitem").map((item) => {
    const icon = item.querySelector("svg");
    return [
      item.textContent,
      [...(icon?.classList ?? [])].find((name) => name.startsWith("lucide-")),
      icon?.getAttribute("aria-hidden"),
    ];
  });
}
