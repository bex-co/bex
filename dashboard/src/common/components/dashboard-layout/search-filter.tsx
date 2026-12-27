import type { ReactNode } from "react";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
import { useTranslations } from "@/common/hooks/use-translations";
import { focusSearchField, keepKeysFromPalette } from "./search-focus";
import type { SearchGroup } from "./search-matching";

/** What the results are narrowed to: one heading, or all of them. */
export type SearchFilterValue = "all" | "shortcuts" | SearchGroup;

/**
 * Render's filter strip over the results it narrows: All, then a tab per
 * heading, one without matches disabled. It shows only over a query's results.
 */
export function SearchFilter({
  shown,
  value,
  onValueChange,
  tabs,
  children,
}: {
  shown: boolean;
  value: SearchFilterValue;
  onValueChange: (value: SearchFilterValue) => void;
  tabs: readonly {
    value: SearchFilterValue;
    label: string;
    disabled: boolean;
  }[];
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <Tabs
      value={value}
      onValueChange={(next) => onValueChange(next as SearchFilterValue)}
      className="min-h-0 gap-0"
    >
      {shown ? (
        <div className="shrink-0 overflow-x-auto border-b px-2 py-1.5 scrollbar-none">
          <TabsList
            aria-label={t("common.topbarSearchFilter")}
            className="w-max pointer-coarse:h-11"
            onKeyDown={(event) => {
              keepKeysFromPalette(event);
              // Up and Down move through the results, which Enter then opens
              // from the field.
              if (event.key === "ArrowDown" || event.key === "ArrowUp")
                focusSearchField(event.currentTarget);
            }}
          >
            {tabs.map((tab) => (
              <TabsTrigger
                key={tab.value}
                value={tab.value}
                disabled={tab.disabled}
                // A click leaves focus in the field, for typing and the arrow
                // keys: Radix would move it here on the press.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => onValueChange(tab.value)}
                className="text-xs"
              >
                {tab.label}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
      ) : null}
      <TabsContent
        value={value}
        // The field drives the results: they are no tab stop of their own.
        tabIndex={-1}
        className="min-h-0"
        {...(shown ? {} : { role: undefined, "aria-labelledby": undefined })}
      >
        {children}
      </TabsContent>
    </Tabs>
  );
}
