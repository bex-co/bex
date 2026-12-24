import type { TranslationEntry } from "@/i18n";

const ko: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "샌드박스",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "스냅샷",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "이미지",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "설정",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "자격 증명",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "자격 증명 브로커링",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "생성 중",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "실행 중",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "재개 중",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "일시 중지 중",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "일시 중지됨",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "오류",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "종료됨",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "시간 범위",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "최근 1시간",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "최근 24시간",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "최근 7일",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "최근 30일",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "전체 기간",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "이름, 샌드박스 ID 또는 상태로 검색",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "스냅샷 검색",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "이미지 검색",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "실시간 업데이트 일시 중지",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "실시간 업데이트 재개",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "열 표시 또는 숨기기",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "합계",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "오류",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message: "시간 범위 내에서 오류로 끝난 샌드박스의 비율입니다.",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "실행 중",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "시간 범위와 관계없이 지금 생성, 실행, 재개 또는 일시 중지 중인 샌드박스입니다. 이 샌드박스는 동시 실행 한도에 포함됩니다.",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "샌드박스 실행 기록을 불러오지 못했습니다",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message: "종료된 샌드박스 실행: 성공 {succeeded}건, 오류 {errored}건",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "성공",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "오류",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "샌드박스 {count}개 선택됨",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "일시 중지",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "샌드박스 {count}개 일시 중지",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "{name}을(를) 일시 중지하시겠습니까? 실행 중인 명령과 셸의 연결이 끊깁니다. 각 샌드박스의 파일은 유지되고 실행 중인 명령은 종료되며, 다음에 연결하면 샌드박스가 재개됩니다.",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "샌드박스 {count}개를 일시 중지하시겠습니까? 실행 중인 명령과 셸의 연결이 끊깁니다. 각 샌드박스의 파일은 유지되고 실행 중인 명령은 종료되며, 다음에 연결하면 샌드박스가 재개됩니다.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "샌드박스 {count}개의 일시 중지를 요청했습니다.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "샌드박스 {count}개를 일시 중지하지 못했습니다. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message: "샌드박스를 일시 중지하지 못했습니다. 잠시 후 다시 시도해 주세요.",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name} ({id})",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "종료",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "샌드박스 {count}개를 종료하시겠습니까?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message:
      "샌드박스 {count}개가 중지되며, 스냅샷에 저장되지 않은 내용은 모두 사라집니다.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "종료",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message: "샌드박스 {count}개를 종료하지 못했습니다. 다시 시도해 주세요.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "샌드박스 {count}개를 종료하는 중",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "샌드박스 일시 중지",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "샌드박스 종료",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "샌드박스 작업",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "샌드박스를 불러올 수 없습니다",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "샌드박스를 불러오지 못했습니다",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "일치하는 샌드박스가 없습니다",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "다른 검색어를 사용하거나 시간 범위를 넓혀 보세요.",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "필터 지우기",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "첫 샌드박스 만들기",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "CLI로 샌드박스를 실행하거나, TypeScript 및 Python SDK로 샌드박스를 프로그래밍 방식으로 만들도록 코드를 설정하세요.",
    description: "Empty state body of the Sandboxes page",
  },
  "sandboxGroupPages.starterCli": {
    message: "CLI",
    description: "Starter tab: the command line",
  },
  "sandboxGroupPages.starterSdk": {
    message: "SDK",
    description: "Starter tab: the SDKs",
  },
  "sandboxGroupPages.starterInstallCli": {
    message: "최신 CLI 설치 또는 업데이트",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "직접 다운로드",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "로그인하고 이 워크스페이스 사용",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "기본값으로 샌드박스 만들기",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "API 키 설정",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "코드를 실행할 터미널에서 이 명령을 실행하세요. SDK는 RENDER_API_KEY 환경 변수에서 키를 읽습니다. 자리 표시자를 bex API 키로 바꾸세요.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "프로젝트 설정 및 SDK 설치",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "Python 3.10 이상이 필요합니다. -U는 이전 SDK를 업그레이드합니다. 1.4.0 이하 버전은 샌드박스를 지원하지 않습니다.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message:
      "Node.js 18 이상이 필요합니다. @latest는 이미 설치된 이전 SDK도 업그레이드합니다.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "첫 샌드박스 초기화",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "로컬에서 코드 실행",
    description: "Starter step",
  },
  "sandboxGroupPages.starterTypeScript": {
    message: "TypeScript",
    description: "SDK language",
  },
  "sandboxGroupPages.starterPython": {
    message: "Python",
    description: "SDK language",
  },
  "sandboxGroupPages.colSandbox": {
    message: "샌드박스",
    description: "Column",
  },
  "sandboxGroupPages.colStatus": { message: "상태", description: "Column" },
  "sandboxGroupPages.colCreated": { message: "생성일", description: "Column" },
  "sandboxGroupPages.colDuration": {
    message: "소요 시간",
    description: "Column",
  },
  "sandboxGroupPages.colPlan": { message: "요금제", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "시작 원본",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "작업",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "이 페이지의 모든 샌드박스 선택",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "{name} 선택",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "기본 이미지",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "가져온 이미지",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "이전",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "다음",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message: "선택한 샌드박스가 중지되어 실행 중인 샌드박스로 전환했습니다.",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": { message: "복사됨", description: "Copy toast" },
  "sandboxGroupPages.copyError": {
    message: "복사하지 못했습니다",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "샌드박스 ID 복사",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "스냅샷 ID 복사",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": {
    message: "이벤트",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabSnapshots": {
    message: "스냅샷",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "세부 정보",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "로그",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "셸",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "연결하는 중…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "연결됨",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "셸이 종료되었습니다.",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "셸 연결이 끊어졌습니다.",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "셸을 시작할 수 없습니다.",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message: "셸을 시작할 수 없습니다. 잠시 후 다시 시도하세요.",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "새 셸 시작",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "이 샌드박스에 대한 액세스가 종료되었습니다.",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message: "샌드박스 실행이 멈췄습니다. 새 셸을 시작하면 다시 시작됩니다.",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message:
      "셸이 시간 제한에 도달했습니다. 계속 작업하려면 새 셸을 시작하세요.",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "액세스를 다시 확인할 수 없어 셸을 닫았습니다. 다시 시도하려면 새 셸을 시작하세요.",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellLimited": {
    message: "셸 액세스가 제한됨",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "보호된 환경",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message: "이 샌드박스에서 셸을 열 권한이 없습니다.",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "이 샌드박스는 일시 중지되었습니다",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "재개하고 셸 열기",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message:
      "이 플랫폼에서는 브라우저 셸이 활성화되어 있지 않습니다. 대신 SSH로 연결하세요.",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message: "샌드박스가 아직 재개되는 중입니다. 잠시 후 다시 시도하세요.",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message:
      "이 그룹은 실행 중인 샌드박스 한도 {limit}개에 도달했습니다. 하나를 중지한 다음 다시 시도하세요.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message:
      "이 그룹은 실행 중인 샌드박스 한도에 도달했습니다. 하나를 중지한 다음 다시 시도하세요.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "샌드박스가 종료되어 셸을 시작할 수 없습니다.",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message:
      "이 샌드박스에 사용할 수 있는 셸이 없습니다. 종료되었을 수 있습니다.",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "로그에서 보기",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "전체 명령",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "경로",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "전체 명령 복사",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "경로 복사",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "종료 코드",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "실행 ID",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "실행 ID 복사",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "더 보기",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "간략히 보기",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "표시할 로그가 없습니다",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "선택한 시간 범위에서 로그를 찾지 못했습니다.",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "로그를 불러오는 중…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "시간 범위",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "버전",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "샌드박스를 찾을 수 없음",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "{id}은(는) 이 그룹에서 볼 수 있는 샌드박스가 아닙니다.",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "이벤트를 불러오는 중",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message: "이벤트를 불러오지 못했습니다. 잠시 후 다시 시도하세요.",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "아직 이벤트가 없습니다.",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadEarlierEvents": {
    message: "이전 이벤트 불러오기",
    description: "Button: the next page of events",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "이전 이벤트를 불러오는 중",
    description: "Loading the next page of events",
  },
  "sandboxGroupPages.eventCreated": {
    message: "생성됨",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "준비됨",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "일시 중지 중",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "일시 중지됨",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "재개 중",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "종료됨",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "오류 발생",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "파일 전송 ({operation})",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "소스",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "API 키",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "스냅샷 ID",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "재개됨",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "실행",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "스냅샷",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "스냅샷 보기",
    description: "Link to a snapshot's drawer",
  },
  "sandboxGroupPages.sourceSdk": {
    message: "SDK",
    description: "Source: an SDK",
  },
  "sandboxGroupPages.sourceCli": {
    message: "CLI",
    description: "Source: the CLI",
  },
  "sandboxGroupPages.sourceApi": {
    message: "API",
    description: "Source: the API",
  },
  "sandboxGroupPages.sourceDashboard": {
    message: "대시보드",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "유휴 시간 제한",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "새 명령 또는 파일 전송",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "수동",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "샌드박스 그룹이 일시 중지됨",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "워크스페이스가 일시 중지됨",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "실행자",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "{source} 통해",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "설정된 유휴 시간 제한에 도달함 ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "설정된 유휴 시간 제한에 도달함",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "bex에서 일시 중지함",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} ({source} 통해)",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "{who}의 요청",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "{source}을(를) 통해 요청됨",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "세부 정보를 사용할 수 없음",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "기록된 원인 없음",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "불러오는 중",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "스냅샷을 불러오지 못했습니다",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.noSnapshotsRunning": {
    message:
      "이 샌드박스의 스냅샷이 아직 없습니다. CLI 또는 SDK로 스냅샷을 캡처하세요.",
    description: "Snapshots tab of a running sandbox",
  },
  "sandboxGroupPages.noSnapshotsEnded": {
    message: "이 샌드박스에서 생성된 스냅샷이 없습니다.",
    description: "Snapshots tab of an ended sandbox",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "샌드박스 ID",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "그룹",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "요금제",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan} (CPU {cpus}코어, 메모리 {memory}GB)",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "생성일",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "종료일",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "비용",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "소요 시간",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "시간 제한",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "유휴 시간 제한",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "꺼짐",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "네트워크",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "모두 허용",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "모두 거부",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "허용 목록",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "시작 원본",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "스냅샷으로 이동",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "이미지로 이동",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "트리거",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "사용자",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "오류",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message:
      "bex가 이 샌드박스에서 오류가 발생한 원인을 확인하지 못했습니다. 다시 시도하거나 샌드박스 ID와 함께 {support}하세요.",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "캡처 중",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "사용 가능",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "실패",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "내부 오류로 캡처가 중단되었습니다.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "이 캡처는 시간이 초과되었습니다.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message: "캡처가 끝나기 전에 원본 샌드박스가 종료되었습니다.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message: "캡처가 끝나기 전에 원본 샌드박스에서 오류가 발생했습니다.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message:
      "다시 시도하려면 새 스냅샷을 만드세요. 이 스냅샷에서는 새 샌드박스를 시작할 수 없습니다.",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "일치하는 스냅샷이 없습니다",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "첫 스냅샷 만들기",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "스냅샷을 캡처해 샌드박스의 파일을 저장하세요. 모든 설정을 다시 하지 않고도 같은 지점에서 새 샌드박스를 시작할 수 있습니다.",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message: "스냅샷을 만들려면 실행 중인 샌드박스가 필요합니다.",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "실행 중인 샌드박스의 스냅샷 만들기",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "스냅샷에서 샌드박스 만들기",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "코드 설정",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": { message: "스냅샷", description: "Column" },
  "sandboxGroupPages.colSourceSandbox": {
    message: "원본 샌드박스",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "크기",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "캡처 시각",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "만료",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "만료 안 됨",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "스냅샷을 찾을 수 없음",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message:
      "{id}은(는) 이 워크스페이스에서 볼 수 있는 스냅샷이 아닙니다. 삭제되었거나 만료되었을 수 있습니다.",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "유형",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "파일 시스템",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "런타임",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "리소스 제약",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "수명 주기",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "삭제할 때까지 보관",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "마지막 사용 후 {days}일이 지나면 만료",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "이 스냅샷에서 시작된 샌드박스가 없습니다.",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "이 스냅샷에서 샌드박스 시작",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "스냅샷 삭제",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "스냅샷을 삭제하시겠습니까?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "{name}이(가) 영구적으로 삭제됩니다. 새 샌드박스는 이 스냅샷에서 시작할 수 없습니다. 이미 이 스냅샷에서 시작된 샌드박스는 계속 실행됩니다.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "스냅샷을 삭제하지 못했습니다. 다시 시도하세요.",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "스냅샷 {name}을(를) 삭제했습니다",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "대기 중",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "가져오는 중",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "사용 가능",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "사용 불가",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "실패",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "최신",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message:
      "이 버전이 완료될 때까지 샌드박스는 사용 가능한 최신 버전에서 시작됩니다.",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "가져오기가 너무 오래 걸렸습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "여러 번 시도했지만 가져오기에 실패했습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message:
      "bex가 이미지를 내려받지 못했습니다. 레지스트리 자격 증명을 확인하세요.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message: "bex가 이미지를 찾지 못했습니다. 이미지 이름과 태그를 확인하세요.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "bex가 이미지를 내려받지 못했습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message:
      "이 이미지는 {platform}용입니다. 샌드박스는 linux/amd64만 지원합니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "이미지에 샌드박스 시작에 필요한 {what}이(가) 없습니다. slim 또는 Alpine 변형처럼 셸이 포함된 이미지를 사용하세요.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message: "bex가 이미지를 변환하지 못했습니다. 다시 가져와 보세요.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "bex가 이미지 레이어를 읽지 못했습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "가져오기를 시작하지 못했습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "가져오기가 완료되기 전에 중지되었습니다.",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "이미지를 불러오지 못했습니다",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "일치하는 이미지가 없습니다",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "첫 이미지 가져오기",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "레지스트리에서 이미지를 가져오면 샌드박스를 그 이미지에서 시작할 수 있습니다. CLI 또는 SDK로 이미지를 가져온 다음 그 이미지에서 샌드박스를 시작하세요.",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "이미지 가져오기 (linux/amd64)",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "이미지에서 샌드박스 만들기",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "이미지 가져오기",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "이미지", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "소스",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "사용 가능한 최신 버전",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "업데이트됨",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "이미지를 찾을 수 없음",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "이 그룹에는 {name} 이미지가 없습니다.",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "사용 가능한 최신 버전",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "소스",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "이미지",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "다이제스트",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "버전 ID",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "이 이미지에서 시작된 샌드박스가 없습니다.",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "일반",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "기본값으로 설정",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "이제 {name}이(가) 기본 샌드박스 그룹입니다",
    description: "Toast",
  },
  "sandboxGroupPages.nameHelp": {
    message: "샌드박스 그룹의 고유한 이름입니다.",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "이름 편집",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "필수",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "이름을 저장했습니다",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.limitHelp": {
    message: "이 그룹에서 동시에 실행할 수 있는 샌드박스의 최대 개수입니다.",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "사용자 지정 이미지",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "브로커 자격 증명",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "활성 {active}개, 일시 중지 {suspended}개",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "활성 {active}개",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "사용 가능 {n}개",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "이미지 {n}개",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "자격 증명 {n}개",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "샌드박스 그룹 삭제",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message: "이 그룹을 샌드박스, 스냅샷, 이미지, 자격 증명과 함께 삭제합니다.",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message:
      "워크스페이스의 기본 그룹은 삭제할 수 없습니다. 먼저 다른 그룹을 기본값으로 설정하세요.",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "샌드박스 그룹을 삭제하시겠습니까?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message:
      "샌드박스 그룹 {name}이(가) 실행 기록, 로그, 설정과 함께 영구적으로 삭제됩니다:",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message:
      "SDK, CLI 또는 API로 이 그룹을 사용하는 모든 항목이 작동을 멈춥니다.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "샌드박스 그룹 {name}을(를) 삭제했습니다",
    description: "Toast",
  },
  "sandboxGroupPages.linkLoadError": {
    message: "링크를 열지 못했습니다. 잠시 후 다시 시도하세요.",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "샌드박스 그룹으로 이동",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "이미지 작업",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "버전 작업",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "최신 버전에서 샌드박스 만들기",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "이 버전에서 샌드박스 만들기",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "이 버전에서 샌드박스 만들기",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "이 이미지에서 샌드박스 만들기",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "이 버전에서 샌드박스 만들기",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "이 이미지에서 샌드박스 만들기",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "코드 설정",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message: "이 버전에서 샌드박스를 시작하는 시작 코드입니다.",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message: "이 이미지에서 샌드박스를 시작하는 시작 코드입니다.",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "{name}(으)로 돌아가기",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "다이제스트 복사",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "시작일",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "완료일",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "내부 오류로 이 가져오기가 중지되었습니다.",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "이 가져오기가 실패했습니다.",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default ko;
