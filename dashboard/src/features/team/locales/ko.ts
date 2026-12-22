import type { TranslationEntry } from "@/i18n";

const koTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "팀",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "이 워크스페이스의 구성원과 각자가 할 수 있는 작업입니다. 이메일로 팀원을 초대하고 역할을 지정하세요. 역할은 모든 리소스에 적용됩니다.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "멤버 검색",
    description:
      "Accessible label for the member search field over the Team and org Members tables",
  },
  "team.searchPlaceholder": {
    message: "멤버 검색",
    description:
      "Placeholder for the member search field over the Team and org Members tables (Render's words)",
  },
  "team.emptyTitle": {
    message: "아직 멤버가 없습니다",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message: "이 워크스페이스에서 협업을 시작하려면 누군가를 초대하세요.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "일치하는 결과 없음",
    description:
      "Team or org Members table: the search matches no row (Render's words)",
  },
  "team.colMember": {
    message: "멤버 이메일",
    description:
      "Team table column header — the member's or invite's email (Render's words)",
  },
  "team.colRole": {
    message: "역할",
    description: "Team table column header — the member's role",
  },
  "team.invite": {
    message: "초대",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "팀원 초대",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "대기 중인 초대는 7일 후 만료됩니다.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "이메일 주소",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "올바른 이메일 주소를 입력하세요",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "역할",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "취소",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "초대 보내기",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "현재 요금제에서는 이 초대를 보낼 수 없습니다",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "요금제 변경",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "{plan} 요금제에서는 이 역할을 사용할 수 없습니다. 모든 역할을 사용하려면 업그레이드하세요.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.roleFor": {
    message: "{identity}의 역할",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "팀 멤버를 제거할까요?",
    description: "Title of Render's dialog removing another member",
  },
  "team.removeSuccess": {
    message: "{identity}님을 {workspace}에서 제거했습니다.",
    description: "Toast after another member is removed (Render's words)",
  },
  "team.removeError": {
    message:
      "죄송합니다. 이 팀 멤버를 제거하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Remove dialog: the removal failed without a server reason (Render's words)",
  },
  "team.lastAdminError": {
    message: "워크스페이스에는 관리자가 최소 한 명 있어야 합니다.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "내 역할을 <b>{role}</b>(으)로 변경",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "이 구성원의 역할을 <b>{role}</b>(으)로 변경",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "역할을 <a>관리자</a>로 변경하면 워크스페이스의 민감한 정보에 접근할 수 있습니다.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "이 구성원의 역할을 <a>관리자</a>로 변경하면 이 구성원이 워크스페이스의 민감한 정보에 접근할 수 있습니다.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "<a>{role}</a> 역할로는 더 이상 워크스페이스의 민감한 정보에 접근할 수 없습니다.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "이 작업은 되돌릴 수 없습니다.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "변경",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "워크스페이스에는 관리자가 최소 한 명 있어야 합니다",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "내 역할을 변경하려면 먼저 다른 구성원에게 <b>관리자</b> 역할을 지정하세요.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "내 역할이 {role}(으)로 변경되었습니다.",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity}님의 {workspace} 역할이 {role}(으)로 변경되었습니다.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message: "죄송합니다. 역할을 변경하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "죄송합니다. 이 구성원의 역할을 변경하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "뷰어",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "기여자",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "개발자",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "관리자",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "결제 담당자",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "뷰어",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "기여자",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "개발자",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "관리자",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "결제 담당자",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.resendInvite": {
    message: "초대 다시 보내기",
    description:
      "Pending invite row menu item: resend the invite (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "{email}로 초대를 다시 보냈습니다",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "초대를 다시 보내지 못했습니다",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used}/{limit}석",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_other": {
    message: "{count}석 사용 중",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "워크스페이스를 나갈까요?",
    description:
      "Title of Render's dialog leaving the workspace from your own row",
  },
  "team.leaveAction": {
    message: "워크스페이스 나가기",
    description:
      "Your own row's menu item and the Leave dialog's confirm button (Render's words)",
  },
  "team.leaveError": {
    message:
      "죄송합니다. 이 워크스페이스에서 나가지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Leave dialog: leaving failed without a server reason (Render's words)",
  },
  "team.you": {
    message: "나",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.mfaEnabledTooltip": {
    message: "2단계 인증 사용 중",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "확인 불가",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "이 멤버의 계정을 조회할 수 없습니다. 관리자가 제거하기 전까지 좌석을 계속 차지합니다.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "이미 사용된 초대입니다",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "초대가 만료되었습니다. 새 초대를 요청하세요",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "초대를 수락하지 못했습니다",
    description: "Toast when redeeming an invite token fails",
  },
  "team.errorTitle": {
    message: "팀을 불러오지 못했습니다",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "이 워크스페이스의 멤버를 불러오는 중 문제가 발생했습니다. 다시 시도하세요.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "뷰어",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "기여자",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "개발자",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "관리자",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "결제 담당자",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "2단계 인증 필요, 미사용",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "이 워크스페이스는 2단계 인증을 요구합니다. 이 멤버는 2FA를 사용 설정하기 전에는 접근할 수 없습니다.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "이메일 주소를 입력하세요",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "초대를 보냈습니다!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "오류가 발생했습니다.",
    description:
      "Title of the inline error in the invite dialog and in the Cancel invite, Leave and Remove dialogs (Render's words)",
  },
  "team.invitePartial": {
    message: "다음 주소로 초대를 보내지 못했습니다: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message: "죄송합니다. 초대를 보내지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "이 사용자는 이미 워크스페이스에 속해 있습니다.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.hobbyWall": {
    message:
      "{plan} 요금제로 업그레이드하면 팀원 수 제한 없이 협업할 수 있습니다.",
    description:
      "Footer of a Hobby workspace's Team card, beside the Pro badge and Upgrade, where Render hides Invite; {plan} is the Pro plan's name (Render's words, w10/081)",
  },
  "team.inviteSeatLimit": {
    message:
      "워크스페이스 좌석 한도를 초과했습니다. 업그레이드하거나 이메일 주소를 빼 주세요.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
  "team.invitePaymentInfo": {
    message: "멤버를 초대하기 전에 이 팀의 결제 정보를 추가해 주세요.",
    description:
      "Invite dialog: bex-api refused the invite because the workspace needs payment info, a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED) (Render's words, w10/071)",
  },
  "team.youSuffix": {
    message: "(나)",
    description:
      "Muted marker after the caller's own email in the Team table (Render's words)",
  },
  "team.rowActions": {
    message: "{identity} 작업",
    description:
      "Accessible name of a Team row's menu button, naming the member or invite",
  },
  "team.pendingInvite": {
    message: "대기 중인 초대",
    description:
      "Badge on a pending invite's row in the Team table (Render's words)",
  },
  "team.inviteExpires": {
    message: "{when} 만료",
    description:
      "Pending invite badge tooltip; {when} is a relative time such as 'in 7 days' (Render's words)",
  },
  "team.inviteExpired": {
    message: "{when} 만료됨",
    description:
      "Pending invite badge tooltip once the invite lapsed; {when} is a relative time such as '2 days ago' (Render's words)",
  },
  "team.resetSearch": {
    message: "검색 초기화",
    description:
      "Link clearing a Team or org Members search that matched nothing (Render's words)",
  },
  "team.inviteSearched": {
    message: "{email} 초대",
    description:
      "Link opening the invite dialog with the searched address when a Team search for a valid email matches nothing (Render's words)",
  },
  "team.removeAction": {
    message: "팀 멤버 제거",
    description:
      "Another member's row menu item and the Remove dialog's confirm button (Render's words)",
  },
  "team.cancelInviteAction": {
    message: "초대 취소",
    description:
      "Pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "team.cancelInviteTitle": {
    message: "초대를 취소할까요?",
    description: "Title of Render's dialog cancelling a pending invite",
  },
  "team.cancelInviteBody": {
    message:
      "초대를 취소하면 <b>{email}</b>님은 더 이상 워크스페이스에 참여할 수 없습니다.",
    description:
      "Body of the Cancel invite dialog; <b> marks the invited email (Render's words)",
  },
  "team.cancelInviteSuccess": {
    message: "{email}님의 {workspace} 참여 초대를 취소했습니다.",
    description: "Toast after a pending invite is cancelled (Render's words)",
  },
  "team.cancelInviteError": {
    message: "죄송합니다. 초대를 취소하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Cancel invite dialog: cancelling failed without a server reason (Render's words)",
  },
  "team.leaveBody": {
    message: "이 워크스페이스의 리소스에 더 이상 액세스할 수 없습니다.",
    description: "Body of the Leave workspace dialog (Render's words)",
  },
  "team.leaveSuccess": {
    message: "{workspace}에서 나갔습니다.",
    description: "Toast after you leave a workspace (Render's words)",
  },
  "team.removeBody": {
    message:
      "이 멤버는 이 워크스페이스의 리소스에 더 이상 액세스할 수 없습니다.",
    description: "Body of the Remove team member dialog (Render's words)",
  },
  "team.removeKeysBody": {
    message:
      "<b>{identity}</b>님의 Git 자격 증명이나 API 키를 사용하는 서비스나 워크플로를 반드시 업데이트하세요.",
    description:
      "Remove dialog: removal also ends the member's API keys here (w2/m163), so whatever uses them must be updated; <b> marks the member (Render's words)",
  },
  "team.lastAdminLeaveBody": {
    message:
      "워크스페이스를 나가려면 먼저 다른 구성원에게 <b>관리자</b> 역할을 지정하세요.",
    description:
      "Body of the last-admin dialog when the only Admin chooses Leave workspace; <b> marks the role name (Render's words)",
  },
  "team.fieldRoleHelp": {
    message: "<a>멤버 역할</a>에 대해 자세히 알아보세요.",
    description:
      "Help under the invite dialog's role picker; <a> links to the members docs (Render's words)",
  },
  "team.roleDescription.VIEWER": {
    message: "워크스페이스 리소스를 보기만 할 수 있습니다",
    description:
      "The Viewer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.CONTRIBUTOR": {
    message: "기존 리소스에 대한 제한된 관리 권한이 있습니다",
    description:
      "The Contributor role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.DEVELOPER": {
    message:
      "워크스페이스 리소스에 대한 전체 액세스 권한이 있습니다(보호된 환경 제외)",
    description:
      "The Developer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.ADMIN": {
    message:
      "모든 워크스페이스 리소스, 설정, 결제에 대한 전체 액세스 권한이 있습니다",
    description:
      "The Admin role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.BILLING": {
    message: "워크스페이스의 청구 및 결제 정보를 관리합니다",
    description:
      "The Billing role's description under it in the role pickers (Render's words)",
  },
};

export default koTeam;
