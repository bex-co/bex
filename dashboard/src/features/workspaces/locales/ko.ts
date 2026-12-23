import type { TranslationEntry } from "@/i18n";

const koWorkspaces: Record<string, TranslationEntry> = {
  "workspaces.idCopied": {
    message: "워크스페이스 ID를 복사했습니다",
    description: "Toast after copying the workspace ID",
  },
  "workspaces.idCopyFailed": {
    message: "워크스페이스 ID를 복사하지 못했습니다",
    description: "Toast when copying the workspace ID fails",
  },
  "workspaces.switcherEmpty": {
    message: "워크스페이스 선택",
    description: "Switcher trigger label before any workspace is selected",
  },
  "workspaces.switcherLabel": {
    message: "워크스페이스",
    description: "Switcher dropdown label above the workspace list",
  },
  "workspaces.switcherBilling": {
    message: "결제",
    description: "Switcher menu item linking to /billing",
  },
  "workspaces.switcherSettings": {
    message: "워크스페이스 설정",
    description: "Switcher menu item linking to /workspace/settings",
  },
  "workspaces.switcherNew": {
    message: "+ 새 워크스페이스",
    description: "Switcher menu item linking to /new/workspace",
  },
  "workspaces.newTitle": {
    message: "새 워크스페이스",
    description: "New-workspace page document title",
  },
  "workspaces.planPickerLabel": {
    message: "요금제",
    description: "Accessible label for the plan-card radiogroup",
  },
  "workspaces.planHobbyName": {
    message: "Hobby",
    description: "Workspace plan card name",
  },
  "workspaces.planHobbyBilling": {
    message: "$0/월",
    description:
      "Workspace plan card billing label (pricing.yaml hobby usdPerMonth)",
  },
  "workspaces.planHobbyDescription": {
    message: "시작하는 개인을 위한 요금제입니다.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planHobbyBulletMembers": {
    message: "멤버 1명",
    description: "Hobby plan LimitsFor.MaxMembers bullet",
  },
  "workspaces.planHobbyBulletServices": {
    message: "서비스 최대 25개",
    description: "Hobby plan LimitsFor.MaxServices bullet",
  },
  "workspaces.planHobbyBulletWorkspaces": {
    message: "사용자당 Hobby 워크스페이스 5개",
    description: "Hobby plan LimitsFor.MaxWorkspacesPerUser bullet",
  },
  "workspaces.planProName": {
    message: "Pro",
    description: "Workspace plan card name",
  },
  "workspaces.planProBilling": {
    message: "$17.50/월",
    description:
      "Workspace plan card billing label (pricing.yaml pro usdPerMonth)",
  },
  "workspaces.planProDescription": {
    message: "함께 개발하고 배포하는 소규모 팀을 위한 요금제입니다.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planProBulletMembers": {
    message: "멤버 무제한",
    description: "Pro plan unlimited MaxMembers bullet",
  },
  "workspaces.planProBulletServices": {
    message: "서비스 무제한",
    description: "Pro plan unlimited MaxServices bullet",
  },
  "workspaces.planScaleName": {
    message: "Scale",
    description: "Workspace plan card name",
  },
  "workspaces.planScaleBilling": {
    message: "조직당 $349.30/월",
    description:
      "Workspace plan card billing label (pricing.yaml scale usdPerMonth, per: organization; w7/m464)",
  },
  "workspaces.planScaleDescription": {
    message: "추가 역할이 필요한 성장하는 팀을 위한 요금제입니다.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planScaleBulletMembers": {
    message: "멤버 무제한",
    description: "Scale plan unlimited MaxMembers bullet",
  },
  "workspaces.planScaleBulletServices": {
    message: "서비스 무제한",
    description: "Scale plan unlimited MaxServices bullet",
  },
  "workspaces.planScaleBulletRoles": {
    message: "추가 역할(기여자, 뷰어, 결제 담당자)",
    description: "Scale plan AllowedRoles beyond Pro bullet",
  },
  "workspaces.planEnterpriseName": {
    message: "Enterprise",
    description: "Workspace plan card name",
  },
  "workspaces.planEnterpriseBilling": {
    message: "조직당 맞춤 조건",
    description:
      "Workspace plan card billing label: Enterprise is charged once per organization like Scale (w7/m464)",
  },
  "workspaces.planEnterpriseDescription": {
    message: "맞춤 한도와 지원을 제공합니다.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planEnterpriseBulletLimits": {
    message: "맞춤 한도",
    description: "Enterprise plan custom-limits bullet",
  },
  "workspaces.planEnterpriseBulletSupport": {
    message: "맞춤 지원",
    description: "Enterprise plan custom-support bullet",
  },
  "workspaces.planSelect": {
    message: "요금제 선택",
    description: "Unselected plan card action label",
  },
  "workspaces.planSelected": {
    message: "선택된 요금제",
    description: "Selected plan card action label",
  },
  "workspaces.planUsageBillingNote": {
    message: "서비스와 데이터스토어 사용량은 리소스 등급별로 별도 청구됩니다.",
    description: "Billing note below the workspace plan picker",
  },
  "workspaces.createTitle": {
    message: "워크스페이스 만들기",
    description: "/new/workspace page heading",
  },
  "workspaces.createDescription": {
    message: "세부 정보, 결제 담당자, 요금제, 결제 수단을 선택하세요.",
    description: "/new/workspace page subtitle",
  },
  "workspaces.detailsTitle": {
    message: "워크스페이스 세부 정보",
    description: "/new/workspace details section heading",
  },
  "workspaces.billingEmail": {
    message: "결제 이메일",
    description: "/new/workspace billing email label",
  },
  "workspaces.billingEmailHelp": {
    message: "이 워크스페이스의 영수증과 결제 안내가 이 주소로 전송됩니다.",
    description: "Editable paid-plan billing email help",
  },
  "workspaces.billingEmailHobbyHelp": {
    message: "Hobby 워크스페이스의 결제 이메일은 계정 이메일입니다.",
    description: "Read-only Hobby billing email help",
  },
  "workspaces.billingEmailError": {
    message: "올바른 결제 이메일을 입력하세요.",
    description: "Billing email validation error",
  },
  "workspaces.fieldSlug": {
    message: "워크스페이스 슬러그",
    description: "/new/workspace slug field label",
  },
  "workspaces.fieldSlugHelp": {
    message:
      "CLI와 API에서 사용하는 고유 키입니다. 소문자, 숫자, 하이픈으로 1~30자.",
    description: "/new/workspace slug helper text",
  },
  "workspaces.fieldSlugError": {
    message:
      "소문자, 숫자, 하이픈만 사용할 수 있으며 1~30자여야 하고 하이픈으로 시작하거나 끝날 수 없습니다.",
    description: "Workspace slug validation error",
  },
  "workspaces.paymentTitle": {
    message: "결제 수단",
    description: "/new/workspace payment panel heading",
  },
  "workspaces.paymentDescription": {
    message:
      "결제는 워크스페이스마다 별도입니다. 이 결제 수단은 새 워크스페이스에만 적용됩니다.",
    description: "/new/workspace workspace-specific payment copy",
  },
  "workspaces.paymentRequired": {
    message: "이 워크스페이스에는 결제 수단이 필요합니다.",
    description: "Required payment policy copy",
  },
  "workspaces.paymentOptional": {
    message: "지금 결제 수단을 추가하거나 추가하지 않고 계속하세요.",
    description: "Optional payment policy copy",
  },
  "workspaces.paymentSelfHosted": {
    message: "이 셀프 호스팅 설치에서는 결제 수금이 비활성화되어 있습니다.",
    description: "Billing-off create-flow copy",
  },
  "workspaces.paymentAdd": {
    message: "결제 수단 추가",
    description: "Open Payment Element action",
  },
  "workspaces.paymentSave": {
    message: "결제 수단 저장",
    description: "Confirm SetupIntent action",
  },
  "workspaces.paymentAdded": {
    message: "이 워크스페이스의 결제 수단을 확인했습니다.",
    description: "Successful payment setup state",
  },
  "workspaces.paymentError": {
    message: "해당 결제 수단을 확인하지 못했습니다. 다시 시도하세요.",
    description: "Payment Element fallback error",
  },
  "workspaces.fieldName": {
    message: "이름",
    description: "Workspace name field label (shared by create + settings)",
  },
  "workspaces.fieldDisplayNamePlaceholder": {
    message: "예: Acme Staging",
    description: "/new/workspace freeform name placeholder",
  },
  "workspaces.fieldNamePlaceholder": {
    message: "예: acme-staging",
    description: "Workspace name field placeholder",
  },
  "workspaces.fieldNameError": {
    message: "줄 바꿈 없이 1~100자의 이름을 입력하세요.",
    description: "Workspace name validation error",
  },
  "workspaces.fieldPlan": {
    message: "요금제",
    description: "Workspace plan field label (create picker + settings badge)",
  },
  "workspaces.createErrorTitle": {
    message: "워크스페이스를 만들지 못했습니다",
    description: "/new/workspace inline error alert title",
  },
  "workspaces.createCancel": {
    message: "취소",
    description: "/new/workspace cancel button",
  },
  "workspaces.createCancelError": {
    message: "워크스페이스 생성을 취소하지 못했습니다. 다시 시도하세요.",
    description:
      "/new/workspace toast when cancelling the pending creation fails",
  },
  "workspaces.createSubmit": {
    message: "워크스페이스 만들기",
    description: "/new/workspace submit button",
  },
  "workspaces.createSuccess": {
    message: "{name} 생성됨",
    description: "Toast on a successful workspace create",
  },
  "workspaces.createError": {
    message: "워크스페이스를 만들지 못했습니다",
    description: "Fallback toast/inline message on a failed create",
  },
  "workspaces.creationLoadError": {
    message:
      "워크스페이스 설정을 불러오지 못했습니다. 페이지를 새로 고쳐 다시 시도하세요.",
    description:
      "Inline message when the workspace-creation plan policy or a resumed setup attempt fails to load",
  },
  "workspaces.settingsTitle": {
    message: "워크스페이스 설정",
    description: "Workspace settings page and card title",
  },
  "workspaces.settingsDescription": {
    message:
      "이 워크스페이스의 이름을 바꾸거나 요금제와 메타데이터를 확인합니다.",
    description: "Workspace settings card description",
  },
  "workspaces.settingsEmpty": {
    message: "선택된 워크스페이스가 없습니다.",
    description: "Workspace settings page empty state",
  },
  "workspaces.settingsNavigation": {
    message: "설정 섹션",
    description:
      "Accessible label for the workspace settings section navigation",
  },
  "workspaces.fieldEmail": {
    message: "이메일",
    description: "Workspace email field label (w39/m6)",
  },
  "workspaces.fieldEmailHelp": {
    message: "시스템 알림 등 워크스페이스 소식을 받을 이메일 주소입니다.",
    description: "Help under the workspace email field, in Render's words",
  },
  "workspaces.fieldEmailVerified": {
    message: "알림은 bex 계정에서 인증된 주소로만 전송됩니다.",
    description:
      "After the workspace email help: bex mails only verified addresses",
  },
  "workspaces.emailNoPermission": {
    message: "워크스페이스 관리자만 워크스페이스 이메일을 변경할 수 있습니다.",
    description:
      "Why the workspace email is disabled for a member who is not an admin",
  },
  "workspaces.emailSaved": {
    message: "워크스페이스 이메일을 {email}(으)로 설정했습니다",
    description:
      "Toast after the workspace email was saved; {email} is the address",
  },
  "workspaces.emailError": {
    message: "워크스페이스 이메일을 업데이트할 수 없습니다",
    description: "Fallback when the workspace email could not be saved",
  },
  "workspaces.emailUnreadable": {
    message: "워크스페이스 이메일을 불러올 수 없습니다.",
    description: "Shown when the workspace email could not be read",
  },
  "workspaces.renameSubmit": {
    message: "저장",
    description: "Workspace rename form submit button",
  },
  "workspaces.renameErrorTitle": {
    message: "워크스페이스 이름을 변경하지 못했습니다",
    description: "Workspace rename inline error alert title",
  },
  "workspaces.renameSuccess": {
    message: "이름을 {name}(으)로 변경했습니다",
    description: "Toast on a successful rename",
  },
  "workspaces.renameError": {
    message: "워크스페이스 이름을 변경하지 못했습니다",
    description: "Fallback toast/inline message on a failed rename",
  },
  "workspaces.fieldId": {
    message: "워크스페이스 ID",
    description: "Workspace settings metadata field label",
  },
  "workspaces.fieldCreatedAt": {
    message: "생성일",
    description: "Workspace settings metadata field label",
  },
  "workspaces.dangerZoneTitle": {
    message: "위험 영역",
    description: "Workspace settings delete section title",
  },
  "workspaces.dangerZoneDescription": {
    message:
      "워크스페이스의 모든 리소스와 데이터가 삭제됩니다. 모든 서비스, 데이터스토어, 환경 변수가 사라지며 이 작업은 되돌릴 수 없습니다.",
    description: "Workspace settings delete section description",
  },
  "workspaces.deleteConfirmLabel": {
    message: "확인하려면 아래에 다음을 입력하세요: {phrase}",
    description:
      "Body prompt naming the exact 'sudo delete workspace <name>' phrase (rendered bold by SudoCommandField)",
  },
  "workspaces.deleteErrorTitle": {
    message: "워크스페이스를 삭제하지 못했습니다",
    description: "Delete danger-zone inline error alert title",
  },
  "workspaces.deleteSubmit": {
    message: "워크스페이스 삭제",
    description: "Delete danger-zone submit button",
  },
  "workspaces.deleteNoPermission": {
    message: "워크스페이스 관리자만 이 워크스페이스를 삭제할 수 있습니다.",
    description:
      "Tooltip on Delete Workspace for a member who is not an admin (w10/074)",
  },
  "workspaces.deletePrimaryWorkspace": {
    message:
      "조직의 기본 워크스페이스는 삭제할 수 없습니다. 먼저 다운그레이드하세요.",
    description:
      "Tooltip on Delete Workspace for an organization's primary workspace (Render's words, w10/074)",
  },
  "workspaces.deleteOnlyWorkspace": {
    message:
      "유일한 워크스페이스는 삭제할 수 없습니다. 계정을 삭제하려면 계정 설정으로 이동하세요.",
    description:
      "Tooltip on Delete Workspace for the caller's only workspace on Hobby (Render's words, w10/074)",
  },
  "workspaces.deleteSuccess": {
    message: "{name} 삭제됨",
    description: "Toast on a successful delete",
  },
  "workspaces.deleteError": {
    message: "워크스페이스를 삭제하지 못했습니다",
    description: "Fallback toast/inline message on a failed delete",
  },
  "workspaces.changePlanTrigger": {
    message: "요금제 변경",
    description:
      "Plan link on Workspace Settings, the plan gates and the webhooks gate, opening Render's plan page (w3/m708)",
  },
  "workspaces.generalTitle": {
    message: "일반",
    description: "Title of the general card on the workspace settings page",
  },
  "workspaces.networkAccessTitle": {
    message: "네트워크 액세스",
    description:
      "Title and document title of the Network Access page (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.networkAccessDescription": {
    message: "bex에서 호스팅되는 인프라의 네트워크 액세스를 관리합니다.",
    description:
      "Subtitle of the Network Access page (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.networkAccessReadDocs": {
    message: "문서 보기",
    description:
      "Documentation link label in the Network Access page header (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.ipRulesTitle": {
    message: "인바운드 IP 규칙",
    description:
      "Workspace Settings → Inbound IP Rules card title and section link (w9/m388)",
  },
  "workspaces.ipRulesDescription": {
    message:
      "이 워크스페이스의 모든 Web Service, Static Site, Postgres 데이터베이스, Key Value 인스턴스에 접근할 수 있는 IP 주소를 선택합니다. 이 규칙은 환경 및 서비스 규칙 위에 추가로 적용되므로, 소스는 각 단계에서 모두 허용되어야 합니다. Private Service, Background Worker, Cron Job에는 영향을 주지 않습니다.",
    description:
      "Inbound IP Rules card description: scope and layering of workspace rules (Render's workspace-level inbound IP rules, w9/m388)",
  },
  "workspaces.ipRulesHint": {
    message:
      "CIDR 블록(예: 203.0.113.0/24)을 입력하고 소스 추가를 누르세요. 규칙이 없으면 모든 인바운드 트래픽이 차단되며, 0.0.0.0/0과 ::/0은 모든 IPv4 및 IPv6 소스를 허용합니다.",
    description: "Hint above the editable workspace inbound IP rules (w9/m388)",
  },
  "workspaces.ipRulesBlocked": {
    message:
      "규칙 없음: 이 워크스페이스의 서비스와 데이터스토어로 들어오는 모든 인바운드 트래픽이 차단됩니다. 모든 소스를 허용하려면 0.0.0.0/0과 ::/0을 추가하세요.",
    description:
      "Warning shown when the workspace rule list is empty (deny-all), saved or about to be saved (w9/m388)",
  },
  "workspaces.ipRulesOpen": {
    message: "모든 소스 IP에 열려 있음",
    description:
      "Shown in the read-only view when the workspace rules restrict nothing (Render's allow-all default, w9/m388)",
  },
  "workspaces.ipRulesScalePlanOnly": {
    message:
      "워크스페이스 인바운드 IP 규칙은 Scale 요금제 이상에서 사용할 수 있습니다. 이미 설정된 규칙은 계속 적용되며 모두 허용으로 초기화할 수 있습니다.",
    description:
      "Notice replacing the editable workspace rules below the Scale plan (w9/m388)",
  },
  "workspaces.ipRulesAdminOnly": {
    message: "워크스페이스 관리자만 이 규칙을 변경할 수 있습니다.",
    description:
      "Notice for a member who cannot edit the workspace inbound IP rules, and the forbidden-save explanation (w9/m388)",
  },
  "workspaces.ipRulesPlanRefused": {
    message:
      "이 워크스페이스의 요금제에는 인바운드 IP 규칙이 포함되어 있지 않습니다. 트래픽을 제한하려면 Scale 이상으로 업그레이드하세요. 규칙을 모두 허용으로 초기화하는 것은 언제든 가능합니다.",
    description:
      "Inline explanation when bex-api refuses a workspace rule change with PLAN_FEATURE_REQUIRED (w9/m388)",
  },
  "workspaces.ipRulesUnreadable": {
    message: "이 워크스페이스의 인바운드 IP 규칙을 불러오지 못했습니다.",
    description:
      "Shown in place of the rules when the workspace inbound IP rules read fails (w9/m388)",
  },
  "workspaces.ipRulesResetAllowAll": {
    message: "모두 허용으로 초기화",
    description:
      "Button replacing the workspace inbound IP rules with the allow-all pair below the Scale plan (w9/m388)",
  },
  "workspaces.ipRulesCIDR": {
    message: "새 CIDR 블록",
    description:
      "Accessible label for the add-row CIDR input of the workspace inbound IP rules",
  },
  "workspaces.ipRulesCIDRRule": {
    message: "규칙 {number}의 CIDR 블록",
    description:
      "Accessible label for an existing workspace inbound IP rule CIDR",
  },
  "workspaces.ipRulesDescriptionLabel": {
    message: "새 규칙 설명",
    description:
      "Accessible label for the add-row description input of the workspace inbound IP rules",
  },
  "workspaces.ipRulesDescriptionRule": {
    message: "규칙 {number}의 설명",
    description:
      "Accessible label for an existing workspace inbound IP rule description",
  },
  "workspaces.ipRulesDescriptionPlaceholder": {
    message: "설명(선택 사항)",
    description: "Placeholder for a workspace inbound IP rule description",
  },
  "workspaces.ipRulesAdd": {
    message: "소스 추가",
    description: "Button adding a CIDR to the draft workspace inbound IP rules",
  },
  "workspaces.ipRulesCancel": {
    message: "취소",
    description:
      "Button discarding unsaved changes to the workspace inbound IP rules",
  },
  "workspaces.ipRulesSave": {
    message: "규칙 저장",
    description:
      "Button saving the workspace inbound IP rules (setWorkspaceIPAllowList)",
  },
  "workspaces.ipRulesInvalid": {
    message: "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
    description:
      "Inline validation when a workspace rule block is not a unique, valid CIDR",
  },
  "workspaces.ipRulesRemove": {
    message: "{cidr} 제거",
    description:
      "Accessible label for a workspace inbound IP rule remove button",
  },
  "workspaces.ipRulesMoveUp": {
    message: "{cidr} 위로 이동",
    description: "Accessible label to move a workspace inbound IP rule earlier",
  },
  "workspaces.ipRulesMoveDown": {
    message: "{cidr} 아래로 이동",
    description: "Accessible label to move a workspace inbound IP rule later",
  },
  "workspaces.ipRulesSaved": {
    message: "인바운드 IP 규칙을 저장했습니다",
    description: "Toast after setWorkspaceIPAllowList succeeds (w9/m388)",
  },
  "workspaces.ipRulesSaveErrorTitle": {
    message: "인바운드 IP 규칙을 저장하지 못했습니다",
    description:
      "Title of the inline alert when a workspace rule change is refused (w9/m388)",
  },
  "workspaces.ipRulesSaveError": {
    message: "인바운드 IP 규칙을 저장하지 못했습니다. 다시 시도하세요.",
    description:
      "Fallback inline message when a workspace rule change fails without a server reason (w9/m388)",
  },
  "workspaces.twoFactorTitle": {
    message: "2단계 인증",
    description:
      "Title of the two-factor card on the workspace settings page, and its quick-nav label (w22/m402)",
  },
  "workspaces.twoFactorDescription": {
    message:
      "2단계 인증(2FA)을 사용하지 않는 멤버는 사용 설정하기 전에는 이 워크스페이스의 리소스나 설정에 접근할 수 없습니다. 그때까지 해당 멤버의 API 키와 SSH 키도 차단됩니다.",
    description:
      "Description under the two-factor card title; follows Render's login-settings wording",
  },
  "workspaces.twoFactorSwitchLabel": {
    message: "2단계 인증(2FA) 강제",
    description:
      "Label of the switch that requires 2FA of every member (Render's control name)",
  },
  "workspaces.loginRequirementStatusRequired": {
    message: "필수",
    description:
      "Read-only status shown to a non-admin when the workspace requires 2FA",
  },
  "workspaces.loginRequirementStatusNotRequired": {
    message: "필수 아님",
    description:
      "Read-only status shown to a non-admin when the workspace does not require 2FA",
  },
  "workspaces.loginRequirementAdminOnly": {
    message: "워크스페이스 관리자만 이 설정을 변경할 수 있습니다.",
    description: "Hint shown to a non-admin in place of the switch",
  },
  "workspaces.twoFactorProPlanOnly": {
    message:
      "2단계 인증 강제는 Pro 요금제 이상에서 사용할 수 있습니다. 이미 강제하고 있는 워크스페이스는 관리자가 끌 때까지 계속 적용됩니다.",
    description:
      "Notice on the two-factor card below the Pro plan, and the refusal for code PLAN_FEATURE_REQUIRED (Render's plan table, w7/070)",
  },
  "workspaces.twoFactorErrorTitle": {
    message: "2단계 인증 설정을 변경하지 못했습니다",
    description: "Title of the inline error when the 2FA switch is refused",
  },
  "workspaces.twoFactorError": {
    message: "2단계 인증 설정을 변경하지 못했습니다. 다시 시도하세요.",
    description:
      "Generic message when the 2FA switch fails without a recognised code",
  },
  "workspaces.twoFactorUnenforceError": {
    message:
      "죄송합니다. 이 팀의 2단계 인증 요구를 해제하지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "Error toast, up until dismissed, when turning the 2FA requirement off fails (Render's wording, w1/216)",
  },
  "workspaces.twoFactorErrorUnavailable": {
    message: "이 설치에서는 2단계 인증 강제를 사용할 수 없어 켤 수 없습니다.",
    description:
      "Refusal for code WORKSPACE_2FA_UNAVAILABLE: the deployment has no identity lookup",
  },
  "workspaces.googleLoginTitle": {
    message: "Google 로그인",
    description:
      "Title of the Google login card on the workspace settings page, and its quick-nav label (w7/m465)",
  },
  "workspaces.googleLoginDescription": {
    message:
      "bex 이메일 주소의 Google 계정으로 로그인하지 않은 멤버는 이 워크스페이스의 리소스나 설정에 접근할 수 없습니다. 다른 방법으로 로그인한 상태에서 만든 API 키와 SSH 키도 차단됩니다.",
    description:
      "Description under the Google login card title; follows Render's login-settings wording",
  },
  "workspaces.googleLoginSwitchLabel": {
    message: "Google 로그인 강제",
    description:
      "Label of the switch that requires every member to sign in with Google (Render's control name)",
  },
  "workspaces.googleLoginProPlanOnly": {
    message:
      "Google 로그인 강제는 Pro 요금제 이상에서 사용할 수 있습니다. 이미 강제하고 있는 워크스페이스는 관리자가 끌 때까지 계속 적용됩니다.",
    description:
      "Notice on the Google login card below the Pro plan, and the refusal for code PLAN_FEATURE_REQUIRED (Render's plan table)",
  },
  "workspaces.googleLoginErrorTitle": {
    message: "Google 로그인 설정을 변경하지 못했습니다",
    description:
      "Title of the inline error when the Google login switch is refused",
  },
  "workspaces.googleLoginError": {
    message: "Google 로그인 설정을 변경하지 못했습니다. 다시 시도하세요.",
    description:
      "Generic message when the Google login switch fails without a recognised code",
  },
  "workspaces.googleLoginUnenforceError": {
    message: "Google 로그인 요구를 해제하지 못했습니다. 다시 시도하세요.",
    description:
      "Error toast, up until dismissed, when turning the Google login requirement off fails and the server gave no reason (Render's wording, w1/216)",
  },
  "workspaces.googleLoginErrorUnavailable": {
    message:
      "이 설치에서는 Google 로그인 강제를 사용할 수 없어 켤 수 없습니다.",
    description:
      "Refusal for code WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE: the deployment cannot look up Google accounts",
  },
  "workspaces.googleLoginSignIn": {
    message: "Google로 로그인",
    description:
      "Button that signs the session in again with Google and returns to the page: on the blocked page and in the admin's lock-out refusal",
  },
  "workspaces.googleLoginSignInError": {
    message: "Google 로그인을 시작하지 못했습니다. 다시 시도하세요.",
    description: "Shown when Kratos did not start the Google sign-in",
  },
  "workspaces.loginPreconditionTitleTwoFactor": {
    message: "2단계 인증을 켜지 않았습니다",
    description:
      "Heading of the dialog shown instead of the confirmation when the admin turning 2FA on has not enabled it themselves (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionBodyTwoFactor": {
    message:
      "직접 2단계 인증을 켜기 전에는 팀에 2단계 인증을 요구할 수 없습니다.",
    description:
      "Why the admin cannot require 2FA yet; also the refusal for code WORKSPACE_2FA_ADMIN_NOT_ENROLLED (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionActionTwoFactor": {
    message: "설정으로 이동",
    description:
      "Button in the 2FA precondition dialog that opens account security (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionTitleGoogleLogin": {
    message: "Google로 로그인하지 않았습니다",
    description:
      "Heading of the dialog shown instead of the confirmation when the admin turning Google login on is not signed in with Google (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionBodyGoogleLogin": {
    message:
      "Google로 로그인하기 전에는 팀에 싱글 사인온을 요구할 수 없습니다.",
    description:
      "Why the admin cannot require Google login yet; also the refusal for code WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceTitleTwoFactor": {
    message: "팀 전체 2단계 인증 요구 확인",
    description:
      "Title of the confirmation before an admin requires 2FA in the workspace (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceTitleGoogleLogin": {
    message: "팀 전체 Google 싱글 사인온 요구 확인",
    description:
      "Title of the confirmation before an admin requires Google login in the workspace (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseTwoFactor": {
    message:
      "2단계 인증을 켜지 않은 멤버는 워크스페이스와 그 리소스에 대한 {loseAccess}.",
    description:
      "Description of the 2FA confirmation while members would lose access; {loseAccess} is the bold workspaces.loginEnforceLoseAccess (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseGoogleLogin": {
    message:
      "Google로 로그인하지 않은 멤버는 워크스페이스와 그 리소스에 대한 {loseAccess}.",
    description:
      "Description of the Google login confirmation while members would lose access; {loseAccess} is the bold workspaces.loginEnforceLoseAccess (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseAccess": {
    message: "접근 권한을 잃습니다",
    description:
      "The bold words in the confirmations' description while members would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceForwardTwoFactor": {
    message:
      "앞으로 멤버는 이 팀과 그 리소스에 접근하려면 2단계 인증을 켜야 합니다.",
    description:
      "Description of the 2FA confirmation when nobody would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceForwardGoogleLogin": {
    message:
      "앞으로 멤버는 이 팀과 그 리소스에 접근하려면 Google로 로그인해야 합니다.",
    description:
      "Description of the Google login confirmation when nobody would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLosing_other": {
    message: "멤버 {count}명이 이 워크스페이스에 대한 접근 권한을 잃게 됩니다",
    description:
      "Heading over the members a login requirement would lock out, in its confirmation (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceErrorTwoFactor": {
    message:
      "죄송합니다. 이 팀에 2단계 인증을 요구하지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "Shown in the 2FA confirmation when turning it on failed without a code that says why (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceErrorGoogleLogin": {
    message:
      "죄송합니다. 이 팀에 Google 싱글 사인온을 요구하지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "Shown in the Google login confirmation when turning it on failed without a code that says why (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceAction": {
    message: "확인 후 적용",
    description:
      "Confirm button of the require-2FA and require-Google-login confirmations (Render's wording, w1/m755)",
  },
  "workspaces.loginImpactRegionLabel": {
    message: "접근 권한을 잃게 될 사용자",
    description:
      "Accessible name of the confirmation's list of members and keys a login requirement would block (w7/m471)",
  },
  "workspaces.loginImpactChecking": {
    message: "접근 권한을 잃게 될 사용자를 확인하는 중…",
    description:
      "Screen-reader text while the confirmation checks who a login requirement would block",
  },
  "workspaces.loginImpactError": {
    message:
      "접근 권한을 잃게 될 사용자를 확인하지 못했습니다. 그래도 켤 수 있습니다.",
    description:
      "Shown in the confirmation when bex could not check who a login requirement would block; confirming stays possible",
  },
  "workspaces.loginImpactNobody": {
    message:
      "접근 권한을 잃는 사람이 없습니다. 모든 멤버가 이 요구 사항을 충족하며, 작동을 멈추는 API 키나 SSH 키도 없습니다.",
    description:
      "Shown in the confirmation when a login requirement would block nobody",
  },
  "workspaces.loginImpactMembersTwoFactor": {
    message:
      "목록의 각 멤버는 2단계 인증을 켤 때까지 접근 권한을 잃습니다. 목록의 각 API 키와 SSH 키는 소유자가 2단계 인증을 켤 때까지 작동하지 않습니다.",
    description:
      "Sentence above the members and keys requiring 2FA would block, after Render's SSO enforcement list",
  },
  "workspaces.loginImpactMembersGoogleLogin": {
    message:
      "목록의 각 멤버는 bex 이메일 주소의 Google 계정으로 로그인할 때까지 접근 권한을 잃습니다. 목록의 각 API 키와 SSH 키는 작동을 멈추며, 소유자는 Google로 로그인한 상태에서 새 키를 만들 수 있습니다.",
    description:
      "Sentence above the members and keys requiring Google login would block, after Render's SSO enforcement list",
  },
  "workspaces.loginImpactLosesAccess": {
    message: "접근 권한 상실",
    description: "Badge on a listed member who would lose access",
  },
  "workspaces.loginImpactKeepsAccess": {
    message: "접근 권한 유지",
    description:
      "Badge on a listed member who keeps access while their listed keys stop working",
  },
  "workspaces.loginImpactApiKey": {
    message: "API 키 {name}",
    description:
      "A listed API key that would stop working; {name} is the key's name",
  },
  "workspaces.loginImpactApiKeyInWorkspace": {
    message: "{workspace}의 API 키 {name}",
    description:
      "A listed API key on an org's confirmation; {workspace} is the workspace it belongs to",
  },
  "workspaces.loginImpactSshKey": {
    message: "SSH 키 {name}",
    description:
      "A listed SSH key that would stop working; {name} is the key's name",
  },
  "workspaces.loginImpactUnattributed": {
    message:
      "생성자 기록이 없거나 생성자가 더 이상 멤버가 아닌 API 키는 작동을 멈춥니다:",
    description:
      "Heading of the API keys no current member created, which would stop working",
  },
  "workspaces.loginImpactGoogleSessions": {
    message:
      "요구 사항을 충족하지만 현재 다른 방법으로 로그인한 멤버는 Google로 로그인하라는 요청을 받습니다.",
    description:
      "One line under the Google login confirmation's list: who the list cannot show",
  },
  "workspaces.loginNoticeMembers_other": {
    message: "멤버 {count}명",
    description:
      "The bold count in the notice under an enforced login requirement: how many members do not meet it (w1/m647, Render's wording)",
  },
  "workspaces.loginNoticeTwoFactor_other": {
    message: "팀의 {members}이 아직 2단계 인증을 켜지 않았습니다.",
    description:
      "Notice under enforced 2FA when members have not enabled it; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeGoogleLogin_other": {
    message: "팀의 {members}이 아직 Google로 로그인하지 않았습니다.",
    description:
      "Notice under enforced Google login when members have not signed in with Google; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeViewMembers_other": {
    message: "멤버 보기",
    description:
      "Button on the notice that opens the list of members who do not meet the requirement (Render's wording)",
  },
  "workspaces.loginNoticeAllMembers": {
    message: "모든 멤버",
    description:
      "The bold words of the all-compliant notice (Render's wording)",
  },
  "workspaces.loginNoticeAllTwoFactor": {
    message: "팀의 {members}가 2단계 인증을 켰습니다!",
    description:
      "Notice under enforced 2FA when every member has enabled it; {members} is the bold 'All members' (Render's wording)",
  },
  "workspaces.loginNoticeAllGoogleLogin": {
    message: "팀의 {members}가 Google로 로그인했습니다!",
    description:
      "Notice under enforced Google login when every member has signed in with Google; {members} is the bold 'All members' (Render's wording)",
  },
  "workspaces.loginMembersTitleTwoFactor": {
    message: "2단계 인증을 사용하지 않는 멤버",
    description:
      "Title of the dialog listing members without 2FA (Render's wording)",
  },
  "workspaces.loginMembersTitleGoogleLogin": {
    message: "Google로 로그인하지 않은 멤버",
    description:
      "Title of the dialog listing members who have not signed in with Google (Render's wording)",
  },
  "workspaces.loginMembersDescription_other": {
    message:
      "목록의 멤버는 현재 이 팀 워크스페이스와 그 안의 리소스에 접근할 수 없습니다.",
    description:
      "Description of the dialog listing members who do not meet the enforced requirement (Render's wording)",
  },
  "workspaces.twoFactorRemindTitle_other": {
    message: "2FA를 켜도록 알림을 보낼까요?",
    description:
      "Title of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindBody_other": {
    message: "이메일로 알림을 보냅니다.",
    description:
      "Body of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindAction_other": {
    message: "알림 보내기",
    description: "Button that emails the 2FA reminders (Render's wording)",
  },
  "workspaces.twoFactorRemindError": {
    message:
      "죄송합니다. 이 팀 멤버들에게 알림을 보내지 못했습니다. 다시 시도하시겠습니까?",
    description:
      "Shown in the members dialog when the reminders could not be sent (Render's wording)",
  },
  "workspaces.twoFactorRemindSentToast": {
    message: "2단계 인증을 사용하지 않는 멤버에게 이메일 알림을 보냈습니다!",
    description: "Toast after the 2FA reminders are sent (Render's wording)",
  },
  "workspaces.twoFactorRemindLimitTitle": {
    message: "알림 한도에 도달했습니다!",
    description:
      "Title of the dialog shown when reminders were already sent today (Render's wording)",
  },
  "workspaces.twoFactorRemindLimitBody": {
    message:
      "오늘은 이미 알림을 보냈습니다. 내일 다시 알림을 보낼 수 있습니다.",
    description:
      "Body of the dialog shown when reminders were already sent today; the day is UTC (Render's wording)",
  },
  "workspaces.twoFactorConfirmReminder_other": {
    message: "목록의 멤버에게 2FA를 켜라는 알림이 전송됩니다.",
    description:
      "Line in the require-2FA confirmation: turning it on emails a reminder to each member listed (Render's wording)",
  },
  "workspaces.overlappingDeployPolicyTitle": {
    message: "중복 배포 정책",
    description:
      "Workspace Settings section title, Render's name for the setting (w4/653)",
  },
  "workspaces.overlappingDeployPolicyDescription": {
    message:
      "서비스의 다른 배포가 진행 중일 때 새 배포가 트리거되면 어떻게 할지 선택하세요.",
    description:
      "Workspace Settings → Overlapping Deploy Policy description (w4/653)",
  },
  "workspaces.overlappingDeployPolicyWait": {
    message: "대기",
    description: "The Wait policy's label, Render's wording (w4/653)",
  },
  "workspaces.overlappingDeployPolicyWaitDescription": {
    message:
      "진행 중인 배포가 끝나도록 둔 다음, 가장 최근에 트리거된 배포로 바로 넘어갑니다.",
    description:
      "The Wait policy's sentence, Render's wording (render.com/docs/deploys, w4/653)",
  },
  "workspaces.overlappingDeployPolicyOverride": {
    message: "덮어쓰기",
    description: "The Override policy's label, Render's wording (w4/653)",
  },
  "workspaces.overlappingDeployPolicyOverrideDescription": {
    message: "진행 중인 배포를 즉시 취소하고 새 배포를 시작합니다.",
    description:
      "The Override policy's sentence, Render's wording (render.com/docs/deploys, w4/653)",
  },
  "workspaces.overlappingDeployPolicySave": {
    message: "저장",
    description: "Saves the selected Overlapping Deploy Policy (w4/653)",
  },
  "workspaces.overlappingDeployPolicySaving": {
    message: "저장하는 중…",
    description: "The Save button while the policy saves (w4/653)",
  },
  "workspaces.overlappingDeployPolicySaved": {
    message: "중복 배포 정책을 저장했습니다",
    description:
      "Toast after setWorkspaceOverlappingDeployPolicy succeeds (w4/653)",
  },
  "workspaces.overlappingDeployPolicyError": {
    message: "중복 배포 정책을 저장하지 못했습니다. 다시 시도하세요.",
    description:
      "Fallback toast when a policy save fails without a server reason (w4/653)",
  },
  "workspaces.overlappingDeployPolicyAdminOnly": {
    message: "워크스페이스 관리자만 이 정책을 변경할 수 있습니다.",
    description:
      "Shown in place of Save to a member who cannot manage the workspace (w4/653)",
  },
  "workspaces.orgDowngradePersonRole": {
    message: "{person} ({role})",
    description:
      "A member or invitee in a downgrade precondition: {person} is their id or email, {role} the role to change (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleWorkspace": {
    message: "이 워크스페이스",
    description:
      "The workspace's own inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleEnvironment": {
    message: "환경 {name}",
    description:
      "An environment with inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleService": {
    message: "서비스 {name}",
    description:
      "A service with inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgPlanOnPrimaryError": {
    message:
      "이 워크스페이스의 요금제는 조직의 요금제입니다. 조직의 기본 워크스페이스에서 변경하세요.",
    description:
      "Refusal for code ORGANIZATION_PLAN_ON_PRIMARY: a secondary workspace's plan changes only on the org's primary (w7/m464)",
  },
  "workspaces.orgPlanSecondaryNote": {
    message:
      "조직 요금제에 포함되어 있습니다. 조직의 기본 워크스페이스에서 요금제와 결제를 관리합니다.",
    description:
      "Workspace Settings and Billing on an org's secondary workspace: its plan is the org's, managed on the primary (ADR115, w7/m464)",
  },
  "workspaces.orgPlanPrimarySettingsLink": {
    message: "기본 워크스페이스로 이동",
    description:
      "Link from a secondary workspace's settings to the org's primary workspace settings (w7/m464)",
  },
  "workspaces.orgPlanPrimaryBillingLink": {
    message: "기본 워크스페이스 결제로 이동",
    description:
      "Button on a secondary workspace's Billing plan card linking to the org's primary workspace's Billing (w7/m464)",
  },
  "workspaces.privacyTitle": {
    message: "워크스페이스 공개 범위",
    description:
      "Workspace Settings → Workspace privacy card title, radio group name and section link (w7/m464)",
  },
  "workspaces.privacyDescription": {
    message: "조직에서 누가 이 워크스페이스에 참여할 수 있는지 선택하세요.",
    description: "Description under the Workspace privacy card title (w7/m464)",
  },
  "workspaces.privacyPublic": {
    message: "공개",
    description: "The Public privacy setting's label, Render's name (w7/m464)",
  },
  "workspaces.privacyPublicDescription": {
    message: "조직의 모든 멤버가 이 워크스페이스에 직접 참여할 수 있습니다.",
    description:
      "What the Public privacy setting allows, Render's wording (render.com/docs/organizations, w7/m464)",
  },
  "workspaces.privacyInviteOnly": {
    message: "초대 전용",
    description:
      "The Invite-only privacy setting's label, Render's name (w7/m464)",
  },
  "workspaces.privacyInviteOnlyDescription": {
    message:
      "워크스페이스 관리자만 이 워크스페이스에 사람을 초대할 수 있습니다.",
    description:
      "What the Invite-only privacy setting allows, Render's wording (render.com/docs/organizations, w7/m464)",
  },
  "workspaces.privacySave": {
    message: "저장",
    description: "Saves the selected workspace privacy (w7/m464)",
  },
  "workspaces.privacySaving": {
    message: "저장하는 중…",
    description: "The Save button while the workspace privacy saves (w7/m464)",
  },
  "workspaces.privacySaved": {
    message: "워크스페이스 공개 범위를 저장했습니다",
    description: "Toast after setWorkspacePrivacy succeeds (w7/m464)",
  },
  "workspaces.privacyError": {
    message: "워크스페이스 공개 범위를 저장하지 못했습니다. 다시 시도하세요.",
    description:
      "Fallback toast when a privacy save fails without a server reason (w7/m464)",
  },
  "workspaces.loginRequirementRequiredByOrganization": {
    message: "{organization}의 모든 워크스페이스에서 필수입니다.",
    description:
      "Workspace Settings, under the 2FA or Google login switch: why it is on and locked, the workspace's organization requires it in all of its workspaces (w7/m466)",
  },
  "workspaces.loginRequirementOrganizationSettingsLink": {
    message: "조직 설정에서 변경하세요",
    description:
      "Link for an org Owner after the required-by-organization note, to the organization's Settings page (w7/m466)",
  },
  "workspaces.loginMethodRequiredByOrganization": {
    message:
      "{organization}에서 모든 워크스페이스에 {methods} 로그인을 요구합니다.",
    description:
      "Workspace Settings → Google login card: the note when the workspace's organization allows only some login methods that include email and password (w1/m792); {methods} is the set's name, such as 'email and password' or 'password or Sign in with Google'",
  },
  "workspaces.loginMethodRequiredTitle": {
    message: "이 팀에 접근하려면 {methods}로 로그인하세요",
    description:
      "Heading of Render's dialog for a member whose sign-in the workspace's or organization's login requirement does not allow; {methods} is the allowed methods joined with 'or', such as 'your email and password or Google' (Render's wording, w1/219)",
  },
  "workspaces.loginMethodRequiredBody": {
    message:
      "이 팀은 {methods}로 로그인해야 합니다. 올바른 방법으로 로그인하기 전까지는 이 팀에 접근할 수 없습니다.",
    description:
      "Why the dialog is shown; {methods} as in the heading (Render's wording, w1/219)",
  },
  "workspaces.requiredDialogSettings": {
    message: "설정으로 이동",
    description:
      "The button that opens account security on Render's login-requirement and 2FA dialogs (Render's wording, w1/219, w1/259)",
  },
  "workspaces.loginMethodRequiredSignOut": {
    message: "로그아웃 후 다시 로그인",
    description:
      "The dialog's button that signs out at once, so the member can sign in with an allowed method (Render's wording, w1/219)",
  },
  "workspaces.twoFactorRequiredTitle": {
    message: "이 팀에 접근하려면 2단계 인증을 켜세요",
    description:
      "Heading of Render's dialog for a member without 2FA whom the workspace's or organization's 2FA requirement refuses (Render's wording, w1/259)",
  },
  "workspaces.twoFactorRequiredBody": {
    message:
      "이 팀은 2단계 인증이 필요합니다. 개인 계정에서 2단계 인증을 켜기 전까지는 이 팀에 접근할 수 없습니다.",
    description: "Why that dialog is shown (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupTitle": {
    message: "이제 계정에 2단계 인증을 설정할 때입니다",
    description:
      "Heading of Render's reminder dialog when another of the user's workspaces requires 2FA and they have none (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupBodyOne": {
    message:
      "이제 소속 팀에서 2단계 인증을 요구합니다. 2FA를 켜기 전까지는 해당 팀과 팀의 리소스에 접근할 수 없습니다.",
    description:
      "The reminder's body when it lists one workspace (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupBodyMany": {
    message:
      "이제 소속 팀들에서 2단계 인증을 요구합니다. 2FA를 켜기 전까지는 이 팀들과 팀의 리소스에 접근할 수 없습니다.",
    description:
      "The reminder's body when it lists more than one workspace (Render's wording, w1/259)",
  },
  "workspaces.loginMethodNamePassword": {
    message: "이메일과 비밀번호",
    description:
      "Email and password as the dialog names it inside {methods} (Render's wording, w1/219)",
  },
  "workspaces.loginMethodNameGoogle": {
    message: "Google",
    description:
      "Google sign-in as the dialog names it inside {methods} (Render's wording, w1/219)",
  },
  "workspaces.updatePlanPageTitle": {
    message: "플랜 변경",
    description: "Document title of the plan pages (w3/m708)",
  },
  "workspaces.updatePlanTitle": {
    message: "{name}의 플랜 변경",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): page title with the workspace's name",
  },
  "workspaces.updatePlanConfirmTitle": {
    message: "{name}의 플랜 변경",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): page title with the workspace's name (Render capitalizes Plan here)",
  },
  "workspaces.updatePlanBack": {
    message: "뒤로",
    description:
      "Accessible label of the plan pages' Back button, and the confirmation's Back action (w3/m708)",
  },
  "workspaces.updatePlanSelectTitle": {
    message: "플랜 선택",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading of the plan cards",
  },
  "workspaces.updatePlanCompare": {
    message: "플랜에 대해 자세히 알아보거나 비교하려면 {link}를 방문하세요.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): line under Select a plan; {link} is the updatePlanPricingLink link to bex's pricing page",
  },
  "workspaces.updatePlanPricingLink": {
    message: "요금 페이지",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): the link in updatePlanCompare",
  },
  "workspaces.updatePlanPaymentTitle": {
    message: "결제 수단",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading of the payment method section",
  },
  "workspaces.updatePlanCardRequired": {
    message:
      "이 워크스페이스 플랜은 유료 서비스와 컴퓨팅을 위해 카드가 필요합니다.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): notice while a plan other than Hobby is selected",
  },
  "workspaces.updatePlanHowBillingWorks": {
    message: "결제 방식 안내",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): link beside updatePlanCardRequired to bex's billing docs",
  },
  "workspaces.updatePlanWorkspaceBillingTitle": {
    message: "워크스페이스 결제",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading beside the card on file",
  },
  "workspaces.updatePlanWorkspaceBillingBody": {
    message:
      "결제는 워크스페이스마다 별도로 이루어집니다. 이 워크스페이스의 유료 서비스나 컴퓨팅 요금이 카드로 청구됩니다.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): line under updatePlanWorkspaceBillingTitle",
  },
  "workspaces.updatePlanErrorsSummary": {
    message: "선택한 항목에 오류가 있습니다. 계속하려면 확인 후 수정하세요.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): summary under the plan rules a selection breaks",
  },
  "workspaces.updatePlanErrorPrefix": {
    message: "오류가 발생했습니다. {message}",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): a refused change; {message} is the reason",
  },
  "workspaces.updatePlanPaymentRequired": {
    message: "유료 플랜으로 업그레이드하려면 유효한 카드를 추가하세요.",
    description:
      "The plan pages' message when bex-api refuses a paid plan with PAYMENT_REQUIRED (w3/m708)",
  },
  "workspaces.updatePlanServerError": {
    message: "제출 중 서버 오류가 발생했습니다. 다시 시도하세요",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): fallback reason when an upgrade fails without one",
  },
  "workspaces.updatePlanSubmit": {
    message: "플랜 선택",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): submit button",
  },
  "workspaces.updatePlanCancel": {
    message: "취소",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): cancel button, back to where the page was opened from",
  },
  "workspaces.updatePlanNoPermission": {
    message:
      "내 역할로는 이 워크스페이스의 플랜을 변경할 수 없습니다. 워크스페이스 관리자에게 요청하세요.",
    description:
      "The plan pages' notice for a member who cannot change the plan (can_manage) (w3/m708)",
  },
  "workspaces.planCurrentBadge": {
    message: "현재 플랜",
    description:
      "Badge on the workspace's own plan card on the plan page (Render's TeamPlanPicker, w3/m708)",
  },
  "workspaces.planNewBadge": {
    message: "새 플랜",
    description:
      "Badge on the chosen plan card on the plan page (Render's TeamPlanPicker, w3/m708)",
  },
  "workspaces.planContact": {
    message: "문의하기",
    description:
      "Enterprise card's contact action on the plan page, Render's Get in touch (w3/m708)",
  },
  "workspaces.updatePlanSummaryTitle": {
    message: "새 플랜 요약",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): heading of the plan comparison and the card on file",
  },
  "workspaces.updatePlanConfirmDowngradeTitle": {
    message: "다운그레이드 확인",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): heading of the typed confirmation a downgrade asks for",
  },
  "workspaces.updatePlanConfirmChangesIncluding": {
    message: "다음을 포함한 플랜 변경을 시작하려면:",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): lead-in above the list of what a downgrade changes",
  },
  "workspaces.updatePlanConfirmTypeAfterList": {
    message: "텍스트 상자에 {phrase}를 입력하고 확인 버튼을 클릭하세요.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): the typed phrase after the list of changes; {phrase} is 'sudo downgrade workspace <name>' (rendered bold)",
  },
  "workspaces.updatePlanConfirmType": {
    message:
      "플랜 변경을 시작하려면 텍스트 상자에 {phrase}를 입력하고 확인 버튼을 클릭하세요.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): the typed phrase when the downgrade lists no changes; {phrase} is 'sudo downgrade workspace <name>' (rendered bold)",
  },
  "workspaces.updatePlanConfirmSubmit": {
    message: "확인",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): confirm button",
  },
  "workspaces.updatePlanErrorTitle": {
    message: "오류가 발생했습니다.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): title of a refused change",
  },
  "workspaces.updatePlanError": {
    message: "플랜을 업데이트하는 중 오류가 발생했습니다.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): fallback reason when the change fails without one",
  },
  "workspaces.updatePlanRemovesOrganization": {
    message: "조직이 삭제됩니다.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): bold start of the change an org primary's downgrade below Scale makes (ADR115 D6)",
  },
  "workspaces.updatePlanRemovesOrganizationDetail": {
    message:
      "조직 수준 기능이 종료되며, 이 워크스페이스는 독립 워크스페이스로 계속 유지됩니다.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): rest of the org removal line after updatePlanRemovesOrganization",
  },
  "workspaces.planEffectItemsAndMore_other": {
    message: "{items} 외 {count}개",
    description:
      "Downgrade confirmation effects list (w3/165): names up to 3 affected resources plus {count} more, Render's warning builder format",
  },
  "workspaces.planEffectOrgLoginEnforcementLead": {
    message: "조직 수준의 로그인 강제 설정이 제거됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when dissolving an org that enforces 2FA or Google login",
  },
  "workspaces.planEffectOrgLoginEnforcementDetail": {
    message:
      "팀원은 워크스페이스의 로그인 강제 설정에 따라 다른 로그인 방식을 사용할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectOrgLoginEnforcementLead",
  },
  "workspaces.planEffectLoginEnforcementLead": {
    message: "워크스페이스의 로그인 강제 설정이 해제됩니다.",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): bold lead when a downgrade below Pro disables the workspace's own 2FA or Google login enforcement",
  },
  "workspaces.planEffectLoginEnforcementDetail": {
    message: "멤버는 {list} 없이 로그인할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): detail after planEffectLoginEnforcementLead, naming each disabled requirement",
  },
  "workspaces.planEffectLoginEnforcementTwoFactor": {
    message: "2단계 인증",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): name of the 2FA requirement inside planEffectLoginEnforcementDetail",
  },
  "workspaces.planEffectLoginEnforcementGoogleLogin": {
    message: "Google 로그인",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): name of the Google login requirement inside planEffectLoginEnforcementDetail",
  },
  "workspaces.planEffectPitrRetentionLead": {
    message:
      "특정 시점 복구(PITR) 보존 기간이 {from}일에서 {to}일로 줄어듭니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead in Render's words when PITR window narrows from {from} to {to} days",
  },
  "workspaces.planEffectPitrRetentionDetail": {
    message:
      "유료 Postgres 데이터베이스는 최근 {to}일 이내로만 복구할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectPitrRetentionLead when no paid Postgres databases are present yet",
  },
  "workspaces.planEffectPitrRetentionAffectedDetail_other": {
    message: "데이터베이스 {count}개({list})에 영향을 줍니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectPitrRetentionLead naming {count} paid Postgres databases",
  },
  "workspaces.planEffectLogsMetricsRetentionLead": {
    message: "로그 및 지표 보존 기간이 {from}일에서 {to}일로 줄어듭니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when log and metrics retention narrows from {from} to {to} days",
  },
  "workspaces.planEffectLogsMetricsRetentionDetail": {
    message: "{to}일이 지난 로그와 지표는 더 이상 확인할 수 없습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectLogsMetricsRetentionLead",
  },
  "workspaces.planEffectKeptBuildsLead": {
    message:
      "즉시 롤백용으로 보존되는 빌드 수가 {from}개에서 {to}개로 줄어듭니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when kept builds per service narrows from {from} to {to}",
  },
  "workspaces.planEffectKeptBuildsDetail": {
    message: "서비스당 최근 {to}개를 초과하는 오래된 빌드는 정리됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectKeptBuildsLead",
  },
  "workspaces.planEffectAutoscalingActiveLead": {
    message: "자동 확장이 비활성화됩니다",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when services already have autoscaling enabled",
  },
  "workspaces.planEffectAutoscalingActiveDetail_other": {
    message:
      "대상은 활성 서비스 {count}개({list})입니다. 각 서비스는 수동으로 설정한 인스턴스 수로 돌아갑니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAutoscalingActiveLead for {count} services",
  },
  "workspaces.planEffectAutoscalingUnavailableLead": {
    message: "오토스케일링을 사용할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when autoscaling is gated below Pro and no service uses it",
  },
  "workspaces.planEffectAutoscalingUnavailableDetail": {
    message: "앞으로는 인스턴스 수를 수동으로 설정할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAutoscalingUnavailableLead (Render's wording)",
  },
  "workspaces.planEffectWebhooksExistingLead": {
    message: "새 웹훅을 추가할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby with existing webhooks",
  },
  "workspaces.planEffectWebhooksExistingDetail": {
    message: "기존 웹훅({list})은 계속 전송되지만 새로 추가할 수는 없습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksExistingLead",
  },
  "workspaces.planEffectWebhooksUnavailableLead": {
    message: "웹훅을 사용할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby with no existing webhooks",
  },
  "workspaces.planEffectWebhooksUnavailableDetail": {
    message: "Hobby 워크스페이스에서는 웹훅 대상을 추가할 수 없습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksUnavailableLead",
  },
  "workspaces.planEffectWebhooksLimitLead": {
    message: "웹훅 대상 한도가 {from}개에서 {to}개로 줄어듭니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when webhook destination cap narrows from {from} to {to}",
  },
  "workspaces.planEffectWebhooksLimitExistingDetail": {
    message:
      "기존 웹훅({list})은 계속 전송되지만 {to}개 미만이 될 때까지 추가할 수 없습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when existing webhooks exceed {to}",
  },
  "workspaces.planEffectWebhooksLimitOneDetail": {
    message: "최대 {to}개의 웹훅 대상을 구성할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when cap is 1",
  },
  "workspaces.planEffectWebhooksLimitManyDetail": {
    message: "최대 {to}개의 웹훅 대상을 구성할 수 있습니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when cap is more than 1",
  },
  "workspaces.planEffectRequestLogsLead": {
    message: "HTTP 요청 로그와 응답 지연 시간 지표를 사용할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when request logs and latency metrics are gated below Pro",
  },
  "workspaces.planEffectRequestLogsDetail": {
    message:
      "Hobby 워크스페이스에는 기본 애플리케이션 로그와 리소스 지표만 포함됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectRequestLogsLead",
  },
  "workspaces.planEffectAuditLogsLead": {
    message: "워크스페이스 감사 로그를 사용할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when audit logs are gated below Pro",
  },
  "workspaces.planEffectAuditLogsDetail": {
    message:
      "나중에 다시 업그레이드하면 업그레이드 날짜부터 새 감사 로그 기록이 시작됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAuditLogsLead",
  },
  "workspaces.planEffectManagedOidcLead": {
    message: "관리형 OIDC 토큰 마운트가 중지됩니다",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when services currently mount Managed OIDC tokens",
  },
  "workspaces.planEffectManagedOidcDetail_other": {
    message: "({count}개 서비스의 다음 배포 시: {list}).",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectManagedOidcLead for {count} services",
  },
  "workspaces.planEffectBillingEmailLead": {
    message: "사용자 지정 청구 이메일이 초기화됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby clears a custom billing email",
  },
  "workspaces.planEffectBillingEmailDetail": {
    message:
      "청구서와 결제 알림은 워크스페이스 소유자의 계정 이메일로 전송됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectBillingEmailLead",
  },
  "workspaces.planEffectCustomDomainsLead": {
    message: "{to}개를 초과하는 사용자 지정 도메인에는 요금이 부과됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when workspace has more custom domains than target plan includes",
  },
  "workspaces.planEffectCustomDomainsDetail": {
    message:
      "이 워크스페이스에는 현재 사용자 지정 도메인 {from}개가 있으며, 포함된 {to}개를 초과하는 도메인은 월 도메인당 {price}가 청구됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectCustomDomainsLead",
  },
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other": {
    message:
      "{count}개 워크스페이스({list})가 포함된 사용자 지정 도메인 {to}개를 초과합니다. 워크스페이스당 {to}개를 초과하는 도메인은 월 도메인당 {price}가 청구됩니다.",
    description:
      "Downgrade confirmation effect (w33/m1048): detail after planEffectCustomDomainsLead naming {count} affected org workspaces",
  },
  "workspaces.planEffectAgentIdleTimeoutLead": {
    message:
      "사용자 지정 에이전트 세션 유휴 시간 제한을 사용할 수 없게 됩니다.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when downgrading below Enterprise drops custom agent idle timeouts",
  },
  "workspaces.planEffectAgentIdleTimeoutDetail": {
    message: "새 에이전트 세션은 기본 5분 유휴 시간 제한을 사용합니다.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAgentIdleTimeoutLead",
  },
  "workspaces.planUpdated": {
    message: "이제 워크스페이스가 {plan} 플랜을 사용합니다.",
    description:
      "Toast after a plan change, Render's plan-updated toast; {plan} is the plan's name (w3/m708)",
  },
  "workspaces.planUpdatedWelcome": {
    message: "{plan} 플랜에 오신 것을 환영합니다.",
    description:
      "Toast after a change to Scale, Render's welcome; {plan} is the plan's name (w3/m708)",
  },
  "workspaces.planComparisonCurrent": {
    message: "현재 플랜",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): badge on the current plan's side of the comparison",
  },
  "workspaces.planComparisonNew": {
    message: "새 플랜",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): badge on the new plan's side of the comparison",
  },
  "workspaces.planComparisonHighlights": {
    message: "주요 내용",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): label above each side's highlights (shown in capitals)",
  },
  "workspaces.planComparisonMissing": {
    message: "포함되지 않음:",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3-routine/273): read by a screen reader before a crossed-out highlight, a feature that plan does not have; never shown",
  },
  "workspaces.planHighlightJustForMe": {
    message: "나만 사용",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's one seat",
  },
  "workspaces.planHighlightUnlimitedMembers": {
    message: "팀원 무제한",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): unlimited seats",
  },
  "workspaces.planHighlightIncludedDomains": {
    message: "사용자 지정 도메인 {included}개 포함, 이후 도메인당 {price}",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): custom domains included before they are metered; {included} is the count, {price} bex's price per domain (ADR030 §16)",
  },
  "workspaces.planHighlightUnlimitedDomains": {
    message: "사용자 지정 도메인 무제한",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): every custom domain included (Enterprise)",
  },
  "workspaces.planHighlightTwoEnvironments": {
    message: "프로젝트당 환경 2개",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's environments per project",
  },
  "workspaces.planHighlightUnlimitedEnvironments": {
    message: "프로젝트와 환경 무제한",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): unlimited projects and environments",
  },
  "workspaces.planHighlightRetention": {
    message: "로그 및 메트릭 {days}일 보관",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): how far back logs and metrics reach; {days} is the number of days",
  },
  "workspaces.planHighlightBasicLogs": {
    message: "기본 로그 및 메트릭",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's logs and metrics, without request logs",
  },
  "workspaces.planHighlightRequestLogs": {
    message: "HTTP 요청 로그 및 응답 시간 메트릭",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Pro's HTTP request logs and response time metrics",
  },
  "workspaces.planHighlightKeptBuilds": {
    message: "즉시 롤백용 빌드 {builds}개 보관",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): builds kept for rollback; {builds} is the count (core.KeptBuilds)",
  },
  "workspaces.planHighlightAuditLogs": {
    message: "워크스페이스 감사 로그",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): workspace audit logs (Pro and higher)",
  },
  "workspaces.planHighlightOrganization": {
    message: "조직(추가 워크스페이스, 추가 역할, 인바운드 IP 규칙)",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): what an organization adds (Scale and higher, ADR115)",
  },
  "workspaces.planBlockerMemberLimitTitle": {
    message: "팀 사용자가 너무 많습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the workspace has more people than the plan seats",
  },
  "workspaces.planBlockerMemberLimitOne": {
    message: "{plan} 워크스페이스에는 사용자 1명만 둘 수 있습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan with one seat; {plan} is the plan's name",
  },
  "workspaces.planBlockerMemberLimitMany": {
    message:
      "{plan} 워크스페이스에는 사용자를 최대 {limit}명까지 둘 수 있습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan with several seats; {plan} is the plan's name, {limit} its seats",
  },
  "workspaces.planBlockerUpdateTeamMembers": {
    message: "팀원 업데이트",
    description:
      "Render's plan rule on its plan page (w3/m708): link to Workspace Settings' Team section",
  },
  "workspaces.planBlockerServiceLimitTitle": {
    message: "워크스페이스에 서비스가 너무 많습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the workspace has more services than the plan allows",
  },
  "workspaces.planBlockerServiceLimit": {
    message:
      "{plan} 워크스페이스에는 서비스를 최대 {limit}개까지 둘 수 있습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): the plan's service cap; {plan} is the plan's name, {limit} its cap",
  },
  "workspaces.planBlockerUpdateServices": {
    message: "서비스 업데이트",
    description:
      "Render's plan rule on its plan page (w3/m708): link to the workspace's services",
  },
  "workspaces.planBlockerWorkspaceLimitTitle": {
    message: "Hobby 워크스페이스가 너무 많습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the caller already has the most Hobby workspaces allowed",
  },
  "workspaces.planBlockerWorkspaceLimit": {
    message:
      "Hobby 워크스페이스는 {limit}개를 넘을 수 없습니다. 업그레이드하거나 다른 Hobby 워크스페이스를 삭제하세요.",
    description:
      "Render's plan rule on its plan page (w3/m708): the cap on a person's Hobby workspaces; {limit} is the cap",
  },
  "workspaces.planBlockerWorkspaceLimitsDocs": {
    message: "워크스페이스 한도",
    description:
      "Render's plan rule on its plan page (w3/m708): link to bex's docs on workspace limits",
  },
  "workspaces.planBlockerWorkspacesTitle": {
    message: "워크스페이스가 너무 많습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when an org primary's downgrade leaves secondary workspaces",
  },
  "workspaces.planBlockerWorkspaces": {
    message: "{plan}은(는) 워크스페이스를 2개 이상 지원하지 않습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan without an organization; {plan} is the plan's name",
  },
  "workspaces.planBlockerUpdateWorkspaces": {
    message: "워크스페이스 업데이트",
    description:
      "Render's plan rule on its plan page (w3/m708): link to the organization's workspaces",
  },
  "workspaces.planBlockerRolesTitle": {
    message: "사용할 수 없는 역할을 쓰는 동안에는 다운그레이드할 수 없습니다",
    description:
      "Render's plan rule on its plan page (w3/m708): title when members or invites hold roles the plan does not offer",
  },
  "workspaces.planBlockerRolesOne": {
    message:
      "{plan}은(는) {roles} 역할을 지원하지 않습니다. 워크스페이스를 다운그레이드하려면 먼저 해당 팀원과 대기 중인 초대를 Developer 또는 Admin으로 변경하세요.",
    description:
      "Render's plan rule on its plan page (w3/m708): one role the plan lacks; {plan} is the plan's name, {roles} the role",
  },
  "workspaces.planBlockerRolesMany": {
    message:
      "{plan}은(는) {roles} 역할을 지원하지 않습니다. 워크스페이스를 다운그레이드하려면 먼저 해당 팀원과 대기 중인 초대를 Developer 또는 Admin으로 변경하세요.",
    description:
      "Render's plan rule on its plan page (w3/m708): several roles the plan lacks; {plan} is the plan's name, {roles} the roles",
  },
  "workspaces.planBlockerIpRulesTitle": {
    message: "다운그레이드하기 전에 IP 허용 목록을 삭제해야 합니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when inbound IP rules stand in the way (Render's words for them on its confirmation)",
  },
  "workspaces.planBlockerIpRules": {
    message:
      "플랜을 변경하기 전에 워크스페이스, 환경, 서비스의 IP 허용 목록 구성을 모두 삭제하세요.",
    description:
      "Render's plan rule on its plan page (w3/m708): what to remove for planBlockerIpRulesTitle",
  },
  "workspaces.planBlockerUpdateIpRules": {
    message: "인바운드 IP 규칙 업데이트",
    description:
      "Render's plan rule on its plan page (w3/m708): link to Workspace Settings' inbound IP rules",
  },
  "workspaces.planBlockerOtherTitle": {
    message: "이 플랜은 아직 선택할 수 없습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): title of a refusal kind this dashboard does not know yet",
  },
  "workspaces.planBlockerOther": {
    message: "이 워크스페이스는 아직 {plan} 플랜의 한도를 충족하지 않습니다.",
    description:
      "Render's plan rule on its plan page (w3/m708): line under planBlockerOtherTitle; {plan} is the plan's name",
  },
  "workspaces.paywallUpgrade": {
    message: "업그레이드",
    description:
      "A plan paywall's button to the workspace's change-plan dialog (Render's words; environments per project, services per workspace)",
  },
  "workspaces.paywallLearnMore": {
    message: "자세히 알아보기",
    description:
      "A plan paywall's link to the docs on the limit (Render's words)",
  },
};

export default koWorkspaces;
