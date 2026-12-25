const koRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "레지스트리 자격 증명",
  "registryCredentials.description":
    "비공개 외부 이미지 레지스트리(Docker Hub, GHCR, GitLab Container Registry, ECR 등)의 자격 증명입니다. 기존 이미지 서비스가 해당 레지스트리에서 이미지를 가져올 수 있게 합니다.",
  "registryCredentials.colName": "이름",
  "registryCredentials.rowCount_other": "총 {count}개 행",
  "registryCredentials.colCreatedBy": "만든 사람",
  "registryCredentials.colCreated": "생성일",
  "registryCredentials.colRegistry": "레지스트리",
  "registryCredentials.colUpdated": "수정일",
  "registryCredentials.actions": "{name} 작업",
  "registryCredentials.remove": "삭제",
  "registryCredentials.removeTitle": "자격 증명 삭제",
  "registryCredentials.removeBody":
    "레지스트리 자격 증명에서 {name}을(를) 삭제하시겠습니까?",
  "registryCredentials.removeWarning":
    "더 이상 이 자격 증명으로 비공개 이미지에 액세스할 수 없습니다. 이 작업은 되돌릴 수 없습니다.",
  "registryCredentials.removeConfirm": "자격 증명 삭제",
  "registryCredentials.removeSuccess": "{name}을(를) 삭제했습니다",
  "registryCredentials.removeError": "{name} 삭제 실패",
  "registryCredentials.replaceTitle": "자격 증명 교체 및 제거",
  "registryCredentials.replaceBody_other":
    "서비스 {count}개가 이 자격 증명을 사용합니다. 제거하기 전에 다른 자격 증명으로 전환하세요.",
  "registryCredentials.replaceChoice": "교체할 자격 증명",
  "registryCredentials.replaceSelect": "자격 증명 선택",
  "registryCredentials.replaceNew": "새 자격 증명 추가",
  "registryCredentials.replaceValidate": "교체 자격 증명 확인",
  "registryCredentials.replaceConfirm": "교체 및 제거",
  "registryCredentials.replaceInvalidServices":
    "교체할 자격 증명으로 {services}의 이미지를 가져올 수 없습니다.",
  "registryCredentials.replaceError":
    "레지스트리 자격 증명을 교체하지 못했습니다.",
  "registryCredentials.replaceLoadError":
    "이 자격 증명을 사용하는 서비스를 확인하지 못했습니다.",
  "registryCredentials.replaceRetry": "다시 시도",
  "registryCredentials.replaceChange": "교체 자격 증명 변경",
  "registryCredentials.replaceSuccess_other":
    "{name}을(를) 제거하고 서비스 {count}개를 업데이트했습니다.",
  "registryCredentials.emptyTitle": "레지스트리 자격 증명 없음",
  "registryCredentials.emptyBody":
    "서비스가 비공개 레지스트리에서 이미지를 가져올 수 있도록 자격 증명을 추가하세요.",
  "registryCredentials.forbiddenTitle": "권한 없음",
  "registryCredentials.forbiddenBody":
    "이 워크스페이스의 레지스트리 자격 증명을 관리할 권한이 없습니다.",
  "registryCredentials.errorTitle":
    "레지스트리 자격 증명을 불러오지 못했습니다",
  "registryCredentials.errorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "registryCredentials.create": "자격 증명 추가",
  "registryCredentials.createTitle": "자격 증명 추가",
  "registryCredentials.createDescription":
    "외부 {link} 저장에 대해 자세히 알아보세요.",
  "registryCredentials.fieldUsername": "사용자 이름",
  "registryCredentials.fieldAuthToken": "개인 액세스 토큰",
  "registryCredentials.usernameControl": "제어 문자를 포함할 수 없습니다",
  "registryCredentials.usernameTooLong": "최대 253바이트",
  "registryCredentials.authTokenTooLong": "최대 64 KiB",
  "registryCredentials.fieldName": "이름",
  "registryCredentials.createCancel": "취소",
  "registryCredentials.createSubmit": "자격 증명 추가",
  "registryCredentials.createSuccess": "{host}용 자격 증명을 추가했습니다",
  "registryCredentials.createError":
    "레지스트리 자격 증명을 추가하지 못했습니다",
  "registryCredentials.edit": "편집",
  "registryCredentials.editTitle": "레지스트리 자격 증명 편집",
  "registryCredentials.editDescription":
    "자격 증명의 이름과 사용자 이름을 변경하거나 토큰을 교체할 수 있습니다. 레지스트리는 변경할 수 없습니다.",
  "registryCredentials.editSubmit": "변경 사항 저장",
  "registryCredentials.fieldAuthTokenKeep":
    "현재 토큰을 유지하려면 비워 두세요",
  "registryCredentials.fieldAuthTokenKeepHint":
    "저장된 토큰은 표시되지 않습니다. 토큰을 교체할 때만 새 값을 입력하세요.",
  "registryCredentials.updateSuccess":
    "레지스트리 자격 증명을 업데이트했습니다.",
  "registryCredentials.updateError":
    "레지스트리 자격 증명을 업데이트하지 못했습니다.",
  "registryCredentials.createDescriptionLink": "레지스트리 자격 증명",
  "registryCredentials.fieldNamePlaceholder": "내 자격 증명",
  "registryCredentials.fieldRegistry": "레지스트리",
  "registryCredentials.fieldRegistryPlaceholder": "레지스트리 선택",
  "registryCredentials.fieldAuthTokenOrPassword":
    "개인 액세스 토큰 또는 비밀번호",
  "registryCredentials.helpGithub":
    "{link} {path}에서 {permission} 권한이 있는 개인 액세스 토큰을 만들어야 합니다.",
  "registryCredentials.helpGitlab":
    "{link}에서 {path}(으)로 이동해 {permission} 권한이 있는 개인 액세스 토큰을 만들어야 합니다.",
  "registryCredentials.helpDocker":
    "Docker Hub 사용자 이름과 비밀번호를 입력하거나, {link} {path}에서 {permission} 액세스 권한이 있는 액세스 토큰을 만들어 비밀번호 대신 사용하세요.",
  "registryCredentials.helpGoogle":
    "{link}에서 {permission} 권한이 있는 서비스 계정을 만들어야 합니다.",
  "registryCredentials.helpEcr":
    "사용자 이름은 ECR 저장소를 소유한 AWS 계정 ID입니다. 개인 액세스 토큰은 {command} 명령을 실행해 얻습니다. 자세한 내용은 {link}를 참고하세요.",
  "registryCredentials.helpEcrLink": "AWS 문서",
  "registryCredentials.fieldRegistryImmutable":
    "레지스트리는 생성 후 변경할 수 없습니다.",
};

export default koRegistryCredentials;
