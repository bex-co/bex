import { Maximize2, Minimize2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Render's Maximize button: full screen, or back.
 *
 * - **`logs`**, a log explorer's (w9/003): an icon whose hints name its `M`
 *   key, leaving full screen as "Exit full screen" (`M` or `Esc`).
 * - **`shell`**, a service Shell's (w1/m763): Render's secondary "Maximize"
 *   and ghost "Minimize", with their icons and their label at every width
 *   (w1/235).
 */
export function MaximizeButton({
  maximized,
  onToggle,
  surface,
  disabled,
  className,
}: {
  maximized: boolean;
  onToggle?: () => void;
  surface: "logs" | "shell";
  disabled?: boolean;
  className?: string;
}) {
  const { t } = useTranslations();
  const icon = maximized ? <Minimize2 /> : <Maximize2 />;
  if (surface === "logs") {
    return (
      <Button
        variant="outline"
        size="icon-sm"
        className={className}
        aria-label={maximized ? t("logs.minimize") : t("logs.maximize")}
        aria-keyshortcuts="M"
        title={maximized ? t("logs.minimizeHint") : t("logs.maximizeHint")}
        disabled={disabled}
        onClick={onToggle}
      >
        {icon}
      </Button>
    );
  }
  const label = maximized ? t("services.shellMinimize") : t("logs.maximize");
  return (
    <Button
      variant={maximized ? "ghost" : "secondary"}
      size="sm"
      className={className}
      disabled={disabled}
      onClick={onToggle}
    >
      {icon}
      {label}
    </Button>
  );
}
