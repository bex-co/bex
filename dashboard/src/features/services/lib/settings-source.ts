import type { Translate } from "@/common/hooks/use-translations";
import {
  deriveServiceType,
  isStaticSiteType,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";

interface SettingsSource {
  repo?: string | null;
  buildSourceId?: string | null;
}

export function isImageSettingsSource(
  source: SettingsSource,
  serviceType: string,
): boolean {
  return (
    !source.repo && !source.buildSourceId && !isStaticSiteType(serviceType)
  );
}

export function settingsSourceTitleKey(image: boolean) {
  return image ? "services.sourceImageTitle" : "services.buildTitle";
}

export function settingsSourceDescription(
  image: boolean,
  serviceType: string,
  t: Translate,
) {
  const type = t(SERVICE_TYPE_LABEL[deriveServiceType(serviceType)]);
  return t(
    image
      ? "services.sourceImageDescription"
      : "services.sourceBuildDescription",
    { type },
  );
}
