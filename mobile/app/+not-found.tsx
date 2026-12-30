import { AuthStateScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "@/features/navigation/open-page";
import { useTappedAlert } from "@/features/notifications/use-tapped-alert";

export default function NotFound() {
  useTappedAlert();
  return (
    <AuthStateScreen
      titleKey="common.notFoundTitle"
      actionKey="common.backToStatus"
      onAction={backToStatus}
    />
  );
}
