import { AuthStateScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "@/features/navigation/open-page";

export default function NotFound() {
  return (
    <AuthStateScreen
      titleKey="common.notFoundTitle"
      actionKey="common.backToStatus"
      onAction={backToStatus}
    />
  );
}
