import type { TranslationEntry } from "@/i18n";

const pt: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "Sandboxes",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "Snapshots",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "Imagens",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "Configurações",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "Credenciais",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "Intermediação de credenciais",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "Criando",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "Em execução",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "Retomando",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "Suspendendo",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "Suspenso",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "Com erro",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "Encerrado",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "Intervalo de tempo",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "Última hora",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "Últimas 24 horas",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "Últimos 7 dias",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "Últimos 30 dias",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "Todo o período",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "Pesquisar por nome, ID do sandbox ou status",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "Pesquisar snapshots",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "Pesquisar imagens",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "Pausar atualizações ao vivo",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "Retomar atualizações ao vivo",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "Mostrar ou ocultar colunas",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "Total",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "Com erro",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message:
      "Proporção de sandboxes no intervalo de tempo que terminaram com erro.",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "Em execução",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "Sendo criados, em execução, sendo retomados ou sendo suspensos agora, qualquer que seja o intervalo de tempo. Eles contam para o limite de concorrência.",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "Não foi possível carregar as execuções de sandboxes",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message:
      "Execuções de sandboxes encerradas: {succeeded} bem-sucedidas, {errored} com erro",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "Bem-sucedidas",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "Com erro",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_one": {
    message: "{count} sandbox selecionado",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_many": {
    message: "{count} de sandboxes selecionados",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "{count} sandboxes selecionados",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "Suspender",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_one": {
    message: "Suspender {count} sandbox",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_many": {
    message: "Suspender {count} de sandboxes",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "Suspender {count} sandboxes",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "Suspender {name}? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_one": {
    message:
      "Suspender {count} sandbox? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_many": {
    message:
      "Suspender {count} de sandboxes? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "Suspender {count} sandboxes? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_one": {
    message: "Suspensão solicitada para {count} sandbox.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_many": {
    message: "Suspensão solicitada para {count} de sandboxes.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "Suspensão solicitada para {count} sandboxes.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_one": {
    message: "Não foi possível suspender {count} sandbox. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_many": {
    message: "Não foi possível suspender {count} de sandboxes. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "Não foi possível suspender {count} sandboxes. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message:
      "Não foi possível suspender o sandbox. Tente novamente em instantes.",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name} ({id})",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "Encerrar",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_one": {
    message: "Encerrar {count} sandbox?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_many": {
    message: "Encerrar {count} de sandboxes?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "Encerrar {count} sandboxes?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_one": {
    message:
      "{count} sandbox para, e tudo o que estiver nele e não estiver em um snapshot será perdido.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_many": {
    message:
      "Os {count} de sandboxes param, e tudo o que estiver neles e não estiver em um snapshot será perdido.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message:
      "Os {count} sandboxes param, e tudo o que estiver neles e não estiver em um snapshot será perdido.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "Encerrar",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_one": {
    message: "Não foi possível encerrar {count} sandbox. Tente novamente.",
    description: "Toast: a terminate failed",
  },
  "sandboxGroupPages.terminateFailed_many": {
    message: "Não foi possível encerrar {count} de sandboxes. Tente novamente.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message: "Não foi possível encerrar {count} sandboxes. Tente novamente.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_one": {
    message: "Encerrando {count} sandbox",
    description: "Toast: a terminate was accepted",
  },
  "sandboxGroupPages.terminateStarted_many": {
    message: "Encerrando {count} de sandboxes",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "Encerrando {count} sandboxes",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "Suspender sandbox",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "Encerrar sandbox",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "Ações do sandbox",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "Não foi possível carregar o sandbox",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "Não foi possível carregar os sandboxes",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "Nenhum sandbox correspondente",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "Tente outra pesquisa ou amplie o intervalo de tempo.",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "Limpar filtros",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "Crie seu primeiro sandbox",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "Inicie um sandbox pela CLI ou configure seu código para criar sandboxes de forma programática com os SDKs de TypeScript e Python.",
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
    message: "Instale ou atualize para a CLI mais recente",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "Download direto",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "Faça login e use este workspace",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "Crie um sandbox com as configurações padrão",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "Defina sua chave de API",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "Execute isto no terminal em que você vai executar seu código. O SDK lê sua chave da variável de ambiente RENDER_API_KEY. Substitua o valor de exemplo por uma chave de API do bex.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "Configure um projeto e instale o SDK",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "Requer Python 3.10 ou posterior. -U atualiza um SDK mais antigo; a versão 1.4.0 e anteriores não têm suporte a sandboxes.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message:
      "Requer Node.js 18 ou posterior. @latest também atualiza um SDK mais antigo que já esteja instalado.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "Inicialize seu primeiro sandbox",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "Execute seu código localmente",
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
  "sandboxGroupPages.colSandbox": { message: "Sandbox", description: "Column" },
  "sandboxGroupPages.colStatus": { message: "Status", description: "Column" },
  "sandboxGroupPages.colCreated": { message: "Criado", description: "Column" },
  "sandboxGroupPages.colDuration": {
    message: "Duração",
    description: "Column",
  },
  "sandboxGroupPages.colPlan": { message: "Plano", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "Iniciado a partir de",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "Ações",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "Selecionar todos os sandboxes desta página",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "Selecionar {name}",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "Imagem base",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "Imagem importada",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "Anterior",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "Próxima",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message:
      "O sandbox selecionado parou. Mudamos para um que está em execução.",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": { message: "Copiado", description: "Copy toast" },
  "sandboxGroupPages.copyError": {
    message: "Não foi possível copiar",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "Copiar ID do sandbox",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "Copiar ID do snapshot",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": {
    message: "Eventos",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabSnapshots": {
    message: "Snapshots",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "Detalhes",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "Logs",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "Shell",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "Conectando…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "Conectado",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "O shell foi encerrado.",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "O shell foi desconectado.",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "Não foi possível iniciar o shell.",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message: "Não foi possível iniciar o shell. Tente novamente em instantes.",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "Iniciar um novo shell",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "Seu acesso a este sandbox terminou.",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message:
      "O sandbox parou de executar. Inicie um novo shell para retomá-lo.",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message:
      "O shell atingiu o limite de tempo. Inicie um novo shell para continuar trabalhando.",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "Não foi possível verificar seu acesso novamente, então o shell foi fechado. Inicie um novo shell para tentar de novo.",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellLimited": {
    message: "O acesso ao shell é limitado",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "Ambiente protegido",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message: "Você não tem permissão para abrir um shell neste sandbox.",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "Este sandbox está suspenso",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "Retomar e abrir o shell",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message:
      "O shell no navegador não está ativado nesta plataforma. Conecte-se por SSH.",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message:
      "O sandbox ainda está sendo retomado. Tente novamente em instantes.",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message:
      "Este grupo atingiu o limite de {limit} sandboxes em execução. Pare um e tente novamente.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message:
      "Este grupo atingiu o limite de sandboxes em execução. Pare um e tente novamente.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "O sandbox foi encerrado, então não é possível iniciar um shell.",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message:
      "Não há um shell disponível para este sandbox. Ele pode ter sido encerrado.",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "Ver nos logs",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "Comando completo",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "Caminho",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "Copiar comando completo",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "Copiar caminho",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "Código de saída",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "ID da execução",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "Copiar ID da execução",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "Mostrar mais",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "Mostrar menos",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "Nenhum log para mostrar",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "Nenhum log foi encontrado no intervalo de tempo selecionado.",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "Carregando logs…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "Intervalo de tempo",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "Versões",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "Sandbox não encontrado",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "{id} não é um sandbox que você pode ver neste grupo.",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "Carregando eventos",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message:
      "Não foi possível carregar os eventos. Tente novamente em instantes.",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "Nenhum evento ainda.",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadEarlierEvents": {
    message: "Carregar eventos anteriores",
    description: "Button: the next page of events",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "Carregando eventos anteriores",
    description: "Loading the next page of events",
  },
  "sandboxGroupPages.eventCreated": {
    message: "Criado",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "Pronto",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "Suspendendo",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "Suspenso",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "Retomando",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "Encerrado",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "Com erro",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "Transferência de arquivo ({operation})",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "Origem",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "Chave de API",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "ID do snapshot",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "Retomado",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "Executou",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "Snapshot",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "Ver snapshot",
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
    message: "Painel",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "Tempo limite de inatividade",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "Novo comando ou transferência de arquivo",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "Manual",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "Grupo de sandboxes suspenso",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "Espaço de trabalho suspenso",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "Por",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "via {source}",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "Tempo limite de inatividade configurado atingido ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "Tempo limite de inatividade configurado atingido",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "Suspenso pelo bex",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} via {source}",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "Solicitado por {who}",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "Solicitado via {source}",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "Detalhes indisponíveis",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "Nenhuma causa registrada",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "Carregando",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "Não foi possível carregar os snapshots",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.noSnapshotsRunning": {
    message:
      "Este sandbox ainda não tem snapshots. Capture um com a CLI ou um SDK.",
    description: "Snapshots tab of a running sandbox",
  },
  "sandboxGroupPages.noSnapshotsEnded": {
    message: "Nenhum snapshot foi feito deste sandbox.",
    description: "Snapshots tab of an ended sandbox",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "ID do sandbox",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "Grupo",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "Plano",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan} ({cpus} CPU, {memory} GB de memória)",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "Criado",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "Encerrado",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "Custo",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "Duração",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "Tempo limite",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "Tempo limite de inatividade",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "Desativado",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "Rede",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "Permitir tudo",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "Negar tudo",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "Lista de permissões",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "Iniciado a partir de",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "Ir para o snapshot",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "Ir para a imagem",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "Gatilho",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "Usuário",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "Erro",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message:
      "O bex não conseguiu identificar por que este sandbox apresentou erro. Tente novamente ou {support} informando o ID do sandbox.",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "Capturando",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "Disponível",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "Falhou",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "Um erro interno interrompeu a captura.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "Esta captura atingiu o tempo limite.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message: "O sandbox de origem foi encerrado antes de a captura terminar.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message: "O sandbox de origem apresentou erro antes de a captura terminar.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message:
      "Crie um novo snapshot para tentar novamente. Novos sandboxes não podem ser iniciados a partir dele.",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "Nenhum snapshot correspondente",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "Crie seu primeiro snapshot",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "Capture um snapshot para salvar os arquivos de um sandbox. Inicie novos sandboxes a partir do mesmo ponto sem configurar tudo de novo.",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message: "Você precisa de um sandbox em execução para criar um snapshot.",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "Faça um snapshot de um sandbox em execução",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "Crie sandboxes a partir do snapshot",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "Configure seu código",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": {
    message: "Snapshot",
    description: "Column",
  },
  "sandboxGroupPages.colSourceSandbox": {
    message: "Sandbox de origem",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "Tamanho",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "Capturado",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "Expira",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "Nunca",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "Snapshot não encontrado",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message:
      "{id} não é um snapshot que você pode ver neste workspace. Ele pode ter sido excluído ou ter expirado.",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "Tipo",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "Sistema de arquivos",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "Runtime",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "Restrição de recursos",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "Ciclo de vida",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "Mantido até ser excluído",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "Expira {days} dias após o último uso",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "Nenhum sandbox foi iniciado a partir deste snapshot.",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "Inicie um sandbox a partir deste snapshot",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "Excluir snapshot",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "Excluir snapshot?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "Isso exclui {name} permanentemente. Novos sandboxes não poderão ser iniciados a partir dele. Os sandboxes já iniciados a partir dele continuam em execução.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "Não foi possível excluir o snapshot. Tente novamente.",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "Snapshot {name} excluído",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "Na fila",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "Importando",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "Disponível",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "Indisponível",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "Falhou",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "Mais recente",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message:
      "Os sandboxes são iniciados a partir da versão disponível mais recente até que esta termine.",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "A importação demorou demais.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "A importação falhou após várias tentativas.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message:
      "O bex não conseguiu baixar a imagem. Verifique as credenciais do registro.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message:
      "O bex não encontrou a imagem. Verifique o nome e a tag da imagem.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "O bex não conseguiu baixar a imagem.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message:
      "A imagem é para {platform}. Os sandboxes só são compatíveis com linux/amd64.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "Falta {what} na imagem, e os sandboxes precisam disso para iniciar. Use uma imagem com shell, como uma variante slim ou Alpine.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message:
      "O bex não conseguiu converter a imagem. Tente importá-la novamente.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "O bex não conseguiu ler as camadas da imagem.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "Não foi possível iniciar a importação.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "A importação parou antes de terminar.",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "Não foi possível carregar as imagens",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "Nenhuma imagem correspondente",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "Importe sua primeira imagem",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "Importe uma imagem de um registro para que os sandboxes possam ser iniciados a partir dela. Importe uma com a CLI ou o SDK e depois inicie sandboxes a partir dela.",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "Importe uma imagem (linux/amd64)",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "Crie sandboxes a partir da imagem",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "Importe imagens",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "Imagem", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "Origem",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "Mais recente disponível",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "Atualizada",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "Imagem não encontrada",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "Este grupo não tem nenhuma imagem chamada {name}.",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "Versão disponível mais recente",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "Origem",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "Imagem",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "Digest",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "ID da versão",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "Nenhum sandbox foi iniciado a partir desta imagem.",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "Geral",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "Tornar padrão",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "{name} agora é o grupo de sandbox padrão",
    description: "Toast",
  },
  "sandboxGroupPages.nameHelp": {
    message: "Um nome exclusivo para o seu grupo de sandbox.",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "Editar nome",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "Obrigatório",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "Nome salvo",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.limitHelp": {
    message:
      "O número máximo de sandboxes que podem ser executados ao mesmo tempo neste grupo.",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "Imagens personalizadas",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "Credenciais intermediadas",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "{active} ativos, {suspended} suspensos",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "{active} ativos",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "{n} disponíveis",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "{n} imagem(ns)",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "{n} credencial(is)",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "Excluir grupo de sandbox",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message:
      "Exclua este grupo, com seus sandboxes, snapshots, imagens e credenciais.",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message:
      "O grupo padrão do workspace não pode ser excluído. Primeiro, torne outro grupo o padrão.",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "Excluir grupo de sandbox?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message:
      "Este grupo de sandbox, {name}, será excluído permanentemente, junto com o histórico de execuções, os logs e as configurações:",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message:
      "Tudo o que usa este grupo via SDK, CLI ou API vai parar de funcionar.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "Grupo de sandbox {name} excluído",
    description: "Toast",
  },
  "sandboxGroupPages.linkLoadError": {
    message: "Não foi possível abrir o link. Tente novamente em instantes.",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "Ir para os grupos de sandbox",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "Ações da imagem",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "Ações da versão",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "Criar sandbox a partir da versão mais recente",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "Criar sandbox a partir desta versão",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "Criar sandboxes a partir desta versão",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "Criar sandboxes a partir desta imagem",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "Crie um sandbox a partir desta versão",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "Crie um sandbox a partir desta imagem",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "Configure seu código",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message:
      "Aqui está um código inicial para iniciar um sandbox a partir desta versão.",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message:
      "Aqui está um código inicial para iniciar um sandbox a partir desta imagem.",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "Voltar para {name}",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "Copiar digest",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "Iniciado",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "Concluído",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "Um erro interno interrompeu esta importação.",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "Esta importação falhou.",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default pt;
