import { useNavigate } from "@tanstack/react-router";
import { KeyValuePlanSection } from "@/features/keyvalue/components/key-value-plan-section";
import { useKeyValueDetail } from "@/features/keyvalue/lib/key-value-detail";

/**
 * A Key Value instance's full-page plan chooser, Render's `/r/<id>/plan`
 * (w3/127, docs/render-artifacts/key-value.md § Pages). No sidebar entry is
 * open and the layout draws no page heading (`"/plan": null` on Render);
 * Cancel and a confirmed plan change both return to Info at the bare URL.
 */
export function KeyValuePlanPage() {
  const { keyValue, refetch } = useKeyValueDetail();
  const navigate = useNavigate();

  const toInfo = () =>
    void navigate({
      to: "/keyvalue/$keyValueId",
      params: { keyValueId: keyValue.id },
    });

  return (
    <section id="plan" className="scroll-mt-6">
      <KeyValuePlanSection
        key={keyValue.id}
        keyValue={keyValue}
        onCancel={toInfo}
        onChanged={() => {
          void refetch();
          toInfo();
        }}
      />
    </section>
  );
}
