const koAudit: Record<string, string> = {
  "audit.title": "감사 로그",
  "audit.description":
    "이 워크스페이스에서 누가 무엇을 했는지 허용 및 거부 여부와 함께 최신순으로 표시합니다. 워크스페이스 관리자만 볼 수 있습니다.",
  "audit.columnTimestamp": "타임스탬프",
  "audit.columnActor": "수행자",
  "audit.columnSource": "출처",
  "audit.columnAction": "작업",
  "audit.columnStatus": "상태",
  "audit.columnResource": "리소스",
  "audit.changeRename": "이름 {from} → {to}",
  "audit.changeDomain": "도메인 {domain}",
  "audit.changeEnvGroup": "환경 그룹 {name}",
  "audit.changeEnvVars": "변수 {keys}",
  "audit.changeSecretFiles": "시크릿 파일 {names}",
  "audit.changeGrantScopes": "스코프 {scopes}",
  "audit.changeInstance": "인스턴스 {instance}",
  "audit.statusAllowed": "허용됨",
  "audit.statusDenied": "거부됨",
  "audit.actorUnknown": "알 수 없음",
  "audit.actorOutsider": "멤버 아님",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "더 보기",
  "audit.emptyTitle": "아직 감사 이벤트가 없습니다",
  "audit.emptyBody": "이 워크스페이스의 쓰기 작업이 여기에 표시됩니다.",
  "audit.errorTitle": "감사 로그를 불러오지 못했습니다",
  "audit.errorBody":
    "이 워크스페이스의 감사 기록을 불러오는 중 문제가 발생했습니다. 다시 시도하세요.",
  "audit.unavailableTitle": "감사 로그가 구성되지 않았습니다",
  "audit.unavailableBody":
    "이 bex 배포에는 감사 로그 저장소가 구성되어 있지 않습니다.",
  "audit.planTitle": "감사 로그는 Pro 요금제가 필요합니다",
  "audit.planBody":
    "감사 로그는 Pro 요금제 이상에서 사용할 수 있습니다. 이 워크스페이스는 Hobby 요금제입니다.",
  "audit.exportStart": "시작일 (UTC)",
  "audit.exportEnd": "종료일 (UTC)",
  "audit.exportCSV": "CSV로 내보내기",
  "audit.exportHint":
    "최대 {days}일 분량의 이벤트(타임스탬프, 수행자, 이벤트, 상태, 메타데이터)를 내보냅니다.",
  "audit.exportRangeOrder": "종료일은 시작일과 같거나 그 이후여야 합니다.",
  "audit.exportRangeTooLong": "내보내기는 최대 {days}일까지 가능합니다.",
  "audit.exportTooLarge":
    "이 기간에는 한 번에 내보낼 이벤트가 너무 많습니다. 더 짧은 기간을 선택하세요.",
  "audit.exportFailed": "내보내기에 실패했습니다. 다시 시도하세요.",
  "audit.exportRangeMissing": "시작일과 종료일을 선택하세요.",
};

export default koAudit;
