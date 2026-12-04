import { ShellFrame } from "@/common/components/shell-frame";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * The sample terminal a Free service's Shell shows behind Render's upgrade
 * dialog (w1/m693; Render's `ServiceShellStarter`, docs/render-artifacts/
 * shell-page.md § Free plan): Render's welcome lines with bex's name, ending
 * at the service's `{id}:/#` prompt and a blinking block cursor. Static text
 * in the Shell's own terminal box at Render's 300 px (w1/m763), the colours
 * and font of its xterm.js, so it connects to nothing.
 */
export function ShellSampleTerminal({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  const lines = [
    <>
      <span className="text-emerald-400">==&gt;</span>{" "}
      {t("services.shellSampleWelcome")}
    </>,
    "",
    t("services.shellSampleIntro"),
    ` - ${t("services.shellSampleInteract")}`,
    " - ...",
    "",
    `🧑‍🚀 ${t("services.shellSampleCareful")}`,
    "",
    `${serviceId}:/#`,
  ];
  return (
    <ShellFrame testId="shell-sample-terminal" bar={false} size="sample">
      <div className="absolute inset-0 overflow-hidden p-2.5 font-mono text-[13px] whitespace-pre-wrap break-words text-[#e5e5e5]">
        {lines.map((line, index) => (
          // A fixed list that never reorders, so its index is its key.
          <div key={index} className="min-h-[22px] leading-[22px]">
            {line}
            {index === lines.length - 1 ? (
              <span
                aria-hidden="true"
                className="ml-2 inline-block h-4 w-2 animate-pulse bg-[#e5e5e5] align-middle"
              />
            ) : null}
          </div>
        ))}
      </div>
    </ShellFrame>
  );
}
