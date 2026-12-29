const ptAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "Sessões de agente",
  "agentSessions.colTask": "Tarefa",
  "agentSessions.colPhase": "Fase",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "Criada",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "Aberto",
  "agentSessions.prState.merged": "Mesclado",
  "agentSessions.prState.closed": "Fechado",
  "agentSessions.prAutoMerge": "Mesclagem automática",
  "agentSessions.prMergeQueued": "Na fila de mesclagem",
  "agentSessions.prMergeQueuedHint":
    "Na fila de mesclagem: o GitHub a mescla quando chegar à frente.",
  "agentSessions.prAutoMergeEnabledBy":
    "Mesclagem automática ativada por {login}",
  "agentSessions.prAutoMergeEnabled": "Mesclagem automática ativada",
  "agentSessions.prAutoMergeHint":
    "O GitHub a mescla quando as revisões e verificações obrigatórias passarem.",
  "agentSessions.prAutoMergeMethod.merge": "Criar um commit de mesclagem",
  "agentSessions.prAutoMergeMethod.squash": "Squash e mesclar",
  "agentSessions.prAutoMergeMethod.rebase": "Rebase e mesclar",
  "agentSessions.prStateFilter": "Filtrar por estado do pull request",
  "agentSessions.prStateFilterAny": "Qualquer",
  "agentSessions.errorTitle": "Não foi possível carregar as sessões.",
  "agentSessions.retry": "Tentar novamente",
  "agentSessions.emptyBody": "As sessões que você iniciar aparecerão aqui.",
  "agentSessions.emptyArchivedTitle": "Nenhuma sessão arquivada",
  "agentSessions.emptyArchivedBody":
    "As sessões que você arquivar aparecerão aqui.",
  "agentSessions.emptyFilteredTitle": "Nenhuma sessão correspondente",
  "agentSessions.emptyFilteredBody": "Tente outra fase ou limpe os filtros.",
  "agentSessions.clearFilters": "Limpar filtros",
  "agentSessions.phase.creating": "Criando",
  "agentSessions.phase.running": "Em execução",
  "agentSessions.phase.resuming": "Retomando",
  "agentSessions.phase.redispatching": "Reenviando",
  "agentSessions.phase.completed": "Concluída",
  "agentSessions.phase.failed": "Com falha",
  "agentSessions.phase.canceling": "Cancelando",
  "agentSessions.phase.canceled": "Cancelada",
  "agentSessions.taskLabel": "Tarefa",
  "agentSessions.taskPlaceholder": "Descreva uma tarefa de programação…",
  "agentSessions.mentionButton": "Adicionar repositório ou sessão",
  "agentSessions.repoChip": "Repositório {repo}",
  "agentSessions.keyboardHint":
    "Enter para iniciar · Shift+Enter para uma nova linha",
  "agentSessions.connectGitHubTitle": "Conecte o GitHub para começar",
  "agentSessions.connectGitHubBody":
    "Os agentes na nuvem precisam de um repositório do GitHub conectado. Conecte o GitHub App deste workspace e depois volte para iniciar uma sessão.",
  "agentSessions.connectGitHubSettings": "Configurações do GitHub",
  "agentSessions.exampleFixTests":
    "Corrija os testes que estão falhando e abra um PR de rascunho",
  "agentSessions.exampleAddReadme":
    "Adicione um README que explique como executar o projeto",
  "agentSessions.mentionCategoryRepos": "Repositórios",
  "agentSessions.mentionCategoryReposDesc":
    "Limite a sessão a um repositório do GitHub conectado",
  "agentSessions.mentionCategorySessions": "Sessões",
  "agentSessions.mentionCategorySessionsDesc":
    "Use uma sessão de agente anterior como contexto",
  "agentSessions.mentionNoResults": "Nenhuma correspondência",
  "agentSessions.mentionReposEmpty":
    "Ainda não há repositórios. Conecte uma conta do GitHub ou dê ao GitHub App do bex acesso a um repositório.",
  "agentSessions.mentionSessionsEmpty": "Nenhuma sessão ainda",
  "agentSessions.mentionConnected": "Conectado pelo GitHub App",
  "agentSessions.mentionDefaultBranch": "Branch padrão: {branch}",
  "agentSessions.agentLabel": "Agente",
  "agentSessions.modelLabel": "Modelo",
  "agentSessions.modelDefaultOption": "{model} (padrão)",
  "agentSessions.modelFixed": "Este agente sempre usa {model}",
  "agentSessions.metaModel": "Modelo: {model}",
  "agentSessions.sandboxLabel": "Sandbox",
  "agentSessions.sandboxSize": "{cpu} CPU, {memory} GB de memória",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template} (padrão)",
  "agentSessions.sandboxWorkspaceDefault": "Padrão do workspace ({template})",
  "agentSessions.metaSandbox": "Sandbox: {template}",
  "agentSessions.githubCliInherit": "Herdar",
  "agentSessions.githubCliInheritOn": "Herdar (ativado)",
  "agentSessions.githubCliInheritOff": "Herdar (desativado)",
  "agentSessions.githubCliOn": "Ativado",
  "agentSessions.githubCliOff": "Desativado",
  "agentSessions.githubCliOnMandatory":
    "Indisponível enquanto a desativação do GitHub CLI for obrigatória neste workspace.",
  "agentSessions.githubCliAdminOnly":
    "Somente um administrador do workspace pode alterar isso.",
  "agentSessions.githubCliTitle": "GitHub CLI para esta sessão: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "Neste workspace a desativação do GitHub CLI é obrigatória, então uma sessão não pode ativar o gh. Escolha “Desativado” ou “Herdar”.",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "Somente um administrador do workspace pode escolher o GitHub CLI de uma sessão. Escolha “Herdar”.",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "Iniciar sessão",
  "agentSessions.submitting": "Iniciando…",
  "agentSessions.unavailableTitle":
    "As sessões de agente não estão configuradas",
  "agentSessions.unavailableBody":
    "Esta plataforma não ativou as sessões de agente na nuvem. Peça ao seu operador para configurar o gateway de sessões de agente.",
  "agentSessions.dependencyUnavailableTitle":
    "As sessões de agente estão temporariamente indisponíveis",
  "agentSessions.dependencyUnavailableBody":
    "Uma dependência da plataforma está com problemas no momento. Sua configuração continua intacta; aguarde um instante e tente novamente.",
  "agentSessions.modelKeyMissingTitle":
    "Adicione primeiro uma chave de provedor de modelo",
  "agentSessions.modelKeyMissingBody":
    "Este workspace ainda não tem acesso a um modelo. Um administrador do workspace pode adicionar a chave de provedor de modelo própria do workspace em Configurações → Agentes e, depois, voltar aqui.",
  "agentSessions.modelKeyMissingAction": "Abrir Configurações → Agentes",
  "agentSessions.createErrorTitle": "Não foi possível iniciar a sessão",
  "agentSessions.detailTitle": "Sessão",
  "agentSessions.untitled": "Sessão sem título",
  "agentSessions.backToList": "Todas as sessões",
  "agentSessions.detailErrorTitle": "Não foi possível carregar esta sessão",
  "agentSessions.failureTitle": "A sessão falhou",
  "agentSessions.deliveryNoteTitle": "Alterações não totalmente entregues",
  "agentSessions.deliveryNoteHint":
    "Envie uma mensagem de acompanhamento pedindo ao agente que termine de fazer commit, push e atualizar o pull request.",
  "agentSessions.failureReasonFallback": "A sessão falhou ao iniciar.",
  "agentSessions.failureRetry": "Tentar novamente",
  "agentSessions.failureRetrying": "Tentando novamente…",
  "agentSessions.capacityFailureTitle": "Capacidade de sandbox esgotada",
  "agentSessions.capacityFailureBody":
    "Este workspace atingiu o limite de sandboxes simultâneos do plano. Faça upgrade do plano para executar mais ao mesmo tempo, ou pare uma sessão ociosa e tente novamente.",
  "agentSessions.upgradePlan": "Fazer upgrade do plano",
  "agentSessions.failureCause.pool_full":
    "Nenhuma máquina de sandbox tinha espaço",
  "agentSessions.failureCause.image_pull":
    "Não foi possível baixar a imagem do sandbox",
  "agentSessions.failureCause.runtime":
    "O runtime do sandbox não conseguiu iniciar",
  "agentSessions.failureCause.quota":
    "A cota de sandboxes do workspace recusou a máquina",
  "agentSessions.failureCause.unknown": "Problema na plataforma",
  "agentSessions.failureCause.turn_timeout": "O turno atingiu a duração máxima",
  "agentSessions.failureCause.no_progress": "O agente parou de avançar",
  "agentSessions.failureCause.tool_call_timeout":
    "Uma chamada de ferramenta demorou demais",
  "agentSessions.failureCause.max_tokens":
    "A resposta do modelo atingiu o limite de saída",
  "agentSessions.failureCause.max_turn_requests":
    "O agente atingiu o limite de solicitações ao modelo",
  "agentSessions.failureCause.model_request_size":
    "A conversa ficou grande demais para uma solicitação ao modelo",
  "agentSessions.failureCause.model_concurrency":
    "Solicitações simultâneas demais ao modelo",
  "agentSessions.failureCause.session_model_requests":
    "A sessão atingiu o limite de solicitações ao modelo",
  "agentSessions.failureCause.workspace_model_requests":
    "O workspace atingiu o limite de solicitações ao modelo",
  "agentSessions.provisioning": "Iniciando o sandbox…",
  "agentSessions.metaDuration": "Duração {duration}",
  "agentSessions.metaTurns_one": "{count} turno",
  "agentSessions.metaTurns_many": "{count} de turnos",
  "agentSessions.metaTurns_other": "{count} turnos",
  "agentSessions.cancel": "Cancelar",
  "agentSessions.cancelDisabledCanceling":
    "O cancelamento já está em andamento.",
  "agentSessions.canceling": "Cancelando…",
  "agentSessions.cancelSuccess": "Cancelando a sessão…",
  "agentSessions.cancelConfirmTitle": "Cancelar esta sessão?",
  "agentSessions.cancelConfirmBody":
    "Isso interrompe o agente. Os commits já enviados à branch e o PR são preservados.",
  "agentSessions.cancelConfirmDismiss": "Continuar executando",
  "agentSessions.cancelConfirmProceed": "Cancelar sessão",
  "agentSessions.stopTurn": "Parar turno",
  "agentSessions.stoppingTurn": "Parando…",
  "agentSessions.stopTurnHint":
    "Encerra apenas o turno em execução. A sessão continua aberta e as mensagens na fila mantêm o lugar delas. Atalho: Ctrl/Cmd+Shift+Backspace.",
  "agentSessions.stopTurnStarting":
    "O turno ainda está iniciando. Você poderá pará-lo quando ele estiver em execução.",
  "agentSessions.stopTurnSuccess":
    "Parando o turno. Ele termina em alguns segundos.",
  "agentSessions.steerErrorTitle": "Não foi possível enviar",
  "agentSessions.steerPlaceholderIdle":
    "Envie uma instrução de acompanhamento para iniciar um novo turno na mesma branch.",
  "agentSessions.steerPlaceholderQueue":
    "Coloque uma mensagem na fila. Ela é executada quando o turno atual terminar.",
  "agentSessions.steerHintIdle":
    "Esta sessão está ociosa — enviar uma mensagem continua a conversa em um sandbox novo, na mesma branch.",
  "agentSessions.steerHintQueue":
    "O agente está trabalhando. Sua mensagem fica na fila e é executada como um turno próprio quando este terminar.",
  "agentSessions.steerDisabledCanceling":
    "Esta sessão está sendo cancelada. O trabalho já enviado é preservado.",
  "agentSessions.steerDisabledCanceled": "Esta sessão foi cancelada.",
  "agentSessions.steerDisabledStream":
    "O fluxo da conversa está indisponível, então o direcionamento ao vivo está pausado.",
  "agentSessions.steerSubmit": "Enviar",
  "agentSessions.steerSending": "Enviando…",
  "agentSessions.steerSuccess": "Enviado — reenviando um novo turno.",
  "agentSessions.steerQueued":
    "Na fila. Será executada quando o turno atual terminar.",
  "agentSessions.queueRegion": "Mensagens na fila",
  "agentSessions.queueTitle_one": "{count} mensagem na fila",
  "agentSessions.queueTitle_many": "{count} de mensagens na fila",
  "agentSessions.queueTitle_other": "{count} mensagens na fila",
  "agentSessions.queueHint":
    "Elas são executadas uma de cada vez, nesta ordem, depois do turno atual.",
  "agentSessions.queuePosition": "Posição {position} na fila",
  "agentSessions.queueAttachments_one": "{count} anexo",
  "agentSessions.queueAttachments_many": "{count} de anexos",
  "agentSessions.queueAttachments_other": "{count} anexos",
  "agentSessions.queueBlocked":
    "Não foi possível iniciar ainda: {reason}. Uma nova tentativa é feita automaticamente.",
  "agentSessions.queueModel": "Muda a sessão para {model}",
  "agentSessions.queueSendNow": "Enviar agora",
  "agentSessions.queueMoveUp": "Mover para cima",
  "agentSessions.queueMoveDown": "Mover para baixo",
  "agentSessions.queueEdit": "Editar",
  "agentSessions.queueRemove": "Remover",
  "agentSessions.queueEditLabel": "Editar mensagem na fila",
  "agentSessions.queueEditSave": "Salvar",
  "agentSessions.queueEditSaveSendNow": "Salvar e enviar agora",
  "agentSessions.queueEditDiscard": "Descartar",
  "agentSessions.queueEditHint":
    "Enter salva, Shift+Enter adiciona uma linha, Ctrl/Cmd+Enter salva e envia agora, Esc descarta.",
  "agentSessions.queueSendNowStopping":
    "Parando o turno atual. Esta mensagem será executada em seguida.",
  "agentSessions.queueSendNowNext": "Esta mensagem será executada em seguida.",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "Essa entrada não é válida. Verifique o repositório, a branch e a tarefa e tente novamente.",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "Esse ID de sessão não é válido.",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND":
    "Essa sessão não existe mais.",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "Esta sessão está ocupada com outra operação. Tente novamente em instantes.",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "Outra sessão já está trabalhando nesta branch. Envie uma mensagem a essa sessão ou use outra branch bex-agent/.",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "Esta sessão revisa o pull request de um fork, por isso não aceita mensagens. Comente /bex review no pull request para iniciar outra revisão.",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "Esta sessão não pode ser direcionada na fase atual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "Esta sessão não pode ser retomada na fase atual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "Não é possível se conectar a esta sessão na fase atual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "Já há um turno em execução. Aguarde ele terminar antes de enviar outro.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "Esta sessão já tem {max} mensagens na fila. Aguarde uma delas ser executada ou remova uma e envie novamente.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "Uma mensagem com segredos inline não pode esperar na fila, porque os valores deles nunca são armazenados. Envie-a quando a sessão estiver ociosa ou use um segredo do workspace.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "Essa mensagem já começou a ser executada e não pode mais ser alterada.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "Essa mensagem não está mais na fila.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "Esta mensagem carrega os anexos de quem a enviou, então somente essa pessoa pode editá-la. Você ainda pode movê-la ou removê-la.",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "Nenhum turno está em execução, então não há nada para parar.",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "O turno ainda está iniciando, então ainda não há nada para parar. Tente novamente em alguns segundos.",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "O endpoint do modelo deve ser uma URL HTTPS válida.",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "O modelo da plataforma deste workspace não oferece {model}. Escolha um na lista de modelos.",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "Este repositório não está conectado a este workspace. Conecte a conta do GitHub dele, ou dê acesso ao GitHub App da bex, em Configurações da conta → Integrações. Se o repositório for público, você também pode começar sem repositório e pedir ao agente que o clone.",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "Este agente usa apenas {pinnedModel}.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    'A entrada "{entry}" da lista de permissões de saída é inválida: {reason}',
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "Uma entrada da lista de permissões de saída é inválida: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "A lista de permissões de saída não pode ser alterada depois que a sessão inicia.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "A lista de permissões de saída não pode ser definida na fase atual desta sessão.",
  "agentSessions.conversationLoading": "Carregando conversa…",
  "agentSessions.conversationConnecting": "Conectando ao fluxo da sessão…",
  "agentSessions.conversationNotStarted":
    "A conversa aparecerá quando o sandbox estiver pronto.",
  "agentSessions.conversationEmpty": "Nenhuma conversa ainda.",
  "agentSessions.turnInterrupted":
    "O turno {turn} foi interrompido antes de terminar.",
  "agentSessions.turnRetentionSaving":
    "Salvando suas alterações para que a próxima mensagem possa continuar a partir delas.",
  "agentSessions.turnRetentionKept": "Suas alterações são mantidas até {time}.",
  "agentSessions.turnRetentionKeptNoTime":
    "Suas alterações são mantidas para a sua próxima mensagem.",
  "agentSessions.turnRetentionContinued":
    "A próxima mensagem continuou a partir destas alterações.",
  "agentSessions.turnRetentionLostExpired":
    "Suas alterações sem push foram perdidas quando o sandbox mantido expirou.",
  "agentSessions.turnRetentionLostStorageFull":
    "Suas alterações sem push não foram mantidas porque o armazenamento de sandbox do workspace estava cheio.",
  "agentSessions.turnRetentionLostSaveFailed":
    "Não foi possível salvar suas alterações sem push, e elas foram perdidas.",
  "agentSessions.turnRetentionLostEditorOpen":
    "Suas alterações sem push não foram mantidas porque havia um editor aberto no sandbox.",
  "agentSessions.turnRetentionLostNotRestored":
    "Não foi possível restaurar suas alterações sem push, então a próxima mensagem começou de um checkout novo.",
  "agentSessions.turnRetentionLost": "Suas alterações sem push foram perdidas.",
  "agentSessions.turnRetentionLostSandboxLost":
    "Suas alterações sem push foram perdidas quando o turno falhou e seu sandbox já não existia.",
  "agentSessions.turnStakeCommits_one": "{count} commit sem push",
  "agentSessions.turnStakeCommits_many": "{count} de commits sem push",
  "agentSessions.turnStakeCommits_other": "{count} commits sem push",
  "agentSessions.turnStakeChanges": "alterações não confirmadas",
  "agentSessions.turnError": "O turno {turn} falhou",
  "agentSessions.continuitySessionLoad":
    "O agente foi retomado com o estado da conversa restaurado.",
  "agentSessions.continuityReprime":
    "O agente foi reiniciado — o contexto foi reconstruído a partir do histórico da sessão.",
  "agentSessions.continuityTaskRedelivery":
    "O agente foi reiniciado — a tarefa original foi reenviada.",
  "agentSessions.conversationEndedEmpty":
    "Esta sessão terminou antes de uma conversa ser registrada.",
  "agentSessions.conversationEnded": "Sessão encerrada.",
  "agentSessions.conversationIncomplete":
    "Parte da saída do assistente não pôde ser preservada",
  "agentSessions.conversationUnavailable":
    "O fluxo da conversa está indisponível no momento.",
  "agentSessions.conversationUnavailableTerminal":
    "A transcrição da conversa não está disponível para esta sessão.",
  "agentSessions.groupThought": "Pensamento",
  "agentSessions.groupPlan": "Plano",
  "agentSessions.planStepDone": "Concluído:",
  "agentSessions.planStepRunning": "Em execução:",
  "agentSessions.planStepPending": "Pendente:",
  "agentSessions.groupTerminal": "Terminal",
  "agentSessions.groupDiff": "Diff",
  "agentSessions.terminalNoOutput": "(sem saída)",
  "agentSessions.toolStateRunning": "Em execução",
  "agentSessions.toolStateDone": "Concluído",
  "agentSessions.toolStateDenied": "Negado",
  "agentSessions.toolStateInterrupted": "Interrompido",
  "agentSessions.toolStateError": "Com falha",
  "agentSessions.activityEdited_one": "Editou {count} arquivo",
  "agentSessions.activityEdited_many": "Editou {count} de arquivos",
  "agentSessions.activityEdited_other": "Editou {count} arquivos",
  "agentSessions.activityRan_one": "Executou {count} comando",
  "agentSessions.activityRan_many": "Executou {count} de comandos",
  "agentSessions.activityRan_other": "Executou {count} comandos",
  "agentSessions.activityRead_one": "Leu {count} arquivo",
  "agentSessions.activityRead_many": "Leu {count} de arquivos",
  "agentSessions.activityRead_other": "Leu {count} arquivos",
  "agentSessions.activitySearched_one": "Pesquisou {count} vez",
  "agentSessions.activitySearched_many": "Pesquisou {count} de vezes",
  "agentSessions.activitySearched_other": "Pesquisou {count} vezes",
  "agentSessions.activitySubagents_one": "Executou {count} subagente",
  "agentSessions.activitySubagents_many": "Executou {count} de subagentes",
  "agentSessions.activitySubagents_other": "Executou {count} subagentes",
  "agentSessions.activityTools_one": "Usou {count} ferramenta",
  "agentSessions.activityTools_many": "Usou {count} de ferramentas",
  "agentSessions.activityTools_other": "Usou {count} ferramentas",
  "agentSessions.activityThought_one": "Pensou {count} vez",
  "agentSessions.activityThought_many": "Pensou {count} de vezes",
  "agentSessions.activityThought_other": "Pensou {count} vezes",
  "agentSessions.activityThinking": "Pensando…",
  "agentSessions.activityFailed_one": "{count} com falha",
  "agentSessions.activityFailed_many": "{count} com falha",
  "agentSessions.activityFailed_other": "{count} com falha",
  "agentSessions.outputClipped_one": "{formatted} caractere cortado",
  "agentSessions.outputClipped_many": "{formatted} de caracteres cortados",
  "agentSessions.outputClipped_other": "{formatted} caracteres cortados",
  "agentSessions.showFullOutput": "Mostrar saída completa",
  "agentSessions.hideFullOutput": "Ocultar saída completa",
  "agentSessions.fullOutputNotRetained": "Saída completa não retida",
  "agentSessions.fullOutputLoading": "Carregando saída completa…",
  "agentSessions.fullOutputError":
    "Não foi possível carregar a saída completa.",
  "agentSessions.fullOutputCopy": "Copiar saída completa",
  "agentSessions.fullOutputCopied": "Saída completa copiada",
  "agentSessions.fullOutputCopyError":
    "Não foi possível copiar a saída completa",
  "agentSessions.conversationPartial":
    "Conversa carregada apenas parcialmente.",
  "agentSessions.liveStatus": "Status do agente",
  "agentSessions.scrollToBottom": "Rolar até a mais recente",
  "agentSessions.recentSessions": "Recentes",
  "agentSessions.sidebarEmpty": "Nenhuma sessão ainda",
  "agentSessions.sidebarLabel": "Sessões de agente",
  "agentSessions.sidebarSearch": "Pesquisar sessões",
  "agentSessions.sidebarSearchPlaceholder": "Pesquisar sessões…",
  "agentSessions.sidebarNoMatches": "Nenhuma sessão correspondente",
  "agentSessions.statusPhrase.prReady": "PR pronto",
  "agentSessions.statusPhrase.working": "Trabalhando…",
  "agentSessions.statusPhrase.waitingForSandbox":
    "Aguardando uma máquina de sandbox",
  "agentSessions.menuMore": "Mais ações",
  "agentSessions.openPr": "Abrir pull request",
  "agentSessions.connect": "Conectar",
  "agentSessions.openInZed": "Abrir no Zed",
  "agentSessions.openInZedHint":
    "Abre o /workspace do sandbox por SSH. Requer o editor Zed. Um sandbox fechado é iniciado quando você se conecta.",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "Copiar comando SSH",
  "agentSessions.sshCopied": "Comando SSH copiado",
  "agentSessions.sshCopyError": "Não foi possível copiar",
  "agentSessions.groupThoughtFor": "Pensou por {duration}",
  "agentSessions.terminalStatus.completed": "O agente terminou",
  "agentSessions.terminalStatus.failed": "A sessão terminou com um erro",
  "agentSessions.terminalStatus.canceled": "A sessão foi cancelada",
  "agentSessions.tagsLabel": "Tags",
  "agentSessions.filterByTag": "Mostrar sessões com a tag {tag}",
  "agentSessions.filterTagged": "Com a tag {tag}",
  "agentSessions.archive": "Arquivar",
  "agentSessions.unarchive": "Desarquivar",
  "agentSessions.archiveSuccess": "Sessão arquivada",
  "agentSessions.undoArchive": "Desfazer",
  "agentSessions.unarchiveSuccess": "Sessão desarquivada",
  "agentSessions.archivedBadge": "Arquivada",
  "agentSessions.startedFromSnapshot": "Iniciada a partir de snapshot",
  "agentSessions.startedFromSnapshotTitle":
    "O último turno começou a partir do build de ambiente {id}, com as etapas de configuração já executadas.",
  "agentSessions.delete": "Excluir",
  "agentSessions.deleting": "Excluindo…",
  "agentSessions.deleteSuccess": "Sessão excluída",
  "agentSessions.deleteConfirmTitle": "Excluir esta sessão?",
  "agentSessions.deleteConfirmBody":
    "O registro da sessão e a transcrição da conversa serão excluídos permanentemente. As branches enviadas e os pull requests no GitHub não são afetados. Esta ação não pode ser desfeita.",
  "agentSessions.deleteConfirmDismiss": "Manter sessão",
  "agentSessions.deleteConfirmProceed": "Excluir sessão",
  "agentSessions.colActions": "Ações",
  "agentSessions.filterActive": "Recentes",
  "agentSessions.filterArchived": "Arquivadas",
  "agentSessions.filterAll": "Todas",
  "agentSessions.loadMore": "Carregar mais",
  "agentSessions.loadingMore": "Carregando…",
  "agentSessions.attachFiles": "Anexar arquivos",
  "agentSessions.attachmentRemove": "Remover {name}",
  "agentSessions.attachmentTooLarge": "Maior que {max}",
  "agentSessions.attachmentTooMany": "Até {max} arquivos por mensagem",
  "agentSessions.attachmentDropHint": "Solte os arquivos para anexar",
  "agentSessions.sharedFileLabel": "Compartilhou um arquivo",
  "agentSessions.filesButton": "Arquivos",
  "agentSessions.filesTitle": "Arquivos da sessão",
  "agentSessions.filesDescription":
    "Arquivos que você anexou e arquivos que o agente compartilhou nesta sessão.",
  "agentSessions.filesEmpty":
    "Nenhum arquivo ainda. Anexe arquivos a uma mensagem ou peça ao agente que compartilhe um.",
  "agentSessions.filesError":
    "Não foi possível carregar os arquivos da sessão.",
  "agentSessions.filesColumnName": "Nome",
  "agentSessions.filesColumnFrom": "De",
  "agentSessions.filesColumnTurn": "Turno",
  "agentSessions.filesColumnSize": "Tamanho",
  "agentSessions.filesFromInput": "Você",
  "agentSessions.filesFromOutput": "Agente",
  "agentSessions.filesLoadMore": "Carregar mais",
  "agentSessions.attachmentsBlockSend":
    "Remova os arquivos que falharam no upload para enviar",
  "agentSessions.attachmentOpen": "Abrir {name}",
  "agentSessions.attachmentDownload": "Baixar {name}",
  "agentSessions.attachmentUnavailable": "Indisponível",
  "agentSessions.attachmentUploading": "Enviando, {percent}%",
  "agentSessions.attachmentReady": "Enviado",
  "agentSessions.attachmentHttpError": "Falha no upload (HTTP {status})",
  "agentSessions.attachmentNetworkError": "Falha no upload: erro de rede",
  "agentSessions.attachmentsUploading":
    "Aguardando o término do upload dos arquivos…",
  "agentSessions.spendWarningTitle":
    "Os gastos com o modelo do agente estão em {percent}% do limite deste mês",
  "agentSessions.spendWarningBody":
    "{used} de {cap} usados. As novas requisições ao modelo param no limite.",
  "agentSessions.spendWarningBodyCharge":
    "{used} de {cap} usados além dos créditos de faturamento. Os créditos de faturamento pagam primeiro; quando o gasto além deles chegar a {cap}, o cartão cadastrado é cobrado e as sessões continuam em execução. As novas requisições ao modelo só param se a cobrança falhar.",
  "agentSessions.spendWarningBodyCeiling":
    "{used} de {cap} usados além dos créditos de faturamento. Os créditos de faturamento pagam primeiro; as novas requisições ao modelo param quando o gasto além deles chegar a {cap}.",
  "agentSessions.spendReachedTitle.cap":
    "Limite mensal de gastos com o modelo do agente atingido",
  "agentSessions.spendReachedTitle.newWorkspace":
    "Limite de gastos de workspace novo atingido",
  "agentSessions.spendReachedTitle.locked":
    "Os gastos com o modelo do agente estão suspensos",
  "agentSessions.spendReachedBody.cap":
    "Este workspace usou {used} do limite mensal de {cap}, então não é possível iniciar novas sessões. Um administrador do workspace pode aumentar o limite, ou ele é redefinido no dia 1º (UTC).",
  "agentSessions.spendReachedBody.capMax":
    "Este workspace usou {used} do limite mensal de {cap}, o máximo que ele pode ter, então não é possível iniciar novas sessões. O limite é redefinido no dia 1º (UTC); {support} se precisar de um limite maior.",
  "agentSessions.spendReachedBody.newWorkspace":
    "Workspaces novos podem gastar até {cap} no modelo fornecido pelo bex até o primeiro pagamento bem-sucedido. O limite aumenta depois disso, ou é redefinido no dia 1º (UTC).",
  "agentSessions.spendReachedBody.locked":
    "Um pagamento falho ou contestado limita os gastos com o modelo do agente deste workspace a {cap}. Regularize o pagamento pendente em Faturamento e depois inicie uma nova sessão.",
  "agentSessions.spendIncreaseCap": "Aumentar limite",
  "agentSessions.spendGoToBilling": "Ir para Faturamento",
  "agentSessions.spendBalanceDueTitle": "Um pagamento falhou",
  "agentSessions.spendBalanceDueBody":
    "As sessões de agente no modelo fornecido pelo bex ficam pausadas até que a fatura pendente seja paga.",
  "agentSessions.spendReachedHiddenTitle":
    "Limite de gastos com o modelo do agente atingido",
  "agentSessions.spendReachedHiddenBody":
    "Este workspace atingiu o limite de gastos com o modelo do agente, então novas sessões com o modelo fornecido pela bex não podem começar. Peça a um administrador do workspace.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "Workspaces novos podem executar {limit} sessões de agente ao mesmo tempo no modelo fornecido pelo bex até o primeiro pagamento bem-sucedido. Aguarde uma sessão em execução terminar ou pare uma e tente novamente.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "Após um pagamento falho ou contestado, este workspace pode executar {limit} sessões de agente ao mesmo tempo no modelo fornecido pelo bex. Regularize o pagamento pendente em Faturamento para remover o limite.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "O limite de gastos deve ser maior que $0 e de no máximo $100.000.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "Um limite de gastos só se aplica a sessões no modelo fornecido pelo bex. Este workspace usa a própria chave de modelo, então remova o limite ou mude o workspace para o modelo do bex em Configurações → Agentes.",
  "agentSessions.spendLimitLabel": "Limite de gastos (USD)",
  "agentSessions.spendLimitPlaceholder": "Limite de gastos",
  "agentSessions.spendLimitHint":
    "Opcional. A sessão para quando os gastos com o modelo do bex chegam a este valor (mais de $0, no máximo $100.000).",
  "agentSessions.spendLimitInvalid":
    "Insira um valor maior que $0 e de no máximo $100.000, ou deixe em branco.",
  "agentSessions.failureSessionSpendLimitReached":
    "Esta sessão parou porque os gastos com o modelo atingiram o limite da sessão, de {limit}. Inicie uma nova sessão com um limite maior para continuar.",
  "agentSessions.spendNote": "Gastos com o modelo: {spent}",
  "agentSessions.spendNoteWithLimit":
    "Gastos com o modelo: {spent} do limite da sessão, de {limit}",
  "agentSessions.costNote":
    "Custo {total} · modelo {model}, computação {compute}",
  "agentSessions.costNoteWithLimit":
    "Custo {total} · modelo {model} do limite da sessão, de {limit}, computação {compute}",
  "agentSessions.resultTitle": "Resultado",
  "agentSessions.resultDraftTitle": "Resultado preliminar",
  "agentSessions.resultDraftHint":
    "Ainda não é final. O agente ainda pode alterá-lo.",
  "agentSessions.resultCopy": "Copiar JSON",
  "agentSessions.resultCopied": "Copiado",
  "agentSessions.failureSpendCapReached":
    "Este workspace atingiu o limite de gastos com o modelo do agente no mês. Um administrador pode aumentar o limite em Configurações → Agentes, ou ele é redefinido no dia 1º (UTC).",
  "agentSessions.failureRepoNotConnected":
    "As conexões do GitHub deste workspace não alcançam mais o repositório da sessão, então a bex não conseguiu cloná-lo. Conecte-o novamente em Configurações da conta → Integrações e tente de novo.",
  "agentSessions.failureStarterLostAccess":
    "Parou porque a pessoa que iniciou este turno não pode mais iniciar turnos do agente neste workspace. Um desenvolvedor ou administrador pode enviar uma mensagem para continuar.",
  "agentSessions.failureBalanceDue":
    "Um pagamento deste workspace falhou. Pague a fatura pendente em Faturamento e depois inicie uma nova sessão.",
  "agentSessions.failureProviderScheduleHint":
    "A próxima execução agendada da automação ocorrerá normalmente.",
  "agentSessions.failureLimitTitle": "O turno parou em um limite",
  "agentSessions.failureSetupTitle": "Falha na configuração do repositório",
  "agentSessions.failureSetupHint":
    "Uma etapa de configuração do ambiente deste repositório falhou, então o agente não iniciou e nenhum gasto com o modelo foi acumulado. Corrija a etapa em Configurações → Agentes → Ambientes de repositório e tente novamente.",
  "agentSessions.failureSetupAction": "Editar ambiente do repositório",
  "agentSessions.costTotal": "{amount} de custo do modelo",
  "agentSessions.costTotalAll": "{amount} de custo total",
  "agentSessions.costBreakdown": "Modelo {model} · computação {compute}",
  "agentSessions.costByo": "Cobrado pelo seu provedor",
  "agentSessions.costTitle": "Custo do modelo por turno",
  "agentSessions.costTurn": "Turno {turn}",
  "agentSessions.costSetup": "Antes do primeiro turno",
  "agentSessions.costTurnTokens":
    "{input} de entrada · {output} de saída · {cache} de cache (tokens)",
  "agentSessions.costTurnEstimated_one":
    "Inclui {count} solicitação interrompida, cobrada por estimativa",
  "agentSessions.costTurnEstimated_many":
    "Inclui {count} de solicitações interrompidas, cobradas por estimativa",
  "agentSessions.costTurnEstimated_other":
    "Inclui {count} solicitações interrompidas, cobradas por estimativa",
  "agentSessions.costPricing": "Cobrado ao custo do provedor do modelo + 30%.",
  "agentSessions.secretsButton": "Segredos",
  "agentSessions.secretsButtonCount_one": "Segredos ({count} anexado)",
  "agentSessions.secretsButtonCount_many": "Segredos ({count} de anexados)",
  "agentSessions.secretsButtonCount_other": "Segredos ({count} anexados)",
  "agentSessions.secretsTitle": "Segredos desta sessão",
  "agentSessions.secretsDescription":
    "O agente lê cada um como uma variável de ambiente. Os valores nunca são exibidos novamente e são ocultados na transcrição.",
  "agentSessions.secretsWorkspace": "Segredos do workspace",
  "agentSessions.secretsWorkspaceLoadFailed":
    "Não foi possível carregar os segredos do agente do workspace.",
  "agentSessions.secretsWorkspaceEmpty": "Nenhum segredo do workspace ainda.",
  "agentSessions.secretsManage": "Gerenciar nas configurações",
  "agentSessions.secretsInline": "Somente para esta sessão",
  "agentSessions.secretsRemove": "Remover {name}",
  "agentSessions.secretsNamePlaceholder": "NOME",
  "agentSessions.secretsNameLabel": "Nome do segredo",
  "agentSessions.secretsValuePlaceholder": "Valor",
  "agentSessions.secretsValueLabel": "Valor do segredo",
  "agentSessions.secretsAdd": "Adicionar",
  "agentSessions.secretsHint": "Excluído junto com a sessão.",
  "agentSessions.secretsFull": "Uma sessão aceita no máximo 20 segredos.",
  "agentSessions.secretsDuplicate":
    "Esta sessão já tem um segredo com esse nome.",
  "agentSessions.secretsScopeRepo": "Este repositório",
  "agentSessions.secretsScopeOtherRepo": "Somente em {repo}",
  "agentSessions.appliedSecretsTitle": "Segredos no último turno",
  "agentSessions.appliedSecretSource.inline": "esta sessão",
  "agentSessions.appliedSecretSource.explicit": "selecionado",
  "agentSessions.appliedSecretSource.repo": "repositório",
  "agentSessions.appliedSecretSource.workspace": "workspace",
  "agentSessions.metaSecrets_one": "{count} segredo",
  "agentSessions.metaSecrets_many": "{count} de segredos",
  "agentSessions.metaSecrets_other": "{count} segredos",
  "agentSessions.skillsButton": "Skills",
  "agentSessions.skillsButtonCount_one": "Skills ({count} escolhida)",
  "agentSessions.skillsButtonCount_many": "Skills ({count} de escolhidas)",
  "agentSessions.skillsButtonCount_other": "Skills ({count} escolhidas)",
  "agentSessions.skillsTitle": "Skills para este turno",
  "agentSessions.skillsDescription":
    "O agente segue cada skill escolhida. As skills ativadas ele também pode aplicar por conta própria.",
  "agentSessions.skillsLoadFailed":
    "Não foi possível carregar as skills do workspace.",
  "agentSessions.skillsEmpty": "Nenhuma skill neste workspace ainda.",
  "agentSessions.skillsManage": "Gerenciar skills",
  "agentSessions.skillsArgumentsLabel": "Argumentos de {name}",
  "agentSessions.skillsArgumentsPlaceholder": "Argumentos (opcional)",
  "agentSessions.skillsArgumentsInvalid":
    "Os argumentos ocupam uma linha, de até 4 KiB.",
  "agentSessions.skillsFull": "Um turno pode usar no máximo 5 skills.",
  "agentSessions.skillsHint": "Os argumentos preenchem $ARGUMENTS na skill.",
  "agentSessions.skillsRemove": "Remover {name}",
  "agentSessions.turnSkills": "Skills usadas neste turno",
  "agentSessions.turnOrigins": "O que direcionou este turno",
  "agentSessions.turnOriginReview": "Direcionado por uma revisão de @{author}",
  "agentSessions.turnOriginReviewAnonymous":
    "Direcionado por uma revisão do PR",
  "agentSessions.turnOriginComment":
    "Direcionado por um comentário de @{author} no PR",
  "agentSessions.turnOriginCommentAnonymous":
    "Direcionado por um comentário no PR",
  "agentSessions.turnOriginCiFailure":
    "Direcionado por uma execução de CI com falha",
  "agentSessions.turnOriginCiFailureOnBase":
    "Direcionado por uma execução de CI com falha; algumas verificações também falham em {base}, não por causa desta alteração",
  "agentSessions.turnOriginsStart": "O que iniciou esta sessão",
  "agentSessions.turnOriginStartComment":
    "Iniciada pelo comentário de @{author}",
  "agentSessions.turnOriginStartCommentAnonymous":
    "Iniciada por um comentário no PR",
  "agentSessions.lineage.childSessions": "Sessões filhas",
  "agentSessions.lineage.childCardTitle": "Criou uma sessão",
  "agentSessions.lineage.agentsPanel": "Agentes",
  "agentSessions.lineage.viewSession": "Ver sessão",
  "agentSessions.lineage.parentSession": "Sessão pai",
  "agentSessions.lineage.collapsePanel": "Recolher o painel Agentes",
  "agentSessions.lineage.expandPanel": "Expandir o painel Agentes",
  "agentSessions.lineage.collapseChildren": "Ocultar sessões filhas",
  "agentSessions.lineage.expandChildren": "Mostrar sessões filhas",
  "agentSessions.lineage.status.working": "Trabalhando",
  "agentSessions.lineage.status.done": "Concluída",
  "agentSessions.lineage.status.failed": "Com falha",
  "agentSessions.lineage.status.canceled": "Cancelada",
  "agentSessions.sidebarMine": "Minhas",
  "agentSessions.sidebarEveryone": "Todos",
  "agentSessions.sidebarOwnerFilter": "Sessões de quem",
  "agentSessions.sidebarEmptyMine":
    "Nenhuma sessão iniciada por você. As sessões mais antigas estão em Todos.",
  "agentSessions.startedByPerson": "Iniciada por {name}",
  "agentSessions.startedForPerson": "para {name}",
  "agentSessions.editTags": "Editar tags",
  "agentSessions.editTagsTitle": "Editar tags",
  "agentSessions.editTagsDescription":
    "As tags substituem as tags atuais da sessão. Separe-as com vírgulas ou espaços; deixe vazio para limpar.",
  "agentSessions.editTagsHint":
    "Até 20 tags: letras minúsculas, dígitos, dois-pontos, sublinhado ou hífen.",
  "agentSessions.editTagsSave": "Salvar tags",
  "agentSessions.editTagsSaved": "Tags salvas",
  "agentSessions.settings": "Configurações",
  "agentSessions.settingsTitle": "Configurações da sessão",
  "agentSessions.settingsDescription":
    "O que se aplica a esta sessão enquanto ela é executada. Somente um administrador do workspace pode alterar isso.",
  "agentSessions.settingsGithubCliHint":
    "Desativado desliga o gh para esta sessão e as sessões que ela inicia a partir da próxima chamada ao gh. Ativado ou Herdar devolve o gh a partir do próximo turno da sessão.",
  "agentSessions.settingsSave": "Salvar configurações",
  "agentSessions.settingsSaved": "Configurações salvas",
  "agentSessions.terminalButton": "Terminal",
  "agentSessions.terminalTitle": "Terminal",
  "agentSessions.terminalDescription":
    "Um shell no sandbox desta sessão, em /workspace. Abri-lo inicia um sandbox que foi fechado.",
  "agentSessions.terminalConnecting": "Conectando ao sandbox…",
  "agentSessions.terminalStarting": "Iniciando o sandbox…",
  "agentSessions.terminalStartingDetail":
    "O shell abre assim que o sandbox estiver ativo, normalmente em menos de um minuto.",
  "agentSessions.terminalStillStarting":
    "Ainda iniciando o sandbox ({elapsed}). O shell abre assim que ele estiver ativo.",
  "agentSessions.terminalConnected": "Conectado",
  "agentSessions.terminalClosed": "Sessão encerrada",
  "agentSessions.terminalErrorStatus": "Erro de conexão",
  "agentSessions.terminalEnded": "Sessão finalizada",
  "agentSessions.terminalReconnect": "Reconectar",
  "agentSessions.terminalErrorGeneric":
    "Não foi possível abrir um shell no sandbox.",
  "agentSessions.terminalUnavailable":
    "O terminal no navegador não está habilitado nesta plataforma. Use Conectar para abrir o sandbox por SSH.",
  "agentSessions.terminalCanceled":
    "Esta sessão foi cancelada, então não há sandbox para abrir.",
  "agentSessions.terminalArchived":
    "Esta sessão está arquivada e seu sandbox foi fechado. Desarquive-a para abrir o Terminal.",
  "agentSessions.terminalCannotStart":
    "Esta sessão não está em execução e seu sandbox foi fechado. Para iniciá-la de novo, envie uma mensagem à sessão e depois abra o Terminal novamente.",
  "agentSessions.terminalStartRefused": "O sandbox não pôde iniciar: {reason}",
  "agentSessions.terminalEndRevoked": "Seu acesso a esta sessão terminou.",
  "agentSessions.terminalEndSandboxGone":
    "O sandbox parou. Reconecte para iniciá-lo de novo.",
  "agentSessions.terminalEndTimeout":
    "O Terminal atingiu o limite de tempo. Reconecte para continuar trabalhando.",
  "agentSessions.terminalEndUnverified":
    "Não foi possível verificar seu acesso novamente, então o Terminal foi fechado. Reconecte para tentar de novo.",
  "agentSessions.terminalEndNoSandbox":
    "O sandbox não iniciou. Reconecte para tentar de novo.",
  "agentSessions.terminalEndWakeTimeout":
    "O sandbox não iniciou a tempo. Reconecte para tentar de novo.",
  "agentSessions.terminalSandboxClosed":
    "O sandbox desta sessão foi fechado. Inicie-o para abrir um shell.",
  "agentSessions.terminalStartSandbox": "Iniciar o sandbox",
};

export default ptAgentSessions;
