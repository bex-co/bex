import type { TranslationEntry } from "@/i18n";

const ptLogs: Record<string, TranslationEntry> = {
  "logs.rangeLabel": {
    message: "Intervalo do histórico de logs",
    description: "Accessible label for the relative log-history range controls",
  },
  "logs.rangeLiveTail": {
    message: "Ao vivo",
    description:
      "Log explorers (w3/m537): the first entry of the time range picker, Render's Live tail; picking it streams new lines, and every other range is a snapshot",
  },
  "logs.retentionWindow_one": {
    message: "Os logs são mantidos por {count} dia no plano {plan}.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_many": {
    message: "Os logs são mantidos por {count} de dias no plano {plan}.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_other": {
    message: "Os logs são mantidos por {count} dias no plano {plan}.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionUpgrade_one": {
    message: "Faça upgrade para {plan} para manter {count} dia.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_many": {
    message: "Faça upgrade para {plan} para manter {count} de dias.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_other": {
    message: "Faça upgrade para {plan} para manter {count} dias.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.typeLabel": {
    message: "Tipo de log",
    description: "Accessible label for the log-type filter dropdown",
  },
  "logs.typeAll": {
    message: "Todos os logs",
    description: "Log-type filter option: no type filter",
  },
  "logs.typeApplication": {
    message: "Logs da aplicação",
    description: "Log-type filter option: application (app) logs",
  },
  "logs.typeRequest": {
    message: "Logs de requisições",
    description:
      "Log-type filter option: request logs (Traefik access lines, from the durable store)",
  },
  "logs.typeRequestPlanRequired": {
    message: "Requer o plano Pro ou superior.",
    description:
      "Tooltip on the disabled Request logs option of a web service's Log type dropdown on a plan without request logs (Hobby), Render's words (w3/122); followed by the logs.typeRequestUpgrade link",
  },
  "logs.typeRequestUpgrade": {
    message: "Faça upgrade do plano",
    description:
      "Link after logs.typeRequestPlanRequired in the disabled Request logs option's tooltip; opens the plan page (Render's words, w3/122)",
  },
  "logs.levelLabel": {
    message: "Nível",
    description: "Accessible label for the log-level filter dropdown",
  },
  "logs.levelAll": {
    message: "Todos os níveis",
    description: "Level filter option: no level filter",
  },
  "logs.methodLabel": {
    message: "Método",
    description: "Accessible label for the HTTP-method filter dropdown",
  },
  "logs.methodAll": {
    message: "Todos os métodos",
    description: "Method filter option: no method filter",
  },
  "logs.statusCodeLabel": {
    message: "Código de status",
    description: "Accessible label for the HTTP-status filter dropdown",
  },
  "logs.statusCodeAll": {
    message: "Todos os status",
    description: "Status-code filter option: no status filter",
  },
  "logs.instanceLabel": {
    message: "Instância",
    description: "Accessible label for the instance (replica) filter dropdown",
  },
  "logs.instanceAll": {
    message: "Todas as instâncias",
    description: "Instance filter option: no instance filter",
  },
  "logs.filterByInstance": {
    message: "Filtrar logs pela instância {instance}",
    description:
      "Accessible label for the clickable instance slug on an application log line",
  },
  "logs.pathLabel": {
    message: "Caminho da requisição",
    description: "Accessible label for the request-path filter input",
  },
  "logs.filtersButton": {
    message: "Filtros",
    description:
      "Trigger for the structured-filters popover (level/method/status/instance/path)",
  },
  "logs.chipRemove": {
    message: "Remover filtro {label}",
    description:
      "Accessible label for an active-filter chip's clear button; {label} is the filter's field name",
  },
  "logs.addFilter": {
    message: "Adicionar um filtro",
    description:
      "Search box menu (w4/m887): Render's heading over the fields a search can filter on (level:, status_code:, ...)",
  },
  "logs.commonFilterValues": {
    message: "Valores de filtro comuns",
    description:
      "Search box (w4/m887): Render's heading over the values a filter chip being edited can take",
  },
  "logs.syntaxTips": {
    message: "Dicas de sintaxe",
    description:
      "Search box menu (w4/m887): Render's link to the logging docs on wildcards and regular expressions",
  },
  "logs.enterToAddFilter": {
    message: "Pressione {key} para adicionar como filtro",
    description:
      "Search box menu (w4/m887): hint on the highlighted field; {key} is the Enter key drawn as a key cap",
  },
  "logs.enterToSearch": {
    message: "Pressione {key} para pesquisar",
    description:
      "Search box (w4/m887): hint on a filter chip's highlighted value; {key} is the Enter key drawn as a key cap",
  },
  "logs.arrowsToNavigate": {
    message: "Pressione {key} para navegar pelas opções",
    description:
      "Search box menus (w4/m887): footer hint; {key} is the up and down arrow keys drawn as key caps",
  },
  "logs.filterValueLabel": {
    message: "Valor do filtro {label}",
    description:
      "Search box (w4/m887): accessible name of the value field inside a filter chip; {label} is the field's name, such as level or status_code",
  },
  "logs.pathPlaceholder": {
    message: "Filtrar por caminho",
    description: "Placeholder for the request-path filter input",
  },
  "logs.hostLabel": {
    message: "Host da requisição",
    description:
      "Accessible label for the request-host filter input and its chip (Render's host log filter, w4/538)",
  },
  "logs.hostPlaceholder": {
    message: "Filtrar por host",
    description: "Placeholder for the request-host filter input",
  },
  "logs.liveUnsupported": {
    message:
      "O acompanhamento ao vivo não está disponível — método, status, caminho e host filtram logs de requisições, então os logs do app não podem ser acompanhados com eles.",
    description:
      "Note when the chosen log type cannot carry an active filter, so live tail is off (a request filter on app logs)",
  },
  "logs.storeRequiredTitle": {
    message: "Os logs de requisições precisam do armazenamento de logs",
    description:
      "Empty-state title when a request/structured-filter query hits a deployment with no durable store (503)",
  },
  "logs.storeRequiredBody": {
    message:
      "Os logs de requisições e os filtros de nível/status/método/caminho leem do armazenamento de logs durável, que não está configurado aqui. Eles ficam disponíveis onde o armazenamento estiver conectado.",
    description: "Empty-state body for the store-unavailable (503) state",
  },
  "logs.requestPlanTitle": {
    message: "Os logs de requisições HTTP exigem o plano Pro",
    description:
      "Notice title in place of Request logs on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "logs.requestPlanBody": {
    message:
      "Os logs de requisições estão disponíveis no plano Pro e superiores. Este workspace está no plano Hobby, então mostra apenas logs da aplicação e de build.",
    description:
      "Notice body in place of Request logs on a Hobby workspace (w8/m138)",
  },
  "logs.searchPlaceholder": {
    message: "Pesquisar logs",
    description: "Placeholder for the log search box (text filter)",
  },
  "logs.linesLabel": {
    message: "Linhas de log",
    description:
      "Accessible name of the scrollable log list, which takes keyboard focus so arrow keys and Page Up/Down scroll it",
  },
  "logs.linesKeysHint": {
    message:
      "Use as setas e Page Up/Page Down para rolar, Tab para passar entre as linhas, Enter para mostrar só a instância dessa linha e Shift+F10 para abrir o menu dela.",
    description:
      "Log list: screen-reader description of the focused log list's keys (w4/m887) - the arrow and Page keys scroll it as Render's do, Tab moves between the lines in view, Enter shows only the focused line's instance, Shift+F10 opens its menu",
  },
  "logs.linesKeysShort": {
    message:
      "↑↓ PgUp PgDn rolar · Tab: próxima linha · Enter: só esta instância · Shift+F10: menu",
    description:
      "Log list: the keys of the focused log list, shown in its corner while it has keyboard focus (w4/m887) - the arrow and Page keys scroll, Tab moves to the next line, Enter shows only that line's instance, Shift+F10 opens the line's menu",
  },
  "logs.returnToBottom": {
    message: "Voltar ao fim",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Bottom button, shown while the reader is scrolled away from the newest line (ascending order)",
  },
  "logs.returnToTop": {
    message: "Voltar ao topo",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Top button, shown while the reader is scrolled away from the newest line (descending order)",
  },
  "logs.newLogs": {
    message: "Logs novos",
    description:
      "Log list (w3/m528): Render's held-lines button while a live tail holds fewer than 10 new lines back from a reader scrolled away",
  },
  "logs.newLogsCount_one": {
    message: "{count}+ log novo",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_many": {
    message: "{count}+ de logs novos",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_other": {
    message: "{count}+ logs novos",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsInLiveTail": {
    message: "Há logs novos ao vivo",
    description:
      "Log list (w3/m528): Render's button on a preset range when a new line arrived; clicking it picks Live tail (w3/m537)",
  },
  "logs.switchToLiveTail": {
    message: "Mudar para Ao vivo",
    description:
      "Log list (w3/m528): tooltip of the New logs in Live Tail button",
  },
  "logs.dismiss": {
    message: "Dispensar",
    description:
      "Log list (w3/m528): accessible name of the x that hides the New logs in Live Tail button",
  },
  "logs.lineMenu": {
    message: "Opções da linha",
    description:
      "Log list (w3/m528): accessible name and tooltip of the row menu button (...) on a hovered log line",
  },
  "logs.copyLogLine": {
    message: "Copiar linha de log",
    description:
      "Log row menu (w3/m528): copies the line without its time, as Render's Copy log line",
  },
  "logs.lineCopied": {
    message: "Copiado!",
    description:
      "Log row menu (w3/m528): toast after Copy log line, Render's 'Copied!'",
  },
  "logs.lineCopyFailed": {
    message: "Não foi possível copiar a linha de log",
    description:
      "Log row menu (w3/m528): toast when the clipboard refused the copied line",
  },
  "logs.viewInContext": {
    message: "Ver no contexto",
    description:
      "Log row menu (w3/m528): opens a new tab on the same explorer, unfiltered, 10 minutes either side of the line",
  },
  "logs.sshIntoInstance": {
    message: "Acessar a instância por SSH",
    description:
      "Log row menu (w3/m528): opens the service's Shell on the line's instance in a new tab",
  },
  "logs.sshInstanceNotRunning": {
    message:
      "Você só pode acessar por SSH instâncias em execução. Esta não está disponível.",
    description:
      "Log row menu (w3/m528): Render's tooltip on a disabled SSH into instance item, for an instance that is no longer running",
  },
  "logs.linesKeysHintMenu": {
    message:
      "Use as setas e Page Up/Page Down para rolar, Tab para passar entre as linhas e Shift+F10 para abrir o menu de uma linha.",
    description:
      "Log list without an instance filter: screen-reader description of its keys (w4/m887) - the arrow and Page keys scroll, Tab moves between lines, Shift+F10 opens the line's menu",
  },
  "logs.linesKeysShortMenu": {
    message: "↑↓ PgUp PgDn rolar · Tab: próxima linha · Shift+F10: menu",
    description:
      "Log list without an instance filter: its keys, shown in its corner while it has keyboard focus (w4/m887)",
  },
  "logs.themeSettings": {
    message: "Configurações de tema",
    description:
      "Log explorer Options menu (w3/m528): Render's last item, a link to the Appearance section of account Settings",
  },
  "logs.endOfLog": {
    message: "Fim do log",
    description:
      "Closing line after the last row of a log that will not grow (a finished deploy's), so a short log reads as complete",
  },
  "logs.loading": {
    message: "Carregando logs…",
    description: "Shown while the first historical page is loading",
  },
  "logs.loadingOlder": {
    message: "Carregando logs mais antigos…",
    description:
      "Shown at the top of the pane while a page-back request is in flight",
  },
  "logs.loadOlder": {
    message: "Carregar mais antigos",
    description:
      "Button in the truncation notice that fetches the next older page — the keyboard/underfilled-pane path to what scrolling to the top does",
  },
  "logs.truncatedNotice": {
    message:
      "Apenas parte deste intervalo de tempo foi carregada. Carregue os mais antigos para continuar.",
    description:
      "Banner when hasMore is true: more of the selected range remains unloaded, however many older pages are already shown, so it names no line count (w4/280)",
  },
  "logs.partialSearchNotice": {
    message:
      "Até agora só a parte mais recente deste intervalo foi pesquisada — carregue os mais antigos para continuar pesquisando.",
    description:
      "Banner when a time-boxed search returned less than a page but hasMore is true: the older part of the range is unsearched, not empty (w4/m140)",
  },
  "logs.streaming": {
    message: "Ao vivo — recebendo novas linhas",
    description: "Status under the log list when the SSE tail is connected",
  },
  "logs.disconnected": {
    message: "Acompanhamento ao vivo desconectado — reconectando…",
    description: "Banner when the SSE stream drops",
  },
  "logs.emptyTitle": {
    message: "Nenhum log neste intervalo de tempo",
    description:
      "Empty-state title when the selected (always-bounded) history range holds no lines. Never claims the service has never logged — the range can't establish that (w6/m111)",
  },
  "logs.emptyBody": {
    message: "Nenhuma linha de log neste intervalo de tempo.",
    description:
      "Empty-state body with no filters applied — honest about the bounded window, not the service's whole history (w6/m111)",
  },
  "logs.emptyFilteredBody": {
    message: "Nenhum log corresponde a estes filtros.",
    description:
      "Empty-state body when a type/text/structured filter yields nothing",
  },
  "logs.emptyFilteredTitle": {
    message: "Nenhum log correspondente",
    description:
      "Empty-state title when a type/text/structured filter yields nothing",
  },
  "logs.errorTitle": {
    message: "Algo deu errado ao carregar seus logs",
    description:
      "Log explorer: title when a log read fails, whatever the reason, Render's (w4/821)",
  },
  "logs.errorBody": {
    message: "Atualize a página para tentar novamente.",
    description:
      "Log explorer: body under logs.errorTitle when the read has no reason to show (a transport failure, an internal error)",
  },
  "logs.errorTimeout": {
    message: "Sua pesquisa expirou. Tente restringir o intervalo de tempo.",
    description:
      "Log explorer: body under logs.errorTitle when the search ran out of the server's time budget (QUERY_TIMEOUT), Render's (w4/821)",
  },
  "logs.errorUnavailable": {
    message:
      "Os logs estão temporariamente indisponíveis. Tente novamente em alguns minutos.",
    description:
      "Log explorer: body under logs.errorTitle when the log source is unavailable (a 502 to 504, or no log source), Render's (w4/821)",
  },
  "logs.errorNotFound": {
    message: "Este recurso não existe mais, então não há logs para mostrar.",
    description:
      "Log explorer: body under logs.errorTitle when the resource is gone (NOT_FOUND), Render's (w4/821)",
  },
  "logs.errorForbidden": {
    message: "Você não tem permissão para ver estes logs.",
    description:
      "Log explorer: body under logs.errorTitle when the caller may not read the logs (FORBIDDEN), Render's (w4/821)",
  },
  "logs.errorRateLimited": {
    message:
      "Muitas solicitações de logs. Aguarde um momento e tente novamente.",
    description:
      "Log explorer: body under logs.errorTitle when the read was rate limited (a 429), Render's (w4/821)",
  },
  "logs.filtersDone": {
    message: "Concluído",
    description: "Logs tab: button closing the Filters panel",
  },
  "logs.emptyBodyRange": {
    message:
      "Tente um intervalo maior ou mude para Ao vivo para acompanhar as novas linhas.",
    description:
      "Logs tab: body when the chosen range holds no lines, under logs.emptyTitle \u2014 what to try next",
  },
  "logs.newestTitle": {
    message: "Nenhum log para mostrar",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state on a preset range with no lines and no search, while the newest line in the explorer's scope is read or once it is found",
  },
  "logs.newestBody": {
    message:
      "Tente ampliar o intervalo de tempo ou confirme que o serviço está em execução e emitindo logs.",
    description:
      "Log explorers (w4/m884, Render's words): first line of the body under logs.newestTitle",
  },
  "logs.newestCaptured": {
    message: "Os logs mais recentes foram capturados {ago}.",
    description:
      'Log explorers (w4/m884, Render\'s words): second line of the body under logs.newestTitle; ago is how long ago the newest line was captured, already worded with its direction ("3 hours ago", "vor 3 Stunden")',
  },
  "logs.newestCapturedJustNow": {
    message: "Os logs mais recentes foram capturados há menos de um minuto.",
    description:
      "Log explorers (w4/m884, Render's words): logs.newestCaptured when the newest line is under a minute old",
  },
  "logs.newestJump": {
    message: "Ir para os logs mais recentes",
    description:
      "Log explorers (w4/m884, Render's words): button under logs.newestTitle that switches to the shortest time range showing the newest line, keeping every filter",
  },
  "logs.retentionEmptyTitle_one": {
    message: "Nenhum log no último {count} dia",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_many": {
    message: "Nenhum log nos últimos {count} dias",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_other": {
    message: "Nenhum log nos últimos {count} dias",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyBody_one": {
    message: "Seu workspace mantém os logs por {count} dia.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_many": {
    message: "Seu workspace mantém os logs por {count} dias.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_other": {
    message: "Seu workspace mantém os logs por {count} dias.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyUpgrade": {
    message: "Se você precisa manter os logs por mais tempo, considere {link}.",
    description:
      "Log explorers (w4/m884, Render's words): sentence after logs.retentionEmptyBody on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.retentionEmptyUpgradeLink",
  },
  "logs.retentionEmptyUpgradeLink": {
    message: "fazer upgrade do plano",
    description:
      "Log explorers (w4/m884): the link text inside logs.retentionEmptyUpgrade, opening the plan page",
  },
  "logs.retentionEmptyStream": {
    message: "Se você precisa manter os logs por mais tempo, considere {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEmptyBody on the plan that keeps logs longest (Render: Scale and higher); link is a link to the log streams docs whose text is logs.retentionEmptyStreamLink",
  },
  "logs.retentionEmptyStreamLink": {
    message: "enviar seus logs para um provedor compatível com syslog.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEmptyStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEmptyRuntime": {
    message:
      "Se você esperava ver logs recentes, algo pode estar impedindo que eles sejam emitidos. Verifique se o serviço está implantado e em execução.",
    description:
      "Log explorers (w4/m884, Render's words): last line of the body under logs.retentionEmptyTitle",
  },
  "logs.rangeEmptyTitle": {
    message: "Nenhum log para mostrar",
    description:
      "Log explorers (w4/819, Render's words): title of the empty state on Live tail or a custom range with no lines and no search",
  },
  "logs.rangeEmptyLive": {
    message:
      "Novas entradas de log que correspondam à sua pesquisa aparecerão aqui.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on Live tail, and on a custom range that has not ended",
  },
  "logs.rangeEmptyEnded": {
    message: "Nenhum log foi encontrado no intervalo de tempo selecionado.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that has ended",
  },
  "logs.rangeEmptyExpired": {
    message: "O intervalo de tempo está fora do seu {link}",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that ended before the workspace plan's log window; link is a link to the logging docs whose text is logs.rangeEmptyExpiredLink",
  },
  "logs.rangeEmptyExpiredLink": {
    message: "período de retenção de logs.",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpired, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.rangeEmptyExpiredUpgrade": {
    message: "Considere {link}.",
    description:
      "Log explorers (w4/819, Render's words): sentence after logs.rangeEmptyExpired on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredUpgradeLink": {
    message: "fazer upgrade do seu workspace",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpiredUpgrade, opening the plan page",
  },
  "logs.rangeEmptyExpiredStream": {
    message: "Considere configurar um {stream}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, on the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink",
  },
  "logs.rangeEmptyExpiredStreamOrUpgrade": {
    message: "Considere configurar um {stream} ou {upgrade}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, below the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink, upgrade a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredStreamLink": {
    message: "fluxo de logs",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.rangeEmptyExpiredStream and logs.rangeEmptyExpiredStreamOrUpgrade, opening the log streams docs",
  },
  "logs.retentionEnd": {
    message:
      "Não há mais logs para mostrar. Entradas mais antigas excedem o {link}",
    description:
      "Log explorers (w6/m1100, Render's words): the line in place of Load older once paging back reaches the workspace plan's retention floor; link is a link to the logging docs whose text is logs.retentionEndLink",
  },
  "logs.retentionEndLink": {
    message: "período de retenção de logs da sua conta.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEnd, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEndStream": {
    message: "Considere configurar um {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEnd when the workspace has no default log stream; link is a link to the log streams docs whose text is logs.retentionEndStreamLink",
  },
  "logs.retentionEndStreamLink": {
    message: "fluxo de logs.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEndStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.allMatchingLoadedSingle": {
    message: "Todos os logs correspondentes foram carregados",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it, for a single line (Render leaves the count out)",
  },
  "logs.allMatchingLoaded_one": {
    message: "{count} log correspondente carregado",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_many": {
    message: "Todos os {count} de logs correspondentes foram carregados",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_other": {
    message: "Todos os {count} logs correspondentes foram carregados",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.openInMetrics": {
    message: "Abrir em métricas",
    description:
      "Log explorers (w4/m884, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Logs, opening its Metrics page on the same window in a new tab",
  },
  "logs.clearFilters": {
    message: "Limpar filtros",
    description:
      "Logs tab: button in the no-match state that clears the search and every filter",
  },
  "logs.observabilityViewEyebrow": {
    message: "Visualização de observabilidade",
    description:
      "Eyebrow over a project observability view's name (Render's OBSERVABILITY VIEW, w3/m505)",
  },
  "logs.applicationLogsTitle": {
    message: "Logs de aplicação",
    description:
      "Document title part for a project's Application Logs view page (w3/m505)",
  },
  "logs.requestLogsTitle": {
    message: "Logs de requisições",
    description:
      "Document title part for a project's Request Logs view page (w3/m505)",
  },
  "logs.projectScopeEmptyTitle": {
    message: "Ainda não há nada para ler nesta visualização",
    description:
      "Project log view state: the view's scope holds no resource to read (w3/m505)",
  },
  "logs.projectScopeEmptyBody": {
    message:
      "Esta visualização lê os serviços, cron jobs, bancos de dados Postgres e instâncias Key Value do projeto, e ainda não inclui nenhum.",
    description:
      "Project Application Logs view with no service, cron job, Postgres or Key Value in it (w3/m505)",
  },
  "logs.projectRequestScopeEmptyBody": {
    message:
      "Os logs de requisições leem os serviços web do projeto, e ainda não há nenhum nesta visualização.",
    description:
      "Project Request Logs view with no web service in it (w3/m505)",
  },
  "logs.tooManyResourcesTitle": {
    message: "Recursos demais",
    description:
      "Project log view state: the view covers more resources than one log read does (Render's Too many resources, w4/m886)",
  },
  "logs.tooManyResourcesBody": {
    message:
      "Os logs podem mostrar até 100 recursos por vez. Use filtros para restringir esta visualização por ambiente, tipo de recurso ou recurso.",
    description:
      "Body of the Too many resources state, in Render's words: the cap and the filters that narrow the view (w4/m886)",
  },
  "logs.projectEmptyTitle": {
    message: "Nenhum log neste intervalo",
    description:
      "Project log view state: its resources logged nothing in the selected range (w3/m505)",
  },
  "logs.projectEmptyBody": {
    message:
      "Nenhum recurso desta visualização registrou nada no intervalo selecionado.",
    description:
      "Project log view state body: no line in the range from any of its resources (w3/m505)",
  },
  "logs.missingViewWarning": {
    message:
      "Não foi possível carregar essa pesquisa salva. Mostrando todos os logs.",
    description:
      "Inline warning over a project log view page whose savedSearchId names no view it could load: the page shows all of the project's logs (Render's words, w2/086)",
  },
  "logs.projectNoResources": {
    message: "Este projeto ainda não tem recursos com logs.",
    description:
      "A project log view page when the project has no resources: Render's one sentence in place of the page (w2/086)",
  },
  "logs.newView": {
    message: "Nova visualização",
    description:
      "Project sidebar button that opens the TYPE menu for a new observability view (w3/m507, Render's '+ New View')",
  },
  "logs.newViewTypeHeading": {
    message: "Tipo",
    description:
      "Heading of the New View menu listing view types (Render's TYPE)",
  },
  "logs.editView": {
    message: "Editar visualização",
    description:
      "Observability view header button that opens the Edit view modal (w3/m507)",
  },
  "logs.duplicateView": {
    message: "Duplicar",
    description:
      "Observability view header button that copies the view (w3/m507)",
  },
  "logs.deleteView": {
    message: "Excluir visualização",
    description:
      "Accessible name of the observability view's trash button (w3/m507) and title of its confirmation, Render's `Delete view` (w2/093)",
  },
  "logs.deleteViewBody": {
    message:
      "A visualização “{name}” será removida para todos no projeto. Esta ação não pode ser desfeita.",
    description:
      "Body of the delete-view confirmation, Render's sentence: views are shared by the whole project (w3/m507, w2/093); name is the view's name",
  },
  "logs.deleteViewConfirm": {
    message: "Excluir",
    description:
      "Confirm button of the delete-view confirmation, Render's plain `Delete` (w2/093)",
  },
  "logs.deleteViewFailed": {
    message: "Algo deu errado ao excluir esta visualização.",
    description:
      "Inline error in the delete-view confirmation when deleting failed without a server reason (Render's words, w2/086)",
  },
  "logs.duplicateViewFailed": {
    message: "Não foi possível duplicar esta visualização. Tentar novamente?",
    description:
      "Toast when duplicating an observability view failed without a server reason, Render's sentence (w2/098)",
  },
  "logs.editViewTitle": {
    message: "Editar visualização",
    description: "Title of Render's Edit view modal (w3/m507)",
  },
  "logs.newViewTitle": {
    message: "Nova visualização",
    description: "Title of the view modal when New View opened it (w3/m507)",
  },
  "logs.viewNameLabel": {
    message: "Nome",
    description: "Label of the view name field in the Edit view modal",
  },
  "logs.viewNameRequired": {
    message: "Dê um nome à visualização.",
    description: "Inline refusal of a blank view name",
  },
  "logs.viewFiltersLabel": {
    message: "Filtros",
    description: "Heading of the filter rows in the Edit view modal",
  },
  "logs.viewAddFilter": {
    message: "Adicionar filtro",
    description: "Accessible name of the Edit view modal's add (+) button",
  },
  "logs.viewNoFilters": {
    message: "Sem filtros. Mostrando todos os logs.",
    description:
      "Edit view modal of a log view with every row removed: the view shows every log (Render's words, w2/090)",
  },
  "logs.viewFieldRequestGrouping": {
    message: "Agrupar solicitações",
    description:
      "Edit view field of a Service Metrics view: Total Requests' Group by, kept as display.requestGroupBy (Render's Request Grouping, w2/m854)",
  },
  "logs.viewNoFiltersMetrics": {
    message:
      "Sem filtros. Mostrando todas as métricas com as configurações padrão.",
    description:
      "Edit view modal of a Service Metrics view with no rows: the page opens on its defaults (Render's words, w2/m854)",
  },
  "logs.viewSharedNotice": {
    message:
      "Editar os filtros atualizará a visualização para todos no projeto.",
    description:
      "Render's notice under the Edit view filters: a view is shared by the whole project",
  },
  "logs.viewSaveFailed": {
    message: "Não foi possível salvar a visualização. Tente novamente.",
    description:
      "Edit view modal error when saving failed without a server reason",
  },
  "logs.viewClose": {
    message: "Fechar",
    description:
      "Edit view modal button that discards the changes (Render's Close)",
  },
  "logs.viewDone": {
    message: "Concluir",
    description: "Edit view modal button that saves the view (Render's Done)",
  },
  "logs.viewFilterField": {
    message: "Campo",
    description: "Accessible name of a filter row's Field picker",
  },
  "logs.viewFilterOperator": {
    message: "Operador",
    description: "Accessible name of a filter row's Operator picker",
  },
  "logs.viewFilterValuesFor": {
    message: "Valores de {field}",
    description:
      "Accessible name of a filter row's Values picker; field is the row's field",
  },
  "logs.viewRemoveFilter": {
    message: "Remover o filtro {field}",
    description:
      "Accessible name of a filter row's trash button; field is the row's field",
  },
  "logs.viewOperatorIs": {
    message: "é",
    description:
      "Filter operator IS for a single-valued field (Environment, Time Range)",
  },
  "logs.viewOperatorIsOneOf": {
    message: "é um de",
    description: "Filter operator IS for a field that takes several values",
  },
  "logs.viewOperatorIsNotOneOf": {
    message: "não é um de",
    description: "Filter operator IS_NOT",
  },
  "logs.viewOperatorContains": {
    message: "contém",
    description: "Filter operator CONTAINS, Text Search's only operator",
  },
  "logs.viewValuesPlaceholder": {
    message: "Selecionar…",
    description:
      "Placeholder of a filter row's value picker with nothing chosen (Render's Select…, w2/086)",
  },
  "logs.viewNoResources": {
    message: "Não há recursos neste projeto",
    description:
      "Resource picker of a project with no resource the view can read",
  },
  "logs.viewValueSearch": {
    message: "Pesquise ou digite um valor",
    description:
      "Placeholder of the search box in a filter's value picker fed by the project's logs (Level, Instance, Method, Status Code, Host, Path)",
  },
  "logs.viewValueAdd": {
    message: "Adicionar “{value}”",
    description:
      "Picker item that adds the typed text as a filter value; value is the typed text",
  },
  "logs.viewValuesLoading": {
    message: "Lendo os logs do projeto…",
    description:
      "Value picker status while the project's logs are read for the field's values",
  },
  "logs.viewValuesUnavailable": {
    message:
      "Não foi possível ler os logs do projeto. Digite um valor para adicioná-lo.",
    description:
      "Value picker status when the project's logs could not be read for the field's values",
  },
  "logs.viewValuesNoneSeen": {
    message:
      "Nenhum nos logs do projeto dos últimos 7 dias. Digite um valor para adicioná-lo.",
    description:
      "Value picker status when the project's logs hold no value of the field in the last 7 days",
  },
  "logs.viewFieldEnvironment": {
    message: "Ambiente",
    description: "Filter field Environment in the Edit view modal",
  },
  "logs.viewUnknownEnvironment": {
    message: "Ambiente desconhecido",
    description:
      "Edit view of a Service Metrics view: its Environment value when the project no longer has that environment (Render's words, w2/090)",
  },
  "logs.viewFieldResource": {
    message: "Recurso",
    description: "Filter field Resource in the Edit view modal",
  },
  "logs.viewFieldResourceType": {
    message: "Tipo de recurso",
    description: "Filter field Resource Type in the Edit view modal",
  },
  "logs.viewFieldText": {
    message: "Busca de texto",
    description: "Filter field Text Search in the Edit view modal",
  },
  "logs.viewFieldTimeRange": {
    message: "Intervalo de tempo",
    description: "Filter field Time Range in the Edit view modal",
  },
  "logs.viewResourceTypeService": {
    message: "Serviços",
    description: "Resource Type value Services",
  },
  "logs.viewResourceTypeCronJob": {
    message: "Cron jobs",
    description: "Resource Type value Cron jobs",
  },
  "logs.viewResourceTypePostgres": {
    message: "Postgres",
    description: "Resource Type value Postgres",
  },
  "logs.viewResourceTypeKeyValue": {
    message: "Key Value",
    description: "Resource Type value Key Value (the product name)",
  },
  "logs.lineLevel": {
    message: "Nível: {level}",
    description:
      "Log line level gutter (w3/m509): accessible name and hover text of the level icon leading a log row; {level} is the line's level word (info, warning, error, \u2026)",
  },
  "logs.copied": {
    message: "Logs copiados",
    description:
      "Log explorer (w3/m509): toast after Options > Copy logs wrote the lines shown to the clipboard",
  },
  "logs.copyFailed": {
    message: "Não foi possível copiar os logs",
    description:
      "Log explorer (w3/m509): toast when the clipboard refused the copied logs",
  },
  "logs.copyLogs": {
    message: "Copiar logs",
    description:
      "Log explorer Options menu (w3/m509): item copying every line shown to the clipboard (Render's Copy logs)",
  },
  "logs.downloadLogs": {
    message: "Baixar logs",
    description:
      "Log explorer Options menu (w4/m885): item saving a deploy's or a build's logs as a .log file (Render's Download logs); also its title while the file is read",
  },
  "logs.downloadedLogs": {
    message: "Logs baixados",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds after the file was saved (Render's Downloaded logs)",
  },
  "logs.downloadEmpty": {
    message: "Nenhum log para baixar",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when the deploy's or build's window held no line (Render's No logs to download)",
  },
  "logs.downloadFailedItem": {
    message: "Falha ao baixar",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when reading the logs failed (Render's Failed to download)",
  },
  "logs.downloadFailed": {
    message: "Falha ao baixar os logs",
    description:
      "Log explorer Options menu (w4/m885): error toast when reading the logs for Download logs failed (Render's Failed to download logs)",
  },
  "logs.downloadTruncated": {
    message:
      "As primeiras {lines} linhas foram baixadas. Reduza o intervalo de tempo para obter o restante.",
    description:
      "Log explorer Options menu (w4/m885): warning toast when a download stopped at its line cap; {lines} is the cap, 200,000, formatted in the dashboard language (Render's Downloaded the first 200,000 lines. Narrow the time range to get the rest.)",
  },
  "logs.downloadExpired_one": {
    message: "Os logs expiram após {count} dia",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_many": {
    message: "Os logs expiram após {count} de dias",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_other": {
    message: "Os logs expiram após {count} dias",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.options": {
    message: "Opções de log",
    description:
      "Log explorer (w3/m509): accessible name and tooltip of the Options (\u2026) menu button",
  },
  "logs.orderBy": {
    message: "Ordenar por",
    description:
      "Log explorer Options menu (w3/m509): heading of the line order choice (Render's Order by)",
  },
  "logs.orderAscending": {
    message: "Crescente",
    description:
      "Log explorer Options menu (w3/m509): order choice, oldest line first and the newest at the bottom",
  },
  "logs.orderDescending": {
    message: "Decrescente",
    description:
      "Log explorer Options menu (w3/m509): order choice, newest line first at the top",
  },
  "logs.display": {
    message: "Exibição:",
    description:
      "Log explorer Options menu (w3/088): the Display submenu's label, before the chosen display in bold (Render's `Display: Expand everything`)",
  },
  "logs.displaySettings": {
    message: "Configurações de exibição",
    description:
      "Log explorer Options menu (w3/088): heading of the Display choices (Render's Display settings)",
  },
  "logs.expandEverything": {
    message: "Expandir tudo",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line shown whole, the default (Render's Expand everything)",
  },
  "logs.expandErrors": {
    message: "Expandir erros",
    description:
      "Log explorer Options ▸ Display (w3/088): error, critical, alert and emergency lines shown whole, every other line on one line (Render's Expand errors)",
  },
  "logs.collapseEverything": {
    message: "Recolher tudo",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line on one line, cut off with an ellipsis (Render's Collapse everything)",
  },
  "logs.maximize": {
    message: "Maximizar",
    description:
      "Log explorer (w3/m509): button and menu item expanding the log to fill the screen (Render's Maximize)",
  },
  "logs.minimize": {
    message: "Sair da tela cheia",
    description:
      "Log explorer (w3/m509): button and menu item restoring the maximized log to its place in the page",
  },
  "logs.maximizeHint": {
    message: "Maximizar (M)",
    description:
      "Log explorer (w3/m509): tooltip of the Maximize button, naming its M shortcut",
  },
  "logs.minimizeHint": {
    message: "Sair da tela cheia (M ou Esc)",
    description:
      "Log explorer (w3/m509): tooltip of the button leaving full screen, naming the M and Escape keys that also leave it",
  },
  "logs.clearedTitle": {
    message: "Logs limpos",
    description:
      "Log explorer (w3/m509): title over a live tail whose lines the reader cleared with Shift+L",
  },
  "logs.clearedBody": {
    message: "As novas linhas aparecem aqui conforme chegam.",
    description:
      "Log explorer (w3/m509): body under the cleared live tail's title",
  },
  "logs.clearedRestore": {
    message: "Mostrar linhas anteriores",
    description:
      "Log explorer (w3/m509): button under a cleared live tail bringing back the lines Shift+L cleared",
  },
  "logs.clearLogs": {
    message: "Limpar logs",
    description:
      "Log explorer Options menu (w3/092): item clearing a live tail's lines, as Shift+L does (Render's Clear logs); offered only while the tail is live",
  },
};

export default ptLogs;
