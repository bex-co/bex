import { UserAvatar } from "@/features/avatars/components/avatar";
import type { AvatarSize } from "@/features/avatars/lib/avatar-utils";
import type { LoginRequirementMemberView } from "@/features/workspaces/types";

/**
 * One member of a login requirement's lists, the members dialog's and the
 * confirmation's, as Render draws both (w1/217,
 * docs/render-artifacts/workspace-2fa-reminders.md): the avatar at `small`
 * (the member's upload, else their Gravatar, else their monogram) and the
 * email, which truncates. A member bex has no email for reads by name, else
 * by id. The org's "Require …" dialog draws it at `medium`, as Render's
 * (w1/m792).
 */
export function LoginRequirementMember({
  member,
  size = "small",
}: {
  member: Pick<LoginRequirementMemberView, "email" | "avatarDownload"> &
    Partial<Pick<LoginRequirementMemberView, "name" | "userId">>;
  size?: AvatarSize;
}) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <UserAvatar
        email={member.email}
        imageURL={member.avatarDownload?.url}
        size={size}
      />
      <span className="min-w-0 truncate">
        {member.email || member.name || member.userId}
      </span>
    </span>
  );
}
