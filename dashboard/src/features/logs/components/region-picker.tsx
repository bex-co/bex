import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { useTranslations } from "@/common/hooks/use-translations";
import { regionLabel } from "@/common/lib/region-label";

/**
 * A project observability view's Region picker (w8/427): Render's, which a
 * view's toolbar shows only while the project's resources are in more than
 * one region. Its button names the region the view reads (`Region: …`), and
 * its list the project's regions, the one holding the most first.
 */
export function RegionPicker({
  regions,
  region,
  onRegionChange,
}: {
  regions: readonly string[];
  region: string;
  onRegionChange: (region: string) => void;
}) {
  const { t } = useTranslations();
  return (
    <Select value={region} onValueChange={onRegionChange}>
      <SelectTrigger
        size="sm"
        // A phone's log toolbar shares its second row between the range and
        // the region, so neither pushes the other onto a row of its own.
        className="w-auto min-w-36 max-sm:min-w-0 max-sm:flex-1"
        aria-label={t("logs.regionPickerLabel", {
          region: regionLabel(region, t),
        })}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent align="end">
        {regions.map((r) => (
          <SelectItem key={r} value={r}>
            {regionLabel(r, t)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
