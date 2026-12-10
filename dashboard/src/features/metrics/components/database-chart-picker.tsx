import { Check, ChevronDown } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/common/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import type {
  DatabaseChart,
  DatabaseChartId,
} from "@/features/metrics/lib/database-charts";

export function DatabaseChartPicker({
  charts,
  visible,
  onToggle,
}: {
  charts: readonly DatabaseChart[];
  visible: (chart: DatabaseChartId) => boolean;
  onToggle: (chart: DatabaseChartId) => void;
}) {
  const { t } = useTranslations();
  const label = t("metrics.databaseChartPicker");
  const searchLabel = t("metrics.databaseChartSearch");
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm" className="font-normal">
          {label}
          <ChevronDown aria-hidden className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" aria-label={label} className="w-72 p-0">
        <Command
          label={searchLabel}
          filter={(_id, query, terms = []) =>
            query
              .trim()
              .toLocaleLowerCase()
              .split(/\s+/)
              .every((word) =>
                terms.some((term) => term.toLocaleLowerCase().includes(word)),
              )
              ? 1
              : 0
          }
        >
          <CommandInput placeholder={searchLabel} />
          <CommandList label={label}>
            <CommandEmpty>{t("metrics.databaseChartSearchEmpty")}</CommandEmpty>
            <CommandGroup>
              {charts.map((chart) => {
                const checked = visible(chart.id);
                return (
                  <CommandItem
                    key={chart.id}
                    value={chart.id}
                    keywords={[
                      t(chart.title),
                      ...("keywords" in chart ? chart.keywords : []),
                    ]}
                    aria-checked={checked}
                    onSelect={() => onToggle(chart.id)}
                  >
                    <Check
                      aria-hidden
                      className={checked ? undefined : "invisible"}
                    />
                    {t(chart.title)}
                  </CommandItem>
                );
              })}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
