import type { TranslationEntry } from "@/i18n";

const koDeploys: Record<string, TranslationEntry> = {
  "deploys.statusCreated": {
    message: "시작됨",
    description: "Deploy status: created",
  },
  "deploys.statusQueued": {
    message: "대기 중",
    description: "Deploy status: queued",
  },
  "deploys.statusBuildInProgress": {
    message: "빌드 중",
    description: "Deploy status: build_in_progress",
  },
  "deploys.statusBuildFailed": {
    message: "빌드 실패",
    description: "Deploy status: build_failed",
  },
  "deploys.statusPreDeployInProgress": {
    message: "사전 배포",
    description: "Deploy status: pre_deploy_in_progress",
  },
  "deploys.statusPreDeployFailed": {
    message: "사전 배포 실패",
    description: "Deploy status: pre_deploy_failed",
  },
  "deploys.statusUpdateInProgress": {
    message: "진행 중",
    description: "Deploy status: update_in_progress",
  },
  "deploys.statusUpdateFailed": {
    message: "실패",
    description: "Deploy status: update_failed",
  },
  "deploys.statusLive": {
    message: "라이브",
    description: "Deploy status: live",
  },
  "deploys.statusCanceled": {
    message: "취소됨",
    description: "Deploy status: canceled",
  },
  "deploys.statusDeactivated": {
    message: "배포 성공",
    description: "Deploy status: deactivated",
  },
  "deploys.statusDeployFailed": {
    message: "배포 실패",
    description:
      "Deploy status in Render's words (w4/m994): any failed step, shown on the deploy page and Deploys rows; the status filter keeps one label per state",
  },
  "deploys.listCanceledWhenStarted": {
    message: "{deploy} 시작 시 취소됨",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started; {deploy} is a link to that deploy",
  },
  "deploys.listCanceledWhenNewerStarted": {
    message: "더 새로운 배포 시작 시 취소됨",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started, which the cancel reason does not name",
  },
  "deploys.statusUnknown": {
    message: "알 수 없음",
    description: "Deploy status: unrecognized backend value",
  },
  "deploys.imageDigestCopy": {
    message: "이미지 다이제스트 복사",
    description:
      "Deploy header: accessible label of the button copying the image digest the deploy ran",
  },
  "deploys.imageDigestCopied": {
    message: "이미지 다이제스트를 복사했습니다",
    description: "Deploy header: toast after copying the image digest",
  },
  "deploys.imageDigestCopyError": {
    message: "클립보드에 복사하지 못했습니다",
    description: "Deploy header: toast when copying the image digest fails",
  },
  "deploys.duration": {
    message: "소요 시간",
    description: "Deploy header: elapsed build/deploy time label",
  },
  "deploys.factStatus": {
    message: "상태",
    description:
      "Deploy page: label of the deploy's Status fact (Render's STATUS)",
  },
  "deploys.factDeployed": {
    message: "배포 시각",
    description:
      "Deploy page: label of the fact giving when the deploy was created (Render's DEPLOYED)",
  },
  "deploys.factSource": {
    message: "소스",
    description:
      "Deploy page: label of the fact naming the commit or image the deploy ran (Render's SOURCE)",
  },
  "deploys.factScaling": {
    message: "스케일링",
    description:
      "Deploy page (w1/m661, Render's DeployDetailsHeader): label of the fact counting the service's instances that run this deploy",
  },
  "deploys.scalingInstances_other": {
    message: "인스턴스 {total}개 중 {deployed}개",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (other)",
  },
  "deploys.factPreDeploy": {
    message: "사전 배포",
    description:
      "Deploy page: label of the fact giving the outcome of the deploy's pre-deploy command",
  },
  "deploys.factImage": {
    message: "이미지",
    description:
      "Deploy page: label of the fact giving the image the deploy ran",
  },
  "deploys.preDeployRunning": {
    message: "실행 중",
    description:
      "Deploy page: Pre-deploy fact value while the pre-deploy command runs",
  },
  "deploys.preDeploySucceeded": {
    message: "성공",
    description:
      "Deploy page: Pre-deploy fact value once the pre-deploy command succeeded",
  },
  "deploys.preDeployFailed": {
    message: "실패",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command failed",
  },
  "deploys.preDeployCanceled": {
    message: "취소됨",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command was canceled",
  },
  "deploys.idLabel": {
    message: "배포 ID",
    description:
      "Deploy page: the deploy's id, named in its copy button's accessible name",
  },
  "deploys.idCopied": {
    message: "배포 ID를 복사했습니다",
    description: "Deploy page: toast after copying the deploy's id",
  },
  "deploys.idCopyFailed": {
    message: "배포 ID를 복사하지 못했습니다",
    description: "Deploy page: toast when copying the deploy's id fails",
  },
  "deploys.loadErrorTitle": {
    message: "이 배포를 불러오지 못했습니다",
    description:
      "Deploy page: title of the state shown when the deploy itself could not be read",
  },
  "deploys.loadErrorBody": {
    message:
      "지금은 이 배포를 읽을 수 없습니다. 배포 자체에는 영향이 없습니다.",
    description:
      "Deploy page: body of the state shown when the deploy itself could not be read; says the deploy is unaffected",
  },
  "deploys.durationValue": {
    message: "소요 시간 {duration}",
    description: "Deploy row: elapsed build/deploy time",
  },
  "deploys.durationInProgress": {
    message: "소요 시간 측정 중",
    description: "Deploy row: elapsed time is still running",
  },
  "deploys.durationActive": {
    message: "진행 중",
    description:
      "Deploys tab Duration column: bare running-elapsed marker (the column header supplies the label)",
  },
  "deploys.deployedAt": {
    message: "{timestamp} 배포됨",
    description:
      'Deploy row: how long ago a live/deactivated deploy went live — {timestamp} is elapsed text like "2 hours ago" (its finish time; createdAt fallback)',
  },
  "deploys.createdAt": {
    message: "{timestamp} 생성됨",
    description:
      'Deploy row: how long ago a deploy that hasn\'t finished (created/queued/in-progress) was created — {timestamp} is elapsed text like "2 minutes ago"',
  },
  "deploys.canceledAt": {
    message: "{timestamp} 취소됨",
    description:
      'Deploy row: how long ago a canceled deploy was canceled — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.failedAt": {
    message: "{timestamp} 실패함",
    description:
      'Deploy row: how long ago a build/pre-deploy/update failure landed — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.listTriggeredBy": {
    message: "{user}님이 실행",
    description:
      "Deploys list row: after the row's time, the email of the person who triggered the deploy, with their avatar (Render's \"by <user>\", w1/220)",
  },
  "deploys.listTriggeredByYou": {
    message: "내가 실행",
    description:
      "Deploys list row: after the row's time, when the viewer triggered the deploy (Render's \"by you\", w1/220)",
  },
  "deploys.notYet": {
    message: "—",
    description:
      "Deploy header: placeholder for a timestamp that hasn't happened yet",
  },
  "deploys.triggerCreate": {
    message: "최초 배포",
    description: "Deploy header: trigger=create label",
  },
  "deploys.triggerApi": {
    message: "API 배포",
    description: "Deploy header: trigger=api label (an API-key deploy, w4/413)",
  },
  "deploys.triggerManual": {
    message: "수동 배포",
    description:
      "Deploy header: trigger=manual label (a dashboard click, w4/413)",
  },
  "deploys.triggerRollback": {
    message: "{deployId}(으)로 롤백",
    description:
      "Deploy header: trigger label for a rollback deploy, naming the restored deploy (id must stay literal — never wrap in CSS capitalize)",
  },
  "deploys.triggerManualBy": {
    message: "대시보드에서 수동 배포",
    description:
      "Deploy page Trigger fact (w1/m756, Render's DeployDetailsHeader): what another person did on a dashboard Manual Deploy, the tooltip beside their avatar and email",
  },
  "deploys.triggerManualByYou": {
    message: "내가 대시보드에서 수동 배포",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own dashboard Manual Deploy",
  },
  "deploys.triggerApiBy": {
    message: "API로 배포",
    description:
      "Deploy page Trigger fact (w1/m756): what another person did through the API, the tooltip beside their avatar and email",
  },
  "deploys.triggerApiByYou": {
    message: "내가 API로 배포",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own deploy through the API",
  },
  "deploys.triggerRollbackBy": {
    message: "대시보드에서 롤백",
    description:
      "Deploy page Trigger fact (w1/m756): another person's rollback, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackByYou": {
    message: "내가 대시보드에서 롤백",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own rollback",
  },
  "deploys.triggerApiViaClientBy": {
    message: "{client}(으)로 배포",
    description:
      "Deploy page Trigger fact (w1/m805): what another person did with an API key or token, naming the client that sent it, the tooltip beside their avatar and email ({client} is the client's User-Agent as sent: keep it literal, never translate or capitalize it)",
  },
  "deploys.triggerApiViaClientByYou": {
    message: "내가 {client}(으)로 배포",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own deploy with an API key or token, naming the client ({client} stays literal)",
  },
  "deploys.triggerRollbackApiBy": {
    message: "API로 롤백",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API with no client recorded, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackApiByYou": {
    message: "내가 API로 롤백",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API with no client recorded",
  },
  "deploys.triggerRollbackViaClientBy": {
    message: "{client}(으)로 롤백",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API, naming the client that sent it ({client} stays literal)",
  },
  "deploys.triggerRollbackViaClientByYou": {
    message: "내가 {client}(으)로 롤백",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API, naming the client ({client} stays literal)",
  },
  "deploys.triggerConfigChangeBy": {
    message: "환경 업데이트",
    description:
      "Deploy page Trigger fact (w1/m756): another person's environment change that deployed, the tooltip beside their avatar and email",
  },
  "deploys.triggerConfigChangeByYou": {
    message: "내가 환경 업데이트",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own environment change that deployed",
  },
  "deploys.triggerDeployHook": {
    message: "Deploy Hook",
    description: "Deploy row: trigger=deploy_hook label (secret-URL trigger)",
  },
  "deploys.triggerBlueprint": {
    message: "Blueprint 동기화",
    description: "Deploy row: trigger=blueprint label (Blueprint sync deploy)",
  },
  "deploys.triggerNewCommit": {
    message: "새 커밋",
    description: "Deploy row: trigger=new_commit label (git push redeploy)",
  },
  "deploys.triggerConfigChange": {
    message: "구성 변경",
    description:
      "Deploy row: trigger=config_change label (an env var, secret file, or env-group edit that deployed)",
  },
  "deploys.triggerSettingsChange": {
    message: "설정 변경",
    description:
      "Deploy row: trigger=settings_change label (a Settings save that deployed, or a plan change; w8/m135)",
  },
  "deploys.triggerRestart": {
    message: "다시 시작",
    description:
      "Deploy row: trigger=restart label (a Restart roll of the live release, w4/379)",
  },
  "deploys.triggerServiceResumed": {
    message: "서비스 재개",
    description:
      "Deploy row: trigger=service_resumed label (the deploy a Resume opened on the release the service was serving, Render's service_resumed, w3/m643)",
  },
  "deploys.triggerDeployedByRender": {
    message: "플랫폼 재빌드",
    description:
      "Deploy row: trigger=deployed_by_render label (the platform rebuilt the live commit, e.g. to ship a runtime security patch)",
  },
  "deploys.logTypeFilter": {
    message: "로그 유형",
    description:
      "Deploy log viewer: aria-label of the log-type filter dropdown (Render's All/Application/Build selector)",
  },
  "deploys.logTypeAll": {
    message: "모든 로그",
    description: "Deploy log viewer type filter: show every log type",
  },
  "deploys.logTypeApp": {
    message: "애플리케이션 로그",
    description:
      "Deploy log viewer type filter: app + pre-deploy lines, matching Render's Application bucket",
  },
  "deploys.logTypeBuild": {
    message: "빌드 로그",
    description: "Deploy log viewer type filter: build lines only",
  },
  "deploys.buildLogsStoreUnavailable": {
    message: "이전 빌드 로그를 사용할 수 없습니다",
    description:
      "Deploy detail page: title shown when the durable log store isn't wired",
  },
  "deploys.buildLogsStoreUnavailableBody": {
    message:
      "이 대시보드는 영구 로그 스토리지에 연결되어 있지 않습니다. 이 배포의 애플리케이션 로그는 계속 표시될 수 있습니다.",
    description:
      "Deploy detail page: accurate explanation of a storeless build-log response",
  },
  "deploys.detailRefreshError": {
    message:
      "이 배포를 새로 고치지 못했습니다. 마지막으로 불러온 세부 정보를 표시합니다.",
    description:
      "Deploy detail page: a background refresh of an already loaded deploy failed; the page keeps the last good details and offers a retry",
  },
  "deploys.logPartiallyLoaded": {
    message:
      "이 시간 범위의 일부만 불러왔습니다. 이전 줄을 검색하려면 이전 로그를 더 불러오세요.",
    description:
      "Deploy log viewer banner while older history remains unloaded. The panel's search and type/instance filters run over loaded lines only, so it must not claim a number of matches",
  },
  "deploys.logStepEndMissing": {
    message:
      "이 배포는 사전 배포 단계가 끝나기 전에 취소되었고 해당 단계의 완료 시간이 기록되지 않아, 이후 출력이 이 범위 밖에 있을 수 있습니다. 로그 옵션에서 더 넓은 범위를 선택하세요.",
    description:
      "Deploy log viewer: a canceled deploy's continued pre-deploy step has no recorded end, so the deploy window may omit its later output",
  },
  "deploys.logStepEndUnavailable": {
    message:
      "이 배포의 사전 배포 단계가 끝난 시점을 확인하지 못해, 이후 단계의 출력이 이 범위 밖에 있을 수 있습니다. 다시 시도하거나 로그 옵션에서 더 넓은 범위를 선택하세요.",
    description:
      "Deploy log viewer: reading a canceled deploy's continued pre-deploy step end failed; offers a retry",
  },
  "deploys.timelineTitle": {
    message: "상태 타임라인",
    description: "Deploy detail page: status-timeline card title",
  },
  "deploys.timelineCreated": {
    message: "배포 생성됨",
    description: "Deploy timeline: deploy row was created",
  },
  "deploys.timelineStarted": {
    message: "배포 시작됨",
    description: "Deploy timeline: backend-provided startedAt timestamp",
  },
  "deploys.timelineInProgress": {
    message: "배포 진행 중",
    description: "Deploy timeline: current non-terminal deploy status",
  },
  "deploys.timelineLive": {
    message: "배포 라이브",
    description: "Deploy timeline: successful terminal state",
  },
  "deploys.timelineFailed": {
    message: "배포 실패",
    description: "Deploy timeline: failed terminal state",
  },
  "deploys.timelineCanceled": {
    message: "배포 취소됨",
    description: "Deploy timeline: canceled terminal state",
  },
  "deploys.timelineDeactivated": {
    message: "배포 성공",
    description: "Deploy timeline: deactivated terminal state",
  },
  "deploys.timelineEventsUnavailable": {
    message: "서비스 이벤트를 사용할 수 없어 배포 시간만 표시합니다.",
    description:
      "Deploy timeline: graceful fallback when service-events query fails",
  },
  "deploys.autoDeployOffTitle": {
    message: "자동 배포가 꺼져 있습니다",
    description:
      "Deploys page banner title when the service's auto-deploy is off (Render, w3/064)",
  },
  "deploys.autoDeployOffBody": {
    message:
      "{branch} 브랜치에 푸시해도 이 서비스가 배포되지 않습니다. 수동으로 배포하거나 자동 배포를 다시 켜세요.",
    description: "Deploys page banner body; {branch} is the tracked git branch",
  },
  "deploys.autoDeployOffBodyNoBranch": {
    message:
      "푸시해도 이 서비스가 배포되지 않습니다. 수동으로 배포하거나 자동 배포를 다시 켜세요.",
    description: "Deploys page banner body when the branch is unknown",
  },
  "deploys.autoDeployOffSettings": {
    message: "자동 배포 설정",
    description: "Deploys page banner link to the service Settings page",
  },
  "deploys.deploysManualTitle": {
    message: "배포는 수동입니다",
    description:
      "Deploys page banner title for a repo whose pushes can't reach bex (pushDeliveryMethod unavailable)",
  },
  "deploys.deploysManualBody": {
    message:
      "bex가 이 저장소의 푸시를 받지 못하므로 푸시해도 이 서비스가 배포되지 않습니다. 수동으로 또는 Deploy Hook으로 배포하거나, GitHub 앱을 통해 저장소를 연결하세요.",
    description:
      "Deploys page banner body for a repo whose pushes can't reach bex: no Auto-Deploy setting can turn deploys on push on (Render: a public Git URL must be deployed manually)",
  },
  "deploys.columnDeploy": {
    message: "배포",
    description:
      "Deploys tab table: first column header (status, id, commit, timestamp)",
  },
  "deploys.columnTrigger": {
    message: "트리거",
    description: "Deploys tab table: column header for what triggered a deploy",
  },
  "deploys.columnDuration": {
    message: "소요 시간",
    description:
      "Deploys tab table: column header for elapsed build/deploy time",
  },
  "deploys.columnActions": {
    message: "작업",
    description:
      "Deploys tab table: accessible-only header over the Cancel/Rollback action column",
  },
  "deploys.listEmpty": {
    message: "아직 배포가 없습니다.",
    description: "Deploys tab: empty state with no status filter",
  },
  "deploys.listEmptyFiltered": {
    message: "선택한 상태와 일치하는 배포가 없습니다.",
    description: "Deploys tab: empty state while a status filter is active",
  },
  "deploys.listStatusFilterLabel": {
    message: "상태별 필터",
    description: "Deploys tab: aria-label of the status filter dropdown",
  },
  "deploys.listStatusAll": {
    message: "모든 상태",
    description: "Deploys tab: status filter option matching every deploy",
  },
  "deploys.listSearchPlaceholder": {
    message: "배포와 커밋 검색",
    description:
      "Placeholder of the deploy list's search field on every service's Deploys page (Render's text, w3/m555)",
  },
  "deploys.listSearchLabel": {
    message: "불러온 배포와 커밋 검색",
    description: "Deploys tab: accessible label for deploy-history search",
  },
  "deploys.manualBuild": {
    message: "수동 빌드",
    description:
      "Button beside a repo-backed cron job's deploy search that builds its latest commit and opens the new build (Render's Manual Build, w3/m555)",
  },
  "deploys.listClearSearch": {
    message: "검색 지우기",
    description:
      "Deploys tab: button under the no-match message that empties the search box",
  },
  "deploys.listMatchCount": {
    message: "불러온 {total}개 중 {matched}개 일치",
    description:
      "Deploys tab: count shown while a search is typed; matched = loaded deploys that match, total = loaded deploys",
  },
  "deploys.listLoadErrorTitle": {
    message: "배포를 불러오지 못했습니다",
    description:
      "Deploys tab: heading of the error state when the deploy history could not be read; a Try again button follows",
  },
  "deploys.listLoadErrorBody": {
    message: "배포에는 영향이 없습니다. 연결을 확인한 뒤 다시 시도하세요.",
    description:
      "Deploys tab: body of the error state when the deploy history could not be read and the server gave no message; a Try again button follows",
  },
  "deploys.listEmptySearch": {
    message: "검색과 일치하는 불러온 배포가 없습니다.",
    description:
      "Deploys tab: empty state when client-side search has no match",
  },
  "deploys.listCount_other": {
    message: "배포 {count}개",
    description: "Deploys tab: complete deploy count (plural)",
  },
  "deploys.listCountLoaded_other": {
    message: "배포 {count}개 불러옴",
    description:
      "Deploys tab: loaded count when more server pages remain (plural)",
  },
  "deploys.listLoadMore": {
    message: "더 보기",
    description: "Deploys tab: button fetching the next page of deploy history",
  },
  "deploys.listLoadMoreError": {
    message: "이전 배포를 불러오지 못했습니다.",
    description:
      "Deploys tab: toast when reading an older page of deploy history fails",
  },
  "deploys.logRangeLabel": {
    message: "시간 범위",
    description:
      "Deploy log viewer options menu: heading over the time-range choices",
  },
  "deploys.logRangeDeploy": {
    message: "배포 기간",
    description:
      "Deploy log viewer: the default time range — the deploy's own createdAt..finishedAt window",
  },
  "deploys.logRangeLast15m": {
    message: "최근 15분",
    description: "Deploy log viewer: relative time-range option (?r=15m)",
  },
  "deploys.logRangeLast1h": {
    message: "최근 1시간",
    description: "Deploy log viewer: relative time-range option (?r=1h)",
  },
  "deploys.logRangeLast6h": {
    message: "최근 6시간",
    description: "Deploy log viewer: relative time-range option (?r=6h)",
  },
  "deploys.logRangeLast24h": {
    message: "최근 24시간",
    description: "Deploy log viewer: relative time-range option (?r=24h)",
  },
  "deploys.logRangeLast7d": {
    message: "최근 7일",
    description: "Deploy log viewer: relative time-range option (?r=7d)",
  },
  "deploys.logWrap": {
    message: "줄 바꿈",
    description:
      "Deploy log viewer options menu: toggle wrapping long log lines vs horizontal scroll",
  },
  "deploys.logTimestamps": {
    message: "타임스탬프 표시",
    description:
      "Deploy log viewer options menu: toggle the per-line timestamp column",
  },
  "deploys.reason.http_port_waiting": {
    message: "컨테이너가 시작되기를 기다린 후 HTTP 포트를 감지합니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_waiting, w4/566)",
  },
  "deploys.reason.http_port_detecting": {
    message: "컨테이너의 HTTP 포트를 감지하는 중입니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detecting, w4/566)",
  },
  "deploys.reason.http_port_limit": {
    message:
      "감지된 HTTP 포트가 서비스의 75개 포트 한도를 초과합니다. PORT를 명시적으로 설정하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_limit, w4/566)",
  },
  "deploys.reason.http_port_detected": {
    message: "{port} 포트에서 HTTP를 감지하여 해당 포트로 서비스합니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detected, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_not_answering": {
    message:
      "{port} 포트가 연결은 수락했지만 아직 HTTP에 응답하지 않습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_not_answering, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_none_yet": {
    message:
      "아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_yet, w4/566)",
  },
  "deploys.reason.http_port_fallback": {
    message:
      "HTTP에 응답하는 포트가 없어 대체 포트 {port}을(를) 사용합니다. HTTP 리스너가 다른 포트에 바인딩되어 있다면 PORT를 해당 포트로 설정하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_fallback, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_localhost_only": {
    message:
      "0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다({ports}). 서버를 호스트 0.0.0.0에 바인딩하세요. 컨테이너가 시작되는 동안 계속 검색합니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_localhost_only, w8/388); params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.http_port_none_http": {
    message:
      "0.0.0.0에 열린 포트가 있지만({ports}) 아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_http, w8/388); params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.image_not_found": {
    message:
      "레지스트리에서 {image} 이미지를 찾을 수 없습니다. 저장소 또는 태그가 존재하지 않습니다. 이미지 URL과 태그를 확인하거나, 존재하는 다이제스트로 배포하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_not_found, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_credential_refused": {
    message:
      "{host}이(가) {image} 이미지에 대한 이 서비스의 레지스트리 자격 증명을 거부했습니다(HTTP {status}). 자격 증명의 사용자 이름과 토큰을 확인하거나, 공개 이미지를 익명으로 가져오려면 이 서비스에서 자격 증명을 제거하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_credential_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_access_refused": {
    message:
      "레지스트리가 {image} 이미지에 대한 액세스를 거부했습니다. 비공개 이미지라면 이 서비스에 {host}의 레지스트리 자격 증명을 추가하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_access_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_read_refused": {
    message:
      "레지스트리가 {image} 이미지 읽기를 거부했습니다(HTTP {status}). 이미지 URL과 태그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_read_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_registry_unreachable": {
    message:
      "레지스트리 {host}가 {minutes}분 동안 {image} 이미지 읽기에 응답하지 않았습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unreachable, w4/692); params are the sentence's values",
  },
  "deploys.reason.image_registry_unavailable": {
    message:
      "레지스트리 {host}를 사용할 수 없어 {image} 이미지를 제공하지 못했습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unavailable, w4/m669): Render's Registry unavailable cause; params are the sentence's values",
  },
  "deploys.reason.image_registry_rate_limited": {
    message:
      "레지스트리 {host}가 요청 한도 때문에 {image} 이미지 pull을 거부했습니다(HTTP 429). 요청 한도가 초기화될 때까지 기다리거나, 한도가 더 높은 계정의 레지스트리 자격 증명을 사용하거나, 이미지를 다른 레지스트리로 미러링하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_rate_limited, w4/m669): Render's Rate limited (429 error) cause with its three remedies; params are the sentence's values",
  },
  "deploys.reason.image_too_large": {
    message:
      "{image} 이미지의 압축 크기가 {size} GB로, 이미지 압축 크기 한도인 10 GB를 초과합니다. 멀티 스테이지 빌드나 더 작은 베이스 이미지 등으로 이미지 크기를 줄인 뒤 다시 배포하세요",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_too_large, w4/734): a prebuilt image over Render's 10 GB compressed-size limit, refused before any pull; {size} is its compressed size in decimal GB, a number such as 10.40; params are the sentence's values",
  },
  "deploys.reason.image_user_unknown": {
    message:
      "{image} 이미지에 설정된 사용자 {user}을(를) 이미지의 /etc/passwd 또는 /etc/group에서 찾을 수 없습니다. USER를 숫자 uid:gid 또는 이미지에 정의된 사용자로 설정한 뒤 다시 배포하세요",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_user_unknown, w6/m716): the image's OCI USER could not be resolved to a numeric uid:gid to initialize a newly created persistent disk; params are the sentence's values",
  },
  "deploys.reason.image_unavailable_serving": {
    message:
      "{cause}. 실행 중인 인스턴스에는 영향이 없지만, 재시작이나 스케일 업처럼 이미지를 다시 pull하는 작업은 이미지에 다시 접근할 수 있을 때까지 실패합니다",
    description:
      "The Image Pull Failed message of a running service whose image its registry no longer serves, by its code (bex-api DeployReason image_unavailable_serving, w4/m671); {cause} is the image reason (image_not_found, image_credential_refused or image_access_refused), worded as its own part",
  },
  "deploys.reason.build_timed_out": {
    message: "빌드가 허용 시간 내에 끝나지 않았습니다. 빌드 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_timed_out, w4/566)",
  },
  "deploys.reason.build_out_of_memory": {
    message: "코드를 빌드하는 동안 메모리가 부족했습니다({memory} 초과 사용). 빌드의 메모리 사용량을 줄이세요: 타입 검사처럼 빌드에 필요 없는 작업을 빌드 밖으로 옮기거나, NODE_OPTIONS=--max-old-space-size로 Node.js 빌드의 힙을 제한하세요",
    description: "A deploy failure reason by its code (bex-api DeployReason build_out_of_memory, w33/m590): Render's sentence for a build that ran out of its memory, then the remedy; memory is the build's limit in Render's words (e.g. 8GB)",
  },
  "deploys.reason.pre_deploy_timed_out": {
    message:
      "사전 배포 명령이 허용 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_timed_out, w4/566)",
  },
  "deploys.reason.health_timed_out": {
    message:
      "배포가 헬스 체크 허용 시간 내에 정상 상태가 되지 않았습니다. 서비스 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason health_timed_out, w4/566)",
  },
  "deploys.reason.startup_out_of_memory": {
    message:
      "시작하는 동안 인스턴스의 메모리가 부족했습니다(컴퓨팅 플랜의 {memory} 한도, 종료 코드 {code}) — 메모리 사용량을 줄이거나 더 큰 컴퓨팅 플랜을 선택하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_out_of_memory, w4/630); params are the sentence's values: memory is the compute plan's memory limit (e.g. 512Mi), code the exit code",
  },
  "deploys.reason.startup_crash_restarting": {
    message:
      "컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 {code}) — 서비스 로그에서 크래시 출력을 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_restarting, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_crash_stopped": {
    message:
      "컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 {code}) — 서비스 로그에서 크래시 출력을 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_stopped, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_restarting": {
    message:
      '컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.{hint}',
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_restarting, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_stopped": {
    message:
      '컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.{hint}',
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_stopped, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.probe_http_waiting": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트의 GET {path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_waiting_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트의 GET {path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트의 GET {path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트의 GET {path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.rollout_deadline_exceeded": {
    message: "롤아웃이 진행 제한 시간 내에 정상 상태가 되지 않았습니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason rollout_deadline_exceeded, w4/591)",
  },
  "deploys.reason.pre_deploy_window_exceeded": {
    message:
      "사전 배포 명령이 {minutes}분 제한 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_window_exceeded, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_out_of_memory": {
    message:
      "사전 배포 명령의 메모리가 부족했습니다(종료 코드 {code}). 사전 배포 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_out_of_memory, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_exited": {
    message:
      "사전 배포 명령이 종료 코드 {code}(으)로 종료되었습니다. 사전 배포 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_exited, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_failed": {
    message: "사전 배포 명령이 실패했습니다. 사전 배포 로그를 확인하세요",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_failed, w4/591)",
  },
  "deploys.reason.pre_deploy_could_not_launch": {
    message:
      "사전 배포 명령을 시작할 수 없습니다. 컨테이너 런타임이 프로그램을 실행하지 못했으며, 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_could_not_launch, w4/591)",
  },
  "deploys.reason.build_never_started": {
    message: "빌드가 시작되지 않았습니다: {cause}",
    description:
      "A deploy failure reason by its code (bex-api DeployReason build_never_started, w4/591); {cause} is the operator's wait, whose sentences are worded as parts (w5/m356)",
  },
  "deploys.reason.build_abandoned": {
    message:
      "빌드가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_abandoned, w4/591)",
  },
  "deploys.reason.deploy_abandoned": {
    message:
      "배포가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason deploy_abandoned, w4/591)",
  },
  "deploys.reason.platform_error": {
    message:
      "코드나 설정의 문제가 아니라 플랫폼 오류 때문에 bex가 이 릴리스를 적용하지 못했습니다. 참조 번호 {ref}와 함께 지원팀에 문의하세요",
    description:
      "A deploy failure reason by its code (bex-api DeployReason platform_error, w9/090): the platform refused one of bex's own changes; {ref} is the support reference, shown as-is",
  },
  "deploys.reason.canceled_suspended": {
    message: "서비스가 일시 중지되었을 때 취소됨",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_suspended, w4/591): Render's CancelReasonText for a suspend (w1/232)",
  },
  "deploys.reason.superseded_by_newer_release": {
    message: "더 최신 릴리스로 대체되었습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by_newer_release, w4/591)",
  },
  "deploys.reason.superseded_by": {
    message: "{deploy}(으)로 대체되었습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_by_restart": {
    message:
      "실행 중인 릴리스를 유지한 다시 시작 {deploy}에 의해 취소되었습니다. 이 배포가 적용하려던 내용은 배포되지 않았습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_by_restart, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with": {
    message: "{deploy}와(과) 함께 취소되었습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with_newer": {
    message: "더 최신 배포와 함께 취소되었습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with_newer, w4/591)",
  },
  "deploys.reason.restart_service_gone": {
    message: "서비스가 더 이상 존재하지 않습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_service_gone, w4/591)",
  },
  "deploys.reason.restart_wait_timed_out": {
    message: "이 다시 시작이 기다리던 배포가 {wait} 내에 끝나지 않았습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_wait_timed_out, w4/591); params are the sentence's values",
  },
  "deploys.reason.deploy_wait_timed_out": {
    message: "이 배포가 기다리던 배포가 {wait} 안에 끝나지 않았습니다",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason deploy_wait_timed_out, w4/652): a Rollback or another deploy that waited for the deploy in flight; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed_restarted": {
    message:
      "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.hint_image_default_port": {
    message:
      " 이미지가 TCP 포트를 선언하지 않아 기본값으로 사용한 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_default_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_image_declared_ports": {
    message:
      " 이미지에 선언된 TCP 포트({ports}) 중 주 포트로 선택된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 해당 포트 중 하나의 0.0.0.0에 바인딩하거나, 서비스 포트를 서버가 수신 대기하는 포트로 설정하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_declared_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_web_image_declared_ports": {
    message:
      " 이미지에 선언된 TCP 포트({ports}) 중 주 포트로 선택된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT({env})에 지정된 포트 또는 이미지에 선언된 포트 중 하나의 호스트 0.0.0.0에 바인딩해야 합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_web_image_declared_ports, w8-routine/431): a web service with no port of its own is given PORT whatever its image declares; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_only": {
    message:
      " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 {port} 포트의 0.0.0.0에 바인딩하거나, 서비스 포트를 서버가 수신 대기하는 포트로 변경하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_closed": {
    message:
      " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 {port} 포트의 호스트 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_closed, w8/416): a web service's PORT names the one port Render scans; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_last_result": {
    message: " 마지막 결과: {result}.",
    description:
      'What the failing health check last got back, which the operator appends to a health-check stall (bex-api DeployReason part hint_last_result, w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it; en starts with the space that joins it to the sentence before',
  },
  "deploys.reason.hint_configured_port_only": {
    message:
      " 서비스에 구성된 포트로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 {port} 포트의 0.0.0.0에 바인딩하거나, 서비스 포트를 서버가 수신 대기하는 포트로 변경하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_declared": {
    message:
      " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트({ports})를 선언하고 있습니다. PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하거나, 제거하여 이미지의 포트를 사용하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_configured_port_declared": {
    message:
      " 서비스에 구성된 포트로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트({ports})를 선언하고 있습니다. 설정에서 서비스 포트를 서버가 수신 대기하는 포트로 변경하거나, 제거하여 이미지의 포트를 사용하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_background_worker": {
    message:
      " 서비스가 어떤 포트로도 트래픽을 받을 필요가 없다면 Background Worker를 대신 만드세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_background_worker, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_no_http_discovered": {
    message: " 시작 시 포트 검색에서 HTTP에 응답하는 포트가 없었습니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_http_discovered, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_listening": {
    message: " 프로세스가 {port} 포트에서 수신 대기 중입니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_adopted": {
    message:
      " 프로세스가 {port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 사용합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_adopted, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_ports": {
    message:
      " 프로세스가 {port} 포트가 아니라 {ports} 포트에서 수신 대기 중입니다. 서비스 포트(또는 PORT 변수)를 HTTP를 처리하는 포트로 설정하세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_primary": {
    message:
      " 프로세스가 {port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 주 포트로 사용합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_primary, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port": {
    message:
      " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_before": {
    message:
      " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다. 이전에는 {previous} 포트에서 수신 대기했습니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_before, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_service_port": {
    message:
      " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 서비스 포트({port})의 호스트 0.0.0.0에 바인딩해야 합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_service_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_localhost": {
    message:
      " 0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다({ports}). 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_localhost, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.hint_no_open_http_port": {
    message:
      " 0.0.0.0에 열린 포트가 있지만({ports}) HTTP에 응답하는 포트가 없습니다. 서버는 PORT({port})에 지정된 포트에서 HTTP를 제공해야 합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_http_port, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.hint_reserved_port": {
    message:
      " 프로세스가 예약 포트 {reserved}에서 HTTP를 제공하고 있습니다. 대신 PORT({port})에 지정된 포트에서 0.0.0.0에 서버를 바인딩하세요. 예약 포트는 18012, 18013, 19099입니다.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_reserved_port, w1/m659); en starts with the space that joins it to the sentence before; params are the sentence's values: reserved is the reserved port the process serves HTTP on, port the one in PORT",
  },
  "deploys.reason.hint_crash_port_bind": {
    message:
      " 크래시가 포트 바인딩 문제라면: 프로세스는 $PORT({port})에서 수신 대기해야 합니다.",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_crash_port_bind, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_early_exit_port": {
    message:
      " 서버는 SIGTERM을 받을 때까지 $PORT({port})에서 계속 수신 대기해야 합니다.",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_early_exit_port, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.queued_build_limit": {
    message:
      "{noun}에서 동시 빌드 {active}/{limit}개가 활성 상태입니다. 슬롯을 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_limit, w5/m356): a full concurrent-build cap; {noun} is the cap's scope, worded by deploys.reasonParam.noun.*",
  },
  "deploys.reason.queued_cluster_full": {
    message: "클러스터의 빌드 용량이 가득 찼습니다. 슬롯을 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_cluster_full, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_slot_taken": {
    message:
      "동시에 요청된 다른 디스패치가 마지막 빌드 슬롯을 차지했습니다. 슬롯을 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_slot_taken, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_database": {
    message:
      "빌드하기 전에 연결된 데이터베이스 {database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_database, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_key_value": {
    message:
      "빌드하기 전에 연결된 Key Value {keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_key_value, w6/184): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_service": {
    message:
      "빌드하기 전에 연결된 서비스 {service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_service, w6/189): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_datastore": {
    message:
      "빌드하기 전에 연결된 데이터 저장소의 연결 정보를 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_datastore, w5/m356): what the build waited on",
  },
  "deploys.reason.waiting_database": {
    message:
      "연결된 데이터베이스 {database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_database, w6/184): waiting for a linked Postgres database to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_key_value": {
    message:
      "연결된 Key Value {keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_key_value, w6/184): waiting for a linked Key Value store to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_service": {
    message:
      "연결된 서비스 {service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_service, w6/189): waiting for a linked Blueprint service to finish its first deploy before starting the release; params are the sentence's values",
  },
  "deploys.reason.queued_build_credential": {
    message:
      "레지스트리가 이 앱의 빌드 자격 증명을 수락하기를 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_pull_credential": {
    message: "레지스트리가 이 앱의 풀 자격 증명을 수락하기를 기다리는 중입니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_pull_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity": {
    message: "빌드 용량을 기다리는 중: {detail}",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity, w5/m356): waiting for build capacity; {detail} is the build plane's own wait, shown as-is",
  },
  "deploys.reason.queued_capacity_pod": {
    message:
      "빌드 용량을 기다리는 중: 빌드 작업이 디스패치되었으며 빌드 파드가 생성되기를 기다립니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_pod, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_no_node": {
    message: "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_no_node, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_short": {
    message:
      "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다({resources} 여유 부족)",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_short, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reasonParam.kind.startup": {
    message: "시작(startup)",
    description:
      "A deploy reason's {kind} value startup (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.kind.readiness": {
    message: "준비 상태(readiness)",
    description:
      "A deploy reason's {kind} value readiness (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.noun.workspace": {
    message: "워크스페이스",
    description:
      "A deploy reason's {noun} value workspace (w5/m356): the scope of a full concurrent-build cap",
  },
  "deploys.reasonWait.duration": {
    message: "{units}",
    description:
      "A deferred restart's wait, restart_wait_timed_out's {wait} (w5/m356): {wait} is bex-api's Go duration (3h0m0s), which en keeps so the sentence reads as the API's; {units} is the duration in words (deploys.reasonWait.hours and the rest), which other languages read",
  },
  "deploys.reasonWait.hours": {
    message: "{hours}시간",
    description: "A deferred restart's wait in words (w5/m356): its hours",
  },
  "deploys.reasonWait.minutes": {
    message: "{minutes}분",
    description: "A deferred restart's wait in words (w5/m356): its minutes",
  },
  "deploys.reasonWait.seconds": {
    message: "{seconds}초",
    description: "A deferred restart's wait in words (w5/m356): its seconds",
  },
  "deploys.factBuild": {
    message: "빌드",
    description:
      "Deploy page: label of the fact naming the Build Source build ID (bld-…) this deploy ran",
  },
  "deploys.factBuildSource": {
    message: "빌드 소스",
    description:
      "Deploy page: label of the fact naming the linked Build Source (name and bds-… ID)",
  },
  "deploys.buildIdLabel": {
    message: "빌드 ID",
    description: "Deploy page: accessible field name for copying the Build ID",
  },
  "deploys.buildIdCopied": {
    message: "빌드 ID를 복사했습니다",
    description: "Deploy page: toast shown after copying the Build ID",
  },
  "deploys.buildIdCopyFailed": {
    message: "빌드 ID를 복사하지 못했습니다",
    description: "Deploy page: toast shown when copying the Build ID fails",
  },
  "deploys.buildSourceIdLabel": {
    message: "빌드 소스 ID",
    description:
      "Deploy page: accessible field name for copying the Build Source ID",
  },
  "deploys.buildSourceIdCopied": {
    message: "빌드 소스 ID를 복사했습니다",
    description: "Deploy page: toast shown after copying the Build Source ID",
  },
  "deploys.buildSourceIdCopyFailed": {
    message: "빌드 소스 ID를 복사하지 못했습니다",
    description:
      "Deploy page: toast shown when copying the Build Source ID fails",
  },
  "deploys.noticesTitle": {
    message: "알림",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the section heading over the list, shown in small capitals",
  },
  "deploys.noticeTroubleshoot": {
    message: "배포 문제를 해결하는 일반적인 방법은 {link}를 참고하세요.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the line under a failed deploy's reason; {link} is the noticeTroubleshootLink link to bex's troubleshooting docs",
  },
  "deploys.noticeTroubleshootLink": {
    message: "문서",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeTroubleshoot",
  },
  "deploys.noticeRebuildSource": {
    message: "이 배포의 빌드는 빌드 소스 {source}에서 가져왔습니다.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): first line of the entry on a failed, latest deploy whose failed build came from the Build Source the service still builds from; {source} is the Build Source's name, linking its page",
  },
  "deploys.noticeRebuildBody": {
    message:
      "최신 커밋을 다시 빌드해 이 서비스와 다른 연결된 서비스에 배포하세요.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): second line of the entry, what its Rebuild and deploy button does",
  },
  "deploys.noticeBuildCacheCleared": {
    message: "빌드 캐시를 비웠습니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the deploy was opened with Clear build cache & deploy",
  },
  "deploys.noticeFreePlan": {
    message: "무료 컴퓨팅 플랜으로 변경했습니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a settings deploy that moved the service from a paid plan to the free one",
  },
  "deploys.noticeMaintenance": {
    message:
      "bex는 플랫폼 안정성을 위해 다운타임 없는 유지보수를 주기적으로 실행합니다.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy the platform itself started (trigger deployed_by_render)",
  },
  "deploys.noticeRolledBackTo": {
    message: "{deploy}(으)로 롤백했습니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a rollback deploy; {deploy} is the target deploy's id, a link",
  },
  "deploys.noticeBuildGone": {
    message: "이 빌드가 더 이상 존재하지 않아 롤백할 수 없습니다.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a past deploy whose build is no longer stored",
  },
  "deploys.noticeSyncedFrom": {
    message: "{blueprint}에서 동기화했습니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy a Blueprint sync opened; {blueprint} is the Blueprint's id, a link",
  },
  "deploys.noticeCanceledByYou": {
    message: "내가 취소함",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled",
  },
  "deploys.noticeCanceledByYouViaApi": {
    message: "내가 API로 취소함",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled with an API key",
  },
  "deploys.noticeCanceledBy": {
    message: "{user}님이 취소함",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled; {user} is their avatar and email",
  },
  "deploys.noticeCanceledByViaApi": {
    message: "{user}님이 API로 취소함",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled with an API key; {user} is their avatar and email",
  },
  "deploys.noticeInProgress": {
    message: "{deploy}가 진행 중입니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a queued deploy; {deploy} is the noticeAnotherDeploy link to the deploy in progress",
  },
  "deploys.noticeAnotherDeploy": {
    message: "다른 배포",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeInProgress",
  },
  "deploys.noticeCancelPolicy": {
    message:
      "새 배포가 시작될 때 진행 중인 배포가 취소되지 않게 하려면 {policy}을 조정하세요.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a deploy a newer one canceled, when the workspace's Overlapping Deploy Policy is Override; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticeQueuePolicy": {
    message: "배포가 대기열에 쌓이지 않게 하려면 {policy}을 조정하세요.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a queued deploy, when the workspace's Overlapping Deploy Policy is Wait; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticePolicyLink": {
    message: "중복 배포 정책",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeCancelPolicy and noticeQueuePolicy, the workspace's Overlapping Deploy Policy",
  },
  "deploys.noticeHealthWaiting": {
    message: "내부 {link}가 성공 응답 코드를 반환하기를 기다리는 중입니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy rolling out on a service with a Health Check Path; {link} is the noticeHealthLink link to the health check docs",
  },
  "deploys.noticeHealthWaitingAt": {
    message:
      "내부 {link}가 성공 응답 코드를 반환하기를 기다리는 중입니다: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthWaiting with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthTimedOut": {
    message:
      "내부 {link}가 성공 응답 코드를 반환하기를 기다리다 시간이 초과되었습니다",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a failed deploy that ran out of its rollout window, on a service with a Health Check Path; {link} as in noticeHealthWaiting",
  },
  "deploys.noticeHealthTimedOutAt": {
    message:
      "내부 {link}가 성공 응답 코드를 반환하기를 기다리다 시간이 초과되었습니다: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthTimedOut with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthLink": {
    message: "헬스 체크",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside the health check notices",
  },
  "deploys.reservedPortWarning": {
    message:
      "서비스가 포트 {port}에서 수신 대기 중인 것 같습니다. 이 포트는 {link}의 예약 포트입니다. 예약 포트({ports})가 아닌 포트에서 수신 대기하도록 서비스를 설정하세요.",
    description:
      "Deploy page banner (w1/m659, Render's free-plan warning): the instance serves HTTP on a reserved port; {port} is that port, {link} the reservedPortWarningLink link to bex's pricing, {ports} the reserved ports",
  },
  "deploys.reservedPortWarningLink": {
    message: "무료 컴퓨팅 플랜",
    description: "The link text inside reservedPortWarning (w1/m659)",
  },
  "deploys.rollbackTitle": {
    message: "롤백 확인",
    description:
      "Rollback page (w1/m646): the block's title, Render's \"Confirm Rollback\"",
  },
  "deploys.rollbackLead": {
    message: "롤백하면 일부 구성 변경 사항이 되돌려집니다.",
    description:
      "Rollback page: the block's lead sentence, before the Learn more link",
  },
  "deploys.rollbackLearnMore": {
    message: "자세히 알아보기",
    description:
      "Rollback page: link to the rollbacks documentation after the lead sentence",
  },
  "deploys.rollbackLoading": {
    message: "구성 변경 사항을 불러오는 중",
    description:
      "Rollback page: accessible name of the spinner while the comparison loads",
  },
  "deploys.rollbackUnavailable": {
    message:
      "현재 라이브 배포의 구성을 불러올 수 없습니다. 이 배포로 롤백하면 예상치 못한 구성 변경이 발생할 수 있습니다.",
    description:
      "Rollback page: Render's sentence when the comparison failed or either deploy's configuration is not recorded",
  },
  "deploys.rollbackNoChanges": {
    message: "이 배포 이후 구성 변경 사항이 없습니다.",
    description:
      "Rollback page: nothing differs between the live deploy and this one",
  },
  "deploys.rollbackRowStartCommand": {
    message: "시작 명령",
    description: "Rollback page: row label for a changed start command",
  },
  "deploys.rollbackRowPreDeployCommand": {
    message: "사전 배포 명령",
    description: "Rollback page: row label for a changed pre-deploy command",
  },
  "deploys.rollbackRowDockerCommand": {
    message: "Docker 명령",
    description: "Rollback page: row label for a changed Docker command",
  },
  "deploys.rollbackRowHealthCheckPath": {
    message: "헬스 체크 경로",
    description: "Rollback page: row label for a changed health check path",
  },
  "deploys.rollbackRowInstances": {
    message: "인스턴스",
    description: "Rollback page: row label for a changed instance count",
  },
  "deploys.rollbackRowEnvVars": {
    message: "환경 변수",
    description:
      "Rollback page: row label for the changed environment variables",
  },
  "deploys.rollbackRowEnvGroup": {
    message: "환경 그룹",
    description: "Rollback page: row label for environment group changes",
  },
  "deploys.rollbackRowSecretFiles": {
    message: "시크릿 파일",
    description: "Rollback page: row label for changed secret files",
  },
  "deploys.rollbackRowPlan": {
    message: "요금제",
    description: "Rollback page: row label for the plan warning",
  },
  "deploys.rollbackNone": {
    message: "없음",
    description:
      "Rollback page: a command or path that is not set, on either side of a change",
  },
  "deploys.rollbackChange": {
    message: "구성 변경",
    description: "Rollback page: accessible name of one before/after change",
  },
  "deploys.rollbackRemoved": {
    message: "제거됨",
    description:
      "Rollback page: accessible name of a change's minus line (the live value)",
  },
  "deploys.rollbackAdded": {
    message: "추가됨",
    description:
      "Rollback page: accessible name of a change's plus line (the value after the rollback)",
  },
  "deploys.rollbackEnvKey": {
    message: "키",
    description:
      "Rollback page: environment variable table's key column header",
  },
  "deploys.rollbackEnvValue": {
    message: "값",
    description:
      "Rollback page: environment variable table's value column header; every value is masked",
  },
  "deploys.rollbackSecretFileAdded": {
    message:
      "시크릿 파일 {name}은(는) 이 배포 이후에 추가되었습니다. 롤백 시 이 파일은 무시됩니다.",
    description:
      "Rollback page: a secret file that did not exist at this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileDeleted": {
    message:
      "시크릿 파일 {name}은(는) 이 배포 이후에 삭제되었습니다. 롤백하면 파일이 복원됩니다.",
    description:
      "Rollback page: a secret file deleted since this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileChanged": {
    message:
      "시크릿 파일 {name}은(는) 이 배포 이후에 변경되었습니다. 롤백하면 원래 내용으로 되돌아갑니다.",
    description:
      "Rollback page: a secret file whose contents changed since this deploy; {name} is the file name",
  },
  "deploys.rollbackGroupUnlink": {
    message:
      "롤백하면 이 배포 이후 서비스에 추가된 환경 그룹 {name}의 연결이 해제됩니다.",
    description:
      "Rollback page: an environment group linked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupLink": {
    message:
      "롤백하면 이 배포 이후 서비스에서 제거된 환경 그룹 {name}이(가) 다시 연결됩니다.",
    description:
      "Rollback page: an environment group unlinked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupDeleted_other": {
    message:
      "이 배포에 연결되어 있던 환경 그룹 {n}개가 그 후 삭제되었습니다. 삭제된 그룹은 복원할 수 없습니다.",
    description:
      "Rollback page: several groups this deploy linked were deleted; {n} is the count",
  },
  "deploys.rollbackGroupCurrentValues": {
    message: "롤백 시 이 배포에 연결된 환경 그룹의 현재 키와 값이 사용됩니다.",
    description:
      "Rollback page: shown whenever this deploy linked any environment group",
  },
  "deploys.rollbackStaticGroupNotUse": {
    message:
      "롤백하면 이 빌드 이후 사이트에 추가된 환경 그룹 {name}은(는) 사용되지 않습니다.",
    description:
      "Rollback page, static site: an environment group linked since this build, which the rollback's files never used; {name} is the group name",
  },
  "deploys.rollbackStaticGroupUse": {
    message:
      "롤백하면 이 빌드 이후 사이트에서 제거된 환경 그룹 {name}이(가) 사용됩니다.",
    description:
      "Rollback page, static site: an environment group unlinked since this build, whose values the rollback's files hold; {name} is the group name",
  },
  "deploys.rollbackStaticGroupDeleted_other": {
    message:
      "이 빌드에서 사용한 환경 그룹 {n}개가 그 후 삭제되었습니다. 롤백 시 원래 값이 사용됩니다.",
    description:
      "Rollback page, static site: several groups this build used were deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupOriginalValues": {
    message: "롤백 시 이 빌드에서 사용한 환경 그룹의 원래 값이 사용됩니다.",
    description:
      "Rollback page, static site: shown whenever this build used any environment group",
  },
  "deploys.rollbackPlanWarning": {
    message:
      "현재 요금제의 CPU 및 메모리 할당량이 이 배포에 원래 사용된 요금제보다 적습니다. 롤백이 성공하려면 다른 요금제로 변경해야 할 수 있습니다.",
    description:
      "Rollback page: the saved plan is smaller than the one this deploy ran on",
  },
  "deploys.rollbackStaticNotice": {
    message: "{what}에 대한 변경 사항은 롤백되지 않습니다.",
    description:
      "Rollback page, static site: {what} is deploys.rollbackStaticNoticeWhat, in bold",
  },
  "deploys.rollbackStaticNoticeWhat": {
    message: "리디렉션, 리라이트, 헤더",
    description: "Rollback page, static site: what a rollback keeps current",
  },
  "deploys.rollbackAutoDeployTitle": {
    message: "자동 배포",
    description:
      "Rollback page: title of the warning that the rollback turns auto-deploy off",
  },
  "deploys.rollbackAutoDeployBody": {
    message: "의도치 않은 배포를 막기 위해 이 서비스에서 비활성화됩니다.",
    description:
      "Rollback page: the auto-deploy warning's text, after its title",
  },
  "deploys.rollbackConfirm": {
    message: "이 배포로 롤백",
    description: "Rollback page: the button that starts the rollback",
  },
  "deploys.rollbackCancel": {
    message: "취소",
    description:
      "Rollback page: the button that goes back to the deploy without rolling back",
  },
  "deploys.rollbackErrorTitle": {
    message: "오류:",
    description: "Rollback page: label before the reason a rollback failed",
  },
};

export default koDeploys;
