import type { TranslationEntry } from "@/i18n";

const koOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "조직",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "조직 페이지",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "워크스페이스",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "멤버",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "설정",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "조직",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "조직 워크스페이스",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "조직 멤버",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "조직 설정",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "조직에는 워크스페이스를 무제한으로 둘 수 있으며, 각 워크스페이스는 추가 비용 없이 조직의 플랜을 사용합니다.",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "소유자는 조직을 관리하고, 멤버는 조직의 워크스페이스에 참여하며, 게스트는 하나의 워크스페이스에만 접근합니다.",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "조직의 이름과 감사 로그입니다.",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "소유자",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "멤버",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "게스트",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "조직을 찾을 수 없습니다",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "존재하지 않거나, 이 조직의 멤버가 아닙니다.",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "조직을 불러오지 못했습니다",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "잠시 후 다시 시도하세요.",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "워크스페이스",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "모든 멤버가 공개 워크스페이스에 참여할 수 있습니다. 초대 전용 워크스페이스는 관리자의 초대가 필요합니다.",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "워크스페이스",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "공개 범위",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "기본",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "표시할 워크스페이스가 없습니다",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message: "이 조직에서 볼 수 있는 워크스페이스가 여기에 표시됩니다.",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "열기",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "참여",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "관리자로 참여",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "{workspace}에 참여했습니다.",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "이제 {workspace}의 관리자입니다.",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "{workspace}에 참여하지 못했습니다.",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "새 워크스페이스",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message: "첫 번째 관리자가 되며 바로 서비스를 만들 수 있습니다.",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "이름",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "조직",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "공개 범위",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "조직 플랜에 포함됨",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "{plan} 플랜, 추가 비용 없음",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "워크스페이스 만들기",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "소유자만 워크스페이스를 만들 수 있습니다",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message: "조직 소유자에게 이 조직의 워크스페이스 생성을 요청하세요.",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "워크스페이스로 돌아가기",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "취소",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "{workspace}을(를) 만들었습니다.",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "워크스페이스를 만들지 못했습니다.",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "멤버",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "조직의 모든 사람과 그들의 조직 역할입니다. 워크스페이스 역할은 각 워크스페이스에서 설정합니다.",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "멤버",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "역할",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "워크스페이스: {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "아직 워크스페이스에 속하지 않음",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "이 멤버를 제거할까요?",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "{identity}님을 이 조직에서 제거했습니다.",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "{identity}님을 이 조직에서 제거하지 못했습니다. 다시 시도하시겠어요?",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "{identity}의 역할이 이제 {role}입니다.",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "역할을 변경하지 못했습니다.",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "게스트에게는 멤버 목록이 표시되지 않습니다",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message: "조직의 소유자와 멤버만 조직에 누가 속해 있는지 볼 수 있습니다.",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "멤버를 불러오지 못했습니다",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "초대",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "{organization}에 팀원 초대",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "대기 중인 초대는 7일 후 만료됩니다.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "이메일 주소",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "올바른 이메일 주소를 입력하세요",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "역할",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "초대 보내기",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message: "죄송합니다. 초대를 보내지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "대기 중인 초대",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "이메일",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "조직 이름",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message: "조직의 모든 사람에게 워크스페이스 드롭다운에 표시됩니다.",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "저장",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "조직 이름을 {name}(으)로 변경했습니다.",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "조직 이름을 변경하지 못했습니다.",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "소유자만 조직 이름을 변경할 수 있습니다.",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "감사 로그",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "멤버, 워크스페이스, 설정 등 조직 자체의 이벤트를 CSV로 내보냅니다. 이 이벤트는 어떤 워크스페이스 로그에도 없으며, 한 번에 최대 {days}일까지 내보낼 수 있습니다.",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message: "이 조직이 존재하지 않거나, 이 조직의 멤버가 아닙니다.",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "이 조직에서 해당 작업을 할 권한이 없습니다.",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "조직에는 소유자가 최소 한 명 있어야 합니다. 먼저 다른 사람을 소유자로 지정하세요.",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "{workspace}의 마지막 관리자입니다. 먼저 다른 사람을 관리자로 지정하세요.",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "이 사람은 이미 조직에 속해 있습니다.",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "게스트는 조직의 워크스페이스 하나에만 속합니다. 더 많은 워크스페이스에 추가하려면 멤버로 지정하세요.",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "자신의 조직 역할은 변경할 수 없습니다. 다른 소유자에게 변경을 요청하세요.",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "자신을 조직에서 제거할 수 없습니다.",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "공개 또는 초대 전용을 선택하세요.",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "보안",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message: "이 조직의 모든 멤버에 대한 추가 보안 조치를 구성합니다.",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "소유자만 이 설정을 변경할 수 있습니다.",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "편집",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "저장",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "로그인 방법 강제",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message: "멤버가 선택한 방법 중 하나로 로그인하도록 요구합니다.",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "로그인 방법",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "이메일 및 비밀번호",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Google로 로그인",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "사용 설정된 모든 로그인 방법",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "이메일 및 비밀번호",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "비밀번호 또는 Google",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "{label} 로그인 요구",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "{label} 로그인을 요구하면 일부 멤버가 조직에 대한 접근 권한을 잃게 됩니다.",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "해당 멤버의 API 키도 비활성화되어, 이 키에 의존하는 서비스가 중단됩니다.",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message: "조직의 멤버는 {label} 로그인을 사용해야 합니다.",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "요약",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "멤버({total})",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "API 키({total})",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "SSH 키({total})",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "{label} 로그인 강제의 영향",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "멤버는 SSO로 다시 인증해야 합니다",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "API 키가 <critical>비활성화됩니다</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "SSH 키가 <critical>비활성화됩니다</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message: "이 API 키를 사용하는 API 호출은 키가 비활성화된 동안 실패합니다.",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "이 멤버들은 조직과 그 리소스에 접근하려면 SSO로 다시 인증해야 합니다.",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "이 API 키는 소유자가 SSO로 다시 인증할 때까지 <critical>비활성화됩니다</critical>.",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "이 SSH 키는 소유자가 필수 방법으로 로그인한 후 다시 추가할 때까지 <critical>비활성화됩니다</critical>.",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "이메일",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "API 키 소유자",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "SSH 키 소유자",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "마지막 사용",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "이름",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "확인하려면 아래에 {phrase}을(를) 입력하세요.",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "모든 로그인 방법 허용",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message: "조직의 멤버는 더 이상 {label} 로그인을 사용하지 않아도 됩니다.",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "대화 상자 닫기",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "{label}로 로그인",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "{label}로 로그인하기 전에는 조직에 싱글 사인온을 요구할 수 없습니다.",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "이제 {label} 로그인이 필수입니다.",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "{label} 로그인이 더 이상 필수가 아닙니다.",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "조직의 필수 인증 방법을 업데이트하지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "이 조직에 {label} 로그인을 요구하기 전에 먼저 해당 방법으로 로그인하세요. 그렇지 않으면 본인도 접근할 수 없게 됩니다.",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "로그인 방법 강제를 사용할 수 없습니다. 이 설치에서는 멤버의 로그인 방식을 확인할 수 없습니다.",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message: "조직의 요금제에 로그인 방법 강제가 포함되어 있지 않습니다.",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "2단계 인증(2FA) 강제",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message: "멤버가 두 번째 인증 수단으로 로그인해야 하는지 선택합니다.",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "2단계 인증 요구",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "옵션 선택",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "2FA 강제 안 함",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "모든 사용자에게 2FA 강제",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "2단계 인증 강제",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "멤버는 2단계 인증을 켤 때까지 조직과 그 리소스에 대한 접근 권한을 잃습니다.",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "2단계 인증을 켜지 않았습니다",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "직접 2단계 인증을 켜기 전에는 조직에 2단계 인증을 요구할 수 없습니다.",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "이제 2단계 인증을 강제합니다.",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "이제 2단계 인증 없이 로그인할 수 있습니다.",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "조직의 2단계 인증 설정을 업데이트하지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "이 작업을 수행할 권한이 없습니다.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "감사 로그 API 키",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "이 조직과 모든 워크스페이스의 감사 로그를 읽기 전용으로 볼 수 있는 API 키를 만드세요.",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "API 키 만들기",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message: "이 조직의 API 키를 관리할 권한이 없습니다.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "API 키를 불러오는 중…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "조직의 API 키를 불러올 수 없습니다.",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "다시 시도",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "발급된 API 키가 없습니다.",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "이름",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "키",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "생성일",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "마지막 사용",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "사용 안 함",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "{label} 작업",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "취소",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "API 키 취소",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message: "“{label}” 키는 더 이상 조직의 감사 로그에 접근할 수 없습니다.",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "닫기",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "API 키 취소",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "API 키를 취소할 수 없습니다. 다시 시도하세요.",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "API 키 만들기",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "API 키가 만들어졌습니다",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message: "API 키에 “agent”나 “laptop”처럼 고유한 이름을 지정하세요.",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "API 키 이름",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "이름",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "API 키 생성",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "닫기",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "완료",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "지금 이 API 키를 저장하세요. 다시 볼 수 없습니다.",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "API 키",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "API 키 복사",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "복사했습니다",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "키를 복사할 수 없습니다.",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "API 키를 만들 수 없습니다. 다시 시도하세요.",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "키를 너무 많이 만들었습니다. 나중에 다시 시도하세요.",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "{identity} 작업",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "세부 정보 보기",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "멤버 제거",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "멤버",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "초대 만료",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "{email} 작업",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "초대 취소",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "초대를 취소할까요?",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "<b>{email}</b>님에게 보낸 초대를 취소하면 더 이상 조직에 참여할 수 없습니다.",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "{email}님의 초대를 취소했습니다.",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message: "{email}님의 초대를 취소하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "소유자로 승격",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "소유자에서 강등",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "게스트로 변경",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "멤버로 변경",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "이 멤버를 승격할까요?",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "<who>{identity}</who>님을 승격할지 확인하세요",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "<b>{identity}</b>님을 <b>소유자</b>로 승격하면 조직의 민감한 정보에 접근할 수 있게 됩니다.",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "소유자로 승격",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "{identity}님을 소유자로 승격했습니다.",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message:
      "{identity}님을 소유자로 승격하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "{identity}님을 소유자에서 강등했습니다.",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message:
      "{identity}님을 소유자에서 강등하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "<who>{identity}</who>님을 제거할지 확인하세요",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "<b>{identity}</b>님을 조직에서 제거하면 조직의 모든 워크스페이스에서도 제거됩니다:",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "소유자",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "워크스페이스",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "워크스페이스 없음",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "이 멤버는 아직 워크스페이스에 초대되지 않았습니다.",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "로그인 및 인증 상태",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "로그인 상태를 불러오는 중…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "비밀번호",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "로그인함",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "로그인 안 함",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "2단계 인증",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "사용",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "사용 안 함",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "닫기",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "이메일 주소를 입력하세요",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "초대를 보냈습니다!",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "오류가 발생했습니다.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "다음 주소로 초대를 보내지 못했습니다: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "이 사용자는 이미 조직의 멤버입니다.",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "이 사용자는 이미 조직에 초대되었습니다.",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default koOrganizations;
