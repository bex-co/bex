import type { TranslationEntry } from "@/i18n";

const koInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "워크스페이스 초대",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message: "워크스페이스 초대를 확인하려면 계정을 만들거나 로그인하세요.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "가입",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "로그인",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "워크스페이스 참여",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "나중에",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "bex로 계속",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "초대를 사용할 수 없습니다",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "이 초대 링크가 올바르지 않거나 취소되었습니다. 워크스페이스 관리자에게 새 초대를 요청하세요.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "이 초대가 만료되었습니다. 워크스페이스 관리자에게 다시 보내 달라고 요청하세요.",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "이 초대는 이미 사용되었습니다. 참여한 계정으로 로그인하거나 새 초대를 요청하세요.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "이 워크스페이스는 현재 요금제에서 멤버를 더 받을 수 없습니다. 워크스페이스 관리자에게 요금제와 좌석을 확인해 달라고 요청한 후 다시 시도하세요.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "요청을 완료하지 못했습니다. 초대는 이 탭에 저장되어 있습니다. 다시 시도하세요.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "멤버십은 확인되었지만 워크스페이스 액세스가 아직 준비되지 않았습니다. 워크스페이스를 다시 열어 보세요.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "이 브라우저에 초대를 저장하지 못했습니다. 사이트 저장소를 허용한 후 초대 링크를 다시 여세요.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "다시 시도",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "조직 초대",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message: "조직 초대를 확인하려면 계정을 만들거나 로그인하세요.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "조직 참여",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "이 초대 링크는 유효하지 않거나 취소되었습니다. 조직 소유자에게 새 초대를 요청하세요.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "이 초대는 만료되었습니다. 조직 소유자에게 다시 초대해 달라고 요청하세요.",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "구성원 자격이 확인되었지만 조직에 아직 접근할 수 없습니다. 조직을 다시 열어 보세요.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b>님이 <b>{workspace}</b>에 초대했습니다",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "<b>{workspace}</b>에 참여하도록 초대받았습니다",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "<b>{organization}</b>에 참여하도록 초대받았습니다",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "<b>{workspace}</b>에 참여하여 <b>{inviter}</b>님 및 다른 팀원과 함께 앱을 빌드하고 배포하세요.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "<b>{workspace}</b>에 참여하여 다른 팀원과 함께 앱을 빌드하고 배포하세요.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "<b>{organization}</b>에 참여하여 조직의 다른 멤버와 함께 앱을 빌드하고 배포하세요.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "다른 계정으로 참여해야 하나요?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "계정 전환",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "이 초대는 다른 이메일 주소로 전송되었습니다. 초대를 수락하려면 계정을 전환하세요.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message: "죄송합니다. 이 팀에 추가하지 못했습니다. 다시 시도하시겠어요?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message: "죄송합니다. 이 조직에 추가하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "초대 닫기",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "이제 <b>{name}</b>의 정식 멤버입니다!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "워크스페이스로 이동",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "조직으로 이동",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "이 초대는 더 이상 유효하지 않습니다",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message: "아직 초대를 기다리고 있다면 관리자에게 새 초대를 요청하세요.",
    description: "Render's expired invite dialog: sentence",
  },
};

export default koInvites;
