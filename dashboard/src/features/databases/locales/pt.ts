const ptDatabases: Record<string, string> = {
  "databases.resourceType": "Banco de dados",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "Disponível",
  "databases.statusCreating": "Criando",
  "databases.statusRecovering": "Recuperação em andamento",
  "databases.statusRecoveryFailed": "Falha na recuperação",
  "databases.statusRestarting": "Reiniciando",
  "databases.statusUpgrading": "Atualizando",
  "databases.statusUnavailable": "Indisponível",
  "databases.statusSuspended": "Suspenso",
  "databases.statusUnknown": "Desconhecido",
  "databases.actionsMenu": "Ações para {name}",
  "databases.deleteConfirmTitle": "Excluir {name}?",
  "databases.deleteConfirmBody":
    "Esta ação não pode ser desfeita. Tem certeza de que deseja excluir esta instância do Postgres?",
  "databases.deleteConfirmPrompt": "Digite {phrase} abaixo para confirmar.",
  "databases.deleteCancel": "Cancelar",
  "databases.deleteConfirm": "Excluir banco de dados",
  "databases.deleteSuccess": "Excluindo {name}…",
  "databases.deleteError": "Não foi possível excluir {name}. Tente novamente.",
  "databases.createTitle": "Novo Postgres",
  "databases.createDescription":
    "Provisione uma instância gerenciada do PostgreSQL.",
  "databases.fieldName": "Nome",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "Banco de dados",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "Usuário",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "“{name}” é reservado pelo PostgreSQL. Escolha outro nome.",
  "databases.fieldRoleReservedForDatadog":
    "“{name}” é reservado para o monitoramento do Datadog. Escolha outro nome.",
  "databases.fieldRoleReservedByPlatform":
    "“{name}” é reservado pela plataforma. Escolha outro nome.",
  "databases.fieldPhysicalNameError":
    "Use até 63 letras minúsculas, dígitos e sublinhados; comece com uma letra ou sublinhado.",
  "databases.fieldPlan": "Plano de computação",
  "databases.fieldVersion": "Versão do PostgreSQL",
  "databases.fieldDisk": "Armazenamento",
  "databases.fieldDiskFixed":
    "Este plano inclui um disco fixo de {size} GB. Escolha um plano maior para definir o armazenamento.",
  "databases.fieldDiskError":
    "Informe um número inteiro entre {min} e {max} GB.",
  "databases.fieldPublic": "Acesso público",
  "databases.fieldPublicHint":
    "Aceita conexões com credenciais válidas de qualquer endereço IP até você restringi-las em Rede.",
  "databases.fieldPublicHintOff":
    "As conexões externas estão bloqueadas. Serviços na rede privada ainda podem se conectar.",
  "databases.monthlyTotalTitle": "Total mensal",
  "databases.monthlyTotalDescription":
    "Os bancos de dados são cobrados proporcionalmente por segundo.",
  "databases.monthlyTotalCompute": "Computação",
  "databases.monthlyTotalStorageInstances": "{size} GB (x{instances})",
  "databases.createStorageFigure": "{size} GB de armazenamento",
  "databases.fieldHighAvailability": "Alta disponibilidade",
  "databases.fieldHighAvailabilityHint":
    "Execute um standby em outro nó que assume se o primário falhar. O standby é cobrado como o primário.",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} não oferece alta disponibilidade. Escolha um plano com pelo menos 1 CPU.",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} não oferece escalonamento automático de disco. Escolha um plano pago.",
  "databases.createCancel": "Cancelar",
  "databases.createSubmit": "Criar banco de dados",
  "databases.createSuccess": "Criando {name}…",
  "databases.createError": "Não foi possível criar {name}. Tente novamente.",
  "databases.capLimitTitle": "Limite de Postgres atingido",
  "databases.capLimitUpgrade": "Fazer upgrade do plano",
  "databases.metaTitle": "Geral",
  "databases.statusReasonClusterFailed":
    "O cluster do banco de dados rejeitou sua configuração, então a alteração mais recente não pôde ser aplicada.",
  "databases.statusReasonClusterReadFailed":
    "Não foi possível ler o estado do cluster do banco de dados.",
  "databases.statusReasonNetworkPolicyFailed":
    "Não foi possível aplicar a política de rede do banco de dados.",
  "databases.statusReasonDiskAutoscalingFailed":
    "Não foi possível aplicar o escalonamento automático de disco.",
  "databases.statusReasonExportFailed":
    "Não foi possível iniciar uma exportação do banco de dados.",
  "databases.statusReasonPoolerFailed":
    "Não foi possível provisionar o pooler de conexões.",
  "databases.statusReasonExtensionsFailed":
    "Não foi possível instalar as extensões gerenciadas do banco de dados, então ele ainda não está disponível.",
  "databases.statusReasonPostUpgradeBackupFailed":
    "Não foi possível fazer o backup após a atualização de versão.",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "A atualização de versão principal falhou; o banco de dados permanece na versão atual.",
  "databases.statusReasonStorageShrinkRejected":
    "O armazenamento do Postgres só cresce: o disco não pode ficar abaixo dos {size} GB alocados.",
  "databases.statusReasonRecoveryUnavailable":
    "O banco de dados não pode ser restaurado: nenhum armazenamento de backup está configurado.",
  "databases.statusReasonRecoveryFailed":
    "Não foi possível restaurar o backup do banco de dados de origem, então este banco de dados nunca ficou disponível. Exclua-o e inicie uma nova recuperação.",
  "databases.statusReasonBackupStoreUnavailable":
    "Não foi possível configurar o armazenamento de backup do banco de dados.",
  "databases.statusReasonScheduledBackupFailed":
    "Não foi possível agendar o backup diário.",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "Não foi possível remover o agendamento do backup diário.",
  "databases.metaStatus": "Status",
  "databases.metaPlan": "Plano de computação",
  "databases.metaVersion": "Versão",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "O banco de dados e as réplicas ficarão temporariamente indisponíveis durante a atualização.",
  "databases.versionUpgradeConfirm": "Atualizar para o PostgreSQL {version}",
  "databases.versionUpgradeAccepted":
    "Iniciando a atualização para o PostgreSQL {version}",
  "databases.versionUpgradeError":
    "Não foi possível iniciar a atualização do PostgreSQL. Tente novamente.",
  "databases.versionUpgradeDowntimeDetail":
    "Isso costuma levar menos de uma hora. O banco de dados e as réplicas ficarão indisponíveis até a atualização terminar.",
  "databases.versionUpgradeHeading": "Atualizações de versão do Postgres",
  "databases.versionUpgradeCurrent": "Versão atual: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "Este banco de dados já executa a versão mais recente compatível do PostgreSQL.",
  "databases.versionUpgradeStepsTitle": "Etapas para atualizar",
  "databases.versionUpgradeStepsDocs":
    "{docs} para mais detalhes sobre a atualização.",
  "databases.versionUpgradeDocsLink": "Consulte a documentação",
  "databases.versionUpgradeChangesTitle":
    "A atualização faz estas alterações no seu banco de dados, que não podem ser desfeitas:",
  "databases.versionUpgradeChangePitr":
    "A recuperação a um ponto no tempo recomeça a partir da atualização: o banco de dados não pode ser recuperado para um momento anterior a ela.",
  "databases.versionUpgradeChangeExtensions":
    "As extensões instaladas são atualizadas com ALTER EXTENSION UPDATE.",
  "databases.versionUpgradeChangeNoDowngrade":
    "O banco de dados não pode voltar ao PostgreSQL {version}.",
  "databases.versionUpgradeBlockedTitle": "Extensões bloqueiam a atualização",
  "databases.versionUpgradeBlockedBody":
    "Um banco de dados com estas extensões ativadas não pode ser atualizado. Remova-as primeiro (DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "Etapas da atualização",
  "databases.versionUpgradeCloneStep":
    "Atualize um clone deste banco de dados (recomendado)",
  "databases.versionUpgradeCloneBody":
    "Faça uma atualização de teste em uma cópia descartável para confirmar que ela é concluída com sucesso.",
  "databases.versionUpgradeCloneBilling":
    "Os clones são cobrados como qualquer outro banco de dados com as mesmas especificações. Lembre-se de excluir o clone quando terminar os testes.",
  "databases.versionUpgradeCloneAction": "Clonar este banco de dados",
  "databases.versionUpgradeClonePitr":
    "Você poderá clonar o banco de dados quando a recuperação a um ponto no tempo estiver pronta.",
  "databases.versionUpgradeCloneCreated":
    "Um banco de dados clonado foi criado: {name}.",
  "databases.versionUpgradeCloneView": "Ver o clone do Postgres",
  "databases.versionUpgradeCloneError":
    "Não foi possível criar o clone. Tente novamente.",
  "databases.versionUpgradeThisStep": "Atualize este banco de dados",
  "databases.versionUpgradeRunning": "Atualizando...",
  "databases.versionUpgradeNotReady":
    "A atualização ficará disponível quando o banco de dados estiver disponível e a recuperação a um ponto no tempo estiver inicializada.",
  "databases.versionUpgradeReleaseNotes": "Ler as notas da versão",
  "databases.versionUpgradeStatusLabel": "Status e logs da atualização",
  "databases.versionUpgradeStateInProgress": "em andamento",
  "databases.versionUpgradeStateSucceeded": "concluída",
  "databases.versionUpgradeStateFailed": "falhou",
  "databases.versionUpgradeLogsEmpty":
    "Os logs que correspondem aos seus parâmetros de busca aparecerão aqui.",
  "databases.versionUpgradeLogsEmptyRunning":
    "Os logs que correspondem aos seus parâmetros de busca aparecerão aqui. Pode levar alguns minutos para os logs aparecerem depois que a atualização começar.",
  "databases.versionUpgradeLastAttempt": "Última tentativa de atualização",
  "databases.versionUpgradeSucceededTitle": "Atualização concluída",
  "databases.versionUpgradeSucceededBody":
    "Seu banco de dados foi atualizado para o Postgres {version}.",
  "databases.versionUpgradeFailedTitle": "A atualização falhou",
  "databases.versionUpgradeFailedBannerTitle": "A atualização falhou.",
  "databases.versionUpgradeFailedBody":
    "Seu banco de dados continua na versão atual. Revise os logs da atualização, resolva o problema e tente novamente.",
  "databases.versionUpgradeDismiss": "Dispensar o erro",
  "databases.versionUpgradeDismissError":
    "Não foi possível dispensar o erro. Tente novamente.",
  "databases.versionUpgradeAvailableTitle":
    "O PostgreSQL {version} está disponível.",
  "databases.versionUpgradeAvailableBody":
    "Atualize para ter mais desempenho e recursos adicionais.",
  "databases.versionUpgradeViewOptions": "Ver opções de atualização",
  "databases.versionUpgradeAvailableDismiss": "Dispensar",
  "databases.versionUpgradeLink": "Atualizar versão",
  "databases.versionUpgradeViewLink": "Ver atualização",
  "databases.versionUpgradeReviewLink": "Revisar detalhes da versão",
  "databases.versionUpgradeCloneOf":
    "Este banco de dados é um clone de {name}.",
  "databases.versionUpgradeCloneOfBody":
    "Os clones são cobrados como qualquer outro banco de dados com as mesmas especificações. Lembre-se de excluir este clone quando terminar os testes.",
  "databases.versionUpgradeDeleteClone": "Excluir este clone",
  "databases.versionUpgradeGoToOriginal": "Ir para o banco de dados original",
  "databases.metaDatabaseName": "Banco de dados",
  "databases.metaDatabaseUser": "Usuário",
  "databases.metaStorage": "Armazenamento",
  "databases.diskAutoscalingLabel": "Escalonamento automático de disco",
  "databases.diskAutoscalingSize": "{current} GB atuais · {cap} GB no máximo",
  "databases.diskAutoscalingHint":
    "Com 90% de uso, o armazenamento cresce 50%, arredondado para cima em múltiplos de 5 GB. Os aumentos são permanentes e limitados a um a cada 6 horas.",
  "databases.diskAutoscalingCurrentSize": "{current} GB atuais",
  "databases.diskAutoscalingPlanUnsupported":
    "Este plano não oferece escalonamento automático de disco. Uma configuração existente pode ser desativada.",
  "databases.diskAutoscalingEnabled":
    "Escalonamento automático de disco ativado.",
  "databases.diskAutoscalingDisabled":
    "Escalonamento automático de disco desativado.",
  "databases.diskAutoscalingError":
    "Não foi possível atualizar o escalonamento automático de disco. Tente novamente.",
  "databases.metaHighAvailability": "Alta disponibilidade",
  "databases.metaPublic": "Acesso público",
  "databases.metaExternalHost": "Host externo",
  "databases.metaCreated": "Criado",
  "databases.metaExpires": "Expira",
  "databases.expirySoon":
    "Este banco de dados gratuito expira em {expiresAt} e depois deixa de atender.",
  "databases.expiryExpired":
    "Este banco de dados gratuito expirou e está suspenso. Ele e seus dados serão excluídos em {deleteAt}.",
  "databases.expiryUpgrade": "Fazer upgrade para um plano pago",
  "databases.expiryHintSoon": "Expira em breve",
  "databases.expiryHintExpired": "Expirado",
  "databases.statusReasonFreeExpired":
    "Este banco de dados gratuito expirou. Faça upgrade para um plano pago para restaurá-lo.",
  "databases.statusReasonStorageFull":
    "Este banco de dados excedeu o limite de armazenamento e foi suspenso para evitar perda de dados. Retome-o e depois aumente o armazenamento dele em até 30 minutos; caso contrário, ele será suspenso novamente.",
  "databases.statusReasonStorageFullUnavailable":
    "Este banco de dados ficou sem armazenamento e não consegue iniciar. Aumente o armazenamento dele; caso contrário, ele será suspenso para evitar perda de dados.",
  "databases.yes": "Sim",
  "databases.no": "Não",
  "databases.connTitle": "Conexões",
  "databases.connDescription":
    "Strings de conexão e a senha do banco de dados. Reveladas somente quando você pedir — nunca exibidas automaticamente.",
  "databases.connReveal": "Revelar informações de conexão",
  "databases.connHide": "Ocultar informações de conexão",
  "databases.connLogicalReplicationTitle": "Replicação lógica",
  "databases.connLogicalReplicationBody":
    "Desativada por padrão. Em um workspace Pro ou superior, um banco de dados com pelo menos 10 GB de armazenamento pode publicar suas alterações para assinantes dentro ou fora do bex. Para ativá-la, {support} informando o ID deste banco de dados, a credencial com que os assinantes se conectam, os esquemas que eles leem e se todas as tabelas devem ser publicadas. Depois, crie publicações com CREATE PUBLICATION … FOR TABLE como usuário deste banco de dados e conecte os assinantes à URL externa, nunca à do pooler. Ele também pode assinar outro banco de dados dentro ou fora do bex: solicite da mesma forma informando a credencial que cria as assinaturas e execute CREATE SUBSCRIPTION quando as tabelas existirem (um assinante precisa do PostgreSQL 16 ou posterior, então atualize antes um banco de dados mais antigo).",
  "databases.logicalReplicationRequestSubject":
    "Ativar a replicação lógica para {id}",
  "databases.logicalReplicationRequestBody":
    "Por favor, ative a replicação lógica neste banco de dados.\n\nID do banco de dados: {id}\nPublicador, assinante ou ambos:\nPapel com que os assinantes se conectam (ou que cria as assinaturas):\nEsquemas que os assinantes leem:\nPublicar todas as tabelas? (sim ou não; se não, quais):\n",
  "databases.connPassword": "Senha",
  "databases.connShowPassword": "Mostrar senha",
  "databases.connHidePassword": "Ocultar senha",
  "databases.connInternal": "String de conexão interna",
  "databases.connExternal": "String de conexão externa",
  "databases.connReplicaInternal":
    "String de conexão interna, réplica de leitura {name}",
  "databases.connReplicaExternal":
    "String de conexão externa, réplica de leitura {name}",
  "databases.connPsql": "Comando psql",
  "databases.connCaLabel": "Certificado CA do servidor",
  "databases.connCaDownload": "Baixar certificado CA",
  "databases.connCaHelp":
    "As conexões externas verificam o certificado deste banco de dados com a CA privada do servidor (sslmode=verify-full continua obrigatório). Baixe {file} e aponte seu cliente para o arquivo salvo — para o comando psql ou a string de conexão externa, use este prefixo:",
  "databases.connCaSnippet":
    "Exemplo de prefixo de ambiente apontando para a CA baixada",
  "databases.connCertPendingTitle":
    "O certificado publicamente confiável está sendo emitido",
  "databases.connCertPendingBody":
    "Um certificado publicamente confiável está sendo emitido (geralmente leva alguns minutos). Até lá, conecte-se com a CA abaixo ou com sslmode=require. Depois de emitido, a URL externa não precisa de CA, como no Render; oculte e revele novamente para atualizar.",
  "databases.connCertFailedTitle":
    "O certificado publicamente confiável ainda não foi emitido",
  "databases.connCertFailedBody":
    "A emissão do certificado publicamente confiável deste banco de dados falhou, e o bex tenta novamente de forma automática. Enquanto isso, o caminho da CA funciona: conecte-se com a CA abaixo ou com sslmode=require.",
  "databases.connErrorTitle":
    "Não foi possível carregar as informações de conexão",
  "databases.connErrorBody":
    "O banco de dados pode ainda estar sendo provisionado, ou você pode não ter permissão para ver suas credenciais.",
  "databases.copied": "Copiado para a área de transferência",
  "databases.copyError": "Não foi possível copiar para a área de transferência",
  "databases.loading": "Carregando…",
  "databases.dangerDelete": "Excluir banco de dados",
  "databases.dangerRestart": "Reiniciar banco de dados",
  "databases.dangerSuspend": "Suspender banco de dados",
  "databases.dangerResume": "Retomar banco de dados",
  "databases.actionSuspend": "Suspender",
  "databases.actionResume": "Retomar",
  "databases.actionRestart": "Reiniciar",
  "databases.suspendConfirmBody":
    "Tem certeza de que deseja suspender este banco de dados?",
  "databases.suspendConfirmDetail":
    "Confirme que deseja suspender {name}. A computação é interrompida e o banco de dados fica inacessível, mas os dados são preservados. Retome-o quando quiser para trazê-lo de volta.",
  "databases.suspendConfirmReplicas_one":
    "Esta ação também suspenderá a réplica de leitura associada.",
  "databases.suspendConfirmReplicas_many":
    "Esta ação também suspenderá as réplicas de leitura associadas.",
  "databases.suspendConfirmReplicas_other":
    "Esta ação também suspenderá as réplicas de leitura associadas.",
  "databases.restartConfirmTitle": "Reiniciar {name}?",
  "databases.restartConfirmBody":
    "O primário será reiniciado. As conexões caem brevemente até ele voltar.",
  "databases.toastSuspendSuccess": "Suspendendo {name}…",
  "databases.toastResumeSuccess": "Retomando {name}…",
  "databases.toastRestartSuccess": "Reiniciando {name}…",
  "databases.toastLifecycleError":
    "Não foi possível concluir a ação em {name}. Tente novamente.",
  "databases.recoveryDescription":
    "Recuperação point-in-time e backups. A restauração sempre cria um novo banco de dados — este nunca é modificado.",
  "databases.recoveryDisabled":
    "Os backups não estão ativados neste plano, então a recuperação não está disponível. Faça upgrade para um plano com backups para ativar a recuperação point-in-time.",
  "databases.recoveryStoreUnavailable":
    "Os backups não estão disponíveis porque o armazenamento de backups deste banco de dados não pôde ser configurado, então a recuperação não está disponível no momento.",
  "databases.recoveryUnavailable":
    "Não foi possível ler as informações de recuperação. Tente novamente.",
  "databases.recoveryEarliest": "Ponto de restauração mais antigo",
  "databases.recoveryWindowRange":
    "Você pode restaurar qualquer momento desde então até dez minutos atrás.",
  "databases.recoveryWindowNotEstablished": "Ainda não estabelecido",
  "databases.recoveryRestore": "Restaurar em nova instância",
  "databases.recoveryRestoreUnavailable":
    "A restauração fica disponível quando o primeiro ponto de recuperação for estabelecido.",
  "databases.recoveryCreateExport": "Criar exportação",
  "databases.recoveryBackups": "Backups",
  "databases.recoveryNoBackups": "Nenhum backup ainda.",
  "databases.recoveryBackupStatusPending": "Pendente",
  "databases.recoveryBackupStatusRunning": "Em execução",
  "databases.recoveryBackupStatusCompleted": "Concluído",
  "databases.recoveryBackupStatusFailed": "Falhou",
  "databases.recoveryExportScope":
    "Uma exportação contém somente o banco de dados {database}. Outros bancos de dados criados nesta instância não são incluídos.",
  "databases.recoveryExports": "Exportações",
  "databases.recoveryNoExports": "Nenhuma exportação ainda.",
  "databases.recoveryDownloadExport": "Baixar",
  "databases.recoveryDownloadUnavailable":
    "Esta exportação não está mais disponível para download.",
  "databases.recoveryDownloadError":
    "Não foi possível obter o link de download. Tente novamente.",
  "databases.recoveryExportInProgress": "Já há uma exportação em andamento.",
  "databases.recoveryExportSuspended":
    "Este banco de dados está suspenso. Retome-o para criar uma exportação.",
  "databases.recoveryExportNotAvailable":
    "O banco de dados precisa estar disponível para criar uma exportação.",
  "databases.recoveryExportTooLarge":
    "As exportações estão desativadas para bancos de dados que excedem 1 TB de disco usado.",
  "databases.recoveryExportPreparing":
    "A exportação ainda está sendo preparada.",
  "databases.recoveryExportExpired":
    "Esta exportação expirou e seu artefato foi removido.",
  "databases.recoveryExportUnavailable":
    "Esta exportação não está disponível para download.",
  "databases.recoveryExportFailure": "Falha na exportação: {reason}",
  "databases.recoveryExportStatusCreated": "Criada",
  "databases.recoveryExportStatusRunning": "Em execução",
  "databases.recoveryExportStatusAvailable": "Disponível",
  "databases.recoveryExportStatusFailed": "Falhou",
  "databases.recoveryExportStatusExpiring": "Expirando",
  "databases.recoveryExportStatusExpired": "Expirada",
  "databases.recoveryRestoreTitle": "Restaurar em um novo banco de dados",
  "databases.recoveryRestoreBody":
    "Provisione um novo banco de dados restaurado a partir dos backups deste. A origem não é alterada.",
  "databases.recoveryRestoreName": "Nome do novo banco de dados",
  "databases.recoveryRestoreTime": "Ponto no tempo (opcional)",
  "databases.recoveryRestoreTimeHint":
    "Deixe em branco para restaurar o ponto mais recente disponível.",
  "databases.recoveryRestoreTimeZone":
    "Os horários estão no seu fuso horário local ({zone}).",
  "databases.recoveryRestoreTimeOutOfWindow":
    "Escolha um horário entre o ponto de restauração mais antigo e dez minutos atrás.",
  "databases.recoveryRetentionWindow_one":
    "No plano {plan}, você pode restaurar qualquer momento do último {count} dia.",
  "databases.recoveryRetentionWindow_many":
    "No plano {plan}, você pode restaurar qualquer momento dos últimos {count} de dias.",
  "databases.recoveryRetentionWindow_other":
    "No plano {plan}, você pode restaurar qualquer momento dos últimos {count} dias.",
  "databases.recoveryRetentionUpgrade_one": "{plan} mantém {count} dia.",
  "databases.recoveryRetentionUpgrade_many": "{plan} mantém {count} de dias.",
  "databases.recoveryRetentionUpgrade_other": "{plan} mantém {count} dias.",
  "databases.recoveryRestoreConfirm": "Iniciar recuperação",
  "databases.recoveryCopySettings": "Copiar as configurações existentes?",
  "databases.recoveryCopySettingsYes": "Sim",
  "databases.recoveryCopySettingsYesHint":
    "O novo banco de dados usa o plano e o ambiente deste banco de dados.",
  "databases.recoveryCopySettingsNo": "Não",
  "databases.recoveryCopySettingsNoHint":
    "Escolha um plano e um ambiente para o novo banco de dados.",
  "databases.recoveryAllowListCopied":
    "A lista de IPs permitidos é sempre copiada deste banco de dados.",
  "databases.recoveryCustomize": "Personalizar recuperação",
  "databases.recoveryCustomizeBody":
    "Escolha o plano e o ambiente do novo banco de dados. Planos abaixo do plano deste banco de dados não são oferecidos.",
  "databases.recoveryCustomizePlan": "Plano",
  "databases.recoveryCustomizeEnvironmentPick": "Escolha um ambiente",
  "databases.recoveryCustomizeProjectPick": "Escolha um projeto",
  "databases.recoveryCustomizeBack": "Voltar",
  "databases.recoveryCustomizeSourceUnavailable":
    "Não foi possível ler as configurações deste banco de dados.",
  "databases.recoveryExportStarted": "Exportação iniciada.",
  "databases.recoveryExportError":
    "Não foi possível iniciar a exportação. Tente novamente.",
  "databases.recoveryRestoreStarted": "Restaurando em {name}…",
  "databases.recoveryRestoreError":
    "Não foi possível restaurar. Tente novamente.",
  "databases.credentialsTitle": "Rotação de credenciais",
  "databases.credentialsDescription":
    "Crie novas {credentials} e exclua as antigas quando estiver pronto.",
  "databases.credentialsDescriptionLink": "credenciais padrão",
  "databases.credentialsUnusableTitle": "Credenciais",
  "databases.credentialsUntilReady":
    "Indisponível até que o banco de dados esteja pronto",
  "databases.credentialsUnread":
    "Não foi possível carregar estas credenciais. Atualize a página para tentar novamente.",
  "databases.networkingTitle": "Rede",
  "databases.accessAllowListHint":
    "Salvar regras CIDR ativa o acesso externo para os IPs de origem correspondentes. Salvar uma lista vazia bloqueia as conexões externas. O acesso interno não muda. As regras também valem para consultas pelo servidor MCP: uma consulta recusada informa o endereço a adicionar.",
  "databases.accessAllowListInternalOnly":
    "As conexões externas estão desativadas. Salve uma ou mais regras de IP para ativar o acesso.",
  "databases.accessAllowListEmpty":
    "Nenhuma regra de IP. Salve uma lista vazia para bloquear as conexões externas.",
  "databases.accessAllowListAdd": "Adicionar",
  "databases.accessAllowListDescription": "Descrição (opcional)",
  "databases.accessAllowListCIDR": "Novo bloco CIDR",
  "databases.accessAllowListCIDRRule": "Bloco CIDR da regra {number}",
  "databases.accessAllowListDescriptionLabel": "Descrição da nova regra",
  "databases.accessAllowListDescriptionRule": "Descrição da regra {number}",
  "databases.accessAllowListRemove": "Remover {cidr}",
  "databases.accessAllowListMoveUp": "Mover {cidr} para cima",
  "databases.accessAllowListMoveDown": "Mover {cidr} para baixo",
  "databases.accessAllowListInvalid":
    "Informe blocos CIDR IPv4 ou IPv6 válidos e únicos.",
  "databases.accessAllowListSave": "Salvar lista de permissões",
  "databases.accessAllowListSaved": "Lista de permissões atualizada.",
  "databases.accessAllowListError":
    "Não foi possível salvar a lista de permissões. Tente novamente.",
  "databases.accessCredentialDefault": "Padrão",
  "databases.accessCredentialAdd": "Nova credencial padrão",
  "databases.accessCredentialName": "Nome de usuário",
  "databases.accessCredentialNamePlaceholder":
    "gerado aleatoriamente, se não for informado",
  "databases.accessCredentialNameTooLong":
    "O nome de usuário não pode ter mais de {max} caracteres.",
  "databases.accessCredentialNameInvalid":
    "Use apenas letras minúsculas, dígitos e sublinhados; comece com uma letra ou sublinhado.",
  "databases.accessCredentialNameTaken": "O nome de usuário já existe.",
  "databases.accessCredentialCreateTitle": "Nova credencial padrão",
  "databases.accessCredentialCreateWarning":
    "Os serviços gerenciados por Blueprint que usam a string de conexão deste banco de dados passarão a usar a nova credencial padrão após a próxima sincronização do Blueprint.",
  "databases.accessCredentialCreateBody":
    "Dê à sua credencial um nome de usuário único, como {example}. Isso é opcional.",
  "databases.accessCredentialCreateConfirm": "Criar credencial",
  "databases.accessCredentialDelete": "Excluir {name}",
  "databases.accessCredentialDeleteBody": "Esta credencial será {deleted}.",
  "databases.accessCredentialDeleteBodyDeleted": "excluída permanentemente",
  "databases.accessCredentialDeleteImpact":
    "Os serviços que usam esta credencial podem não conseguir se conectar ao seu banco de dados e sofrer interrupções.",
  "databases.credentialOpenConnections": "Conexões abertas",
  "databases.credentialCreated": "Criada",
  "databases.credentialPasswordDefault":
    "Você encontra esta senha na seção {section}.",
  "databases.credentialPasswordOther": "Esta senha não pode ser exibida.",
  "databases.accessCredentialError":
    "Não foi possível criar esta credencial. Atualize e tente novamente.",
  "databases.accessCredentialDeleted": "Revogação solicitada para {name}.",
  "databases.accessCredentialDeleteError":
    "Não foi possível excluir a credencial {name}. Atualize e tente novamente.",
  "databases.connPooledInternal": "Conexão interna em pool",
  "databases.poolerPlanUnsupported":
    "Este plano não oferece pool de conexões. Escolha um plano compatível antes de ativar um pooler.",
  "databases.connPooledExternal": "Conexão externa em pool",
  "databases.connPooledReplicaInternal":
    "Conexão interna em pool, réplica de leitura {name}",
  "databases.connPooledReplicaExternal":
    "Conexão externa em pool, réplica de leitura {name}",
  "databases.connPoolerStarting":
    "O pool de conexões está iniciando. Quando o PgBouncer estiver pronto, revele as informações de conexão novamente para obter as strings de conexão em pool.",
  "databases.poolerToggleLabel": "Pool de conexões",
  "databases.poolerHint":
    "Execute um pool de conexões (PgBouncer) ao lado da sua instância. As strings de conexão em pool ficam em Conexões.",
  "databases.poolerEnableBody":
    "As conexões diretas não são afetadas, e os clientes existentes continuam usando-as até você mudá-los para uma string de conexão em pool. As strings de conexão em pool aparecem em Conexões quando o PgBouncer estiver pronto.",
  "databases.poolerDisableBody":
    "As conexões diretas não são afetadas. As strings de conexão em pool deixam de funcionar, então mude antes para uma string de conexão direta qualquer cliente que as use.",
  "databases.poolerEnableConfirm": "Ativar pool de conexões",
  "databases.poolerDisableConfirm": "Desativar pool de conexões",
  "databases.poolerEnableSuccess":
    "O pool de conexões está sendo ativado para {name}.",
  "databases.poolerDisableSuccess":
    "O pool de conexões está sendo desativado para {name}.",
  "databases.poolerEnableError":
    "Não foi possível ativar o pool de conexões para {name}.",
  "databases.poolerDisableError":
    "Não foi possível desativar o pool de conexões para {name}.",
  "databases.haTitle": "Alta disponibilidade",
  "databases.haDescription":
    "Cluster replicado com failover automático. Quando ativada, um standby assume se o primário ficar indisponível por 30 segundos.",
  "databases.haStatus": "Status",
  "databases.haEnabled": "Ativada",
  "databases.haDisabled": "Desativada",
  "databases.haFailover": "Acionar failover",
  "databases.haFailoverConfirmTitle": "Acionar failover em {name}?",
  "databases.haFailoverConfirmBody":
    "Isso promove um standby a primário. As conexões caem brevemente durante a troca. Um failover com o primário saudável quase nunca perde dados, mas alterações feitas no primário nos últimos segundos antes do failover podem ser perdidas.",
  "databases.haFailoverCancel": "Cancelar",
  "databases.haFailoverConfirm": "Acionar failover",
  "databases.haFailoverSuccess": "Failover acionado em {name}.",
  "databases.haFailoverError":
    "Não foi possível acionar o failover em {name}. Tente novamente.",
  "databases.haReadReplicas": "Réplicas de leitura",
  "databases.haReadReplicasEmpty": "Nenhuma réplica de leitura nomeada.",
  "databases.haReplicaInternal": "Interna",
  "databases.haReplicaExternal": "Externa",
  "databases.haAddReplica": "Adicionar réplica de leitura",
  "databases.haAddReplicaTitle": "Adicionar uma réplica de leitura",
  "databases.haAddReplicaBody":
    "Uma réplica de leitura é uma instância separada, cobrada à parte, que recebe dados do primário por streaming e atende consultas somente leitura em seu próprio endereço.",
  "databases.haReplicaNameLabel": "Nome",
  "databases.haReplicaNameHint":
    "Letras minúsculas, dígitos e hifens, até {max} caracteres. Faz parte do hostname da réplica.",
  "databases.haReplicaNameInvalid":
    "Use de 1 a {max} letras minúsculas, dígitos ou hifens, começando e terminando com uma letra ou dígito.",
  "databases.haReplicaNameDuplicate":
    "Este banco de dados já tem uma réplica de leitura chamada {name}.",
  "databases.haAddReplicaSubmit": "Adicionar réplica",
  "databases.haAddReplicaSuccess":
    "A réplica de leitura {name} está sendo criada.",
  "databases.haAddReplicaError":
    "Não foi possível adicionar a réplica de leitura {name}.",
  "databases.haRemoveReplica": "Remover",
  "databases.haRemoveReplicaTitle": "Remover a réplica de leitura {name}?",
  "databases.haRemoveReplicaBody":
    "A instância dela é excluída e suas strings de conexão deixam de funcionar. O primário não é afetado.",
  "databases.haRemoveReplicaConfirm": "Remover réplica",
  "databases.haRemoveReplicaSuccess":
    "A réplica de leitura {name} está sendo removida.",
  "databases.haRemoveReplicaError":
    "Não foi possível remover a réplica de leitura {name}.",
  "databases.haReplicaPlanUnsupported":
    "Réplicas de leitura não estão disponíveis no plano deste banco de dados.",
  "databases.haReplicaLimitReached":
    "Este banco de dados atingiu o máximo de {max} réplicas de leitura.",
  "databases.haReplicaStorageTooSmall":
    "Réplicas de leitura precisam de pelo menos {min} GB de armazenamento; este banco de dados tem {current} GB.",
  "databases.haNotEnabled":
    "A alta disponibilidade não está ativada para este banco de dados.",
  "databases.haPlanUnsupported":
    "A alta disponibilidade exige um plano com pelo menos 1 CPU. O plano deste banco de dados não a oferece.",
  "databases.haToggleLabel": "Alta disponibilidade",
  "databases.haStarting":
    "Um standby está iniciando em outro nó. O failover fica disponível quando ele estiver pronto.",
  "databases.haStopping":
    "A alta disponibilidade está sendo desativada. O standby está sendo removido.",
  "databases.haEnableTitle": "Ativar a alta disponibilidade em {name}?",
  "databases.haEnableBody":
    "Ativar HA exige reiniciar o banco de dados. Seu banco de dados ficará indisponível temporariamente (geralmente por menos de cinco minutos). Depois, o standby roda no mesmo centro de dados do primário, em outro nó. Ele tem o mesmo plano de computação e armazenamento do primário, assume automaticamente se o primário ficar indisponível por 30 segundos e é cobrado como o primário.",
  "databases.haEnablePrice": "O standby adiciona {price}.",
  "databases.haEnableConfirm": "Ativar HA",
  "databases.haDisableTitle": "Desativar a alta disponibilidade em {name}?",
  "databases.haDisableBody":
    "O standby é removido. Se o primário falhar, o banco de dados fica indisponível até se recuperar.",
  "databases.haDisableConfirm": "Desativar alta disponibilidade",
  "databases.haEnableSuccess":
    "A alta disponibilidade está sendo ativada em {name}.",
  "databases.haDisableSuccess":
    "A alta disponibilidade está sendo desativada em {name}.",
  "databases.haEnableError":
    "Não foi possível ativar a alta disponibilidade em {name}.",
  "databases.haDisableError":
    "Não foi possível desativar a alta disponibilidade em {name}.",
  "databases.planPickerHAUnsupported":
    "{name} não oferece alta disponibilidade (exige pelo menos 1 CPU). Desative primeiro a alta disponibilidade.",
  "databases.planPickerStorageUnsupported":
    "{name} permite até {max} GB de armazenamento. Este banco de dados tem {current} GB, que não podem ser reduzidos. Escolha um plano com armazenamento suficiente.",
  "databases.planPickerReplicasUnsupported":
    "Limite de réplicas de leitura para {name}: {max}. Este banco de dados tem {current}.",
  "databases.planPickerAutoscalingUnsupported":
    "{name} não oferece escalonamento automático de disco. Desative primeiro o escalonamento automático de disco.",
  "databases.planPickerPoolerUnsupported":
    "{name} não oferece pool de conexões. Desative primeiro o pooler.",
  "databases.planTitle": "Plano de computação",
  "databases.planDescription":
    "Altere o plano de computação. Um banco de dados sem standby reinicia para aplicar a mudança e fica indisponível por um ou dois minutos. Seus dados são mantidos.",
  "databases.planPickerSave": "Salvar",
  "databases.planPickerCancel": "Cancelar",
  "databases.reviewComputeLead":
    "Revise suas seleções de computação e armazenamento.",
  "databases.reviewStorageLead": "Revise sua seleção de armazenamento.",
  "databases.reviewEditHighAvailability": "Editar alta disponibilidade",
  "databases.reviewReplicaCount_one": "{count} réplica",
  "databases.reviewReplicaCount_many": "{count} de réplicas",
  "databases.reviewReplicaCount_other": "{count} réplicas",
  "databases.reviewStorageInstances_one": "{size} GB (x{count} instância)",
  "databases.reviewStorageInstances_many": "{size} GB (x{count} de instâncias)",
  "databases.reviewStorageInstances_other": "{size} GB (x{count} instâncias)",
  "databases.reviewUnavailableSeconds":
    "Seu banco de dados ficará indisponível por alguns segundos durante a atualização.",
  "databases.reviewUnavailableMinutes":
    "Seu banco de dados ficará indisponível por alguns minutos durante a atualização.",
  "databases.reviewUnavailableReplicasSeconds":
    "Seu banco de dados e suas réplicas ficarão indisponíveis por alguns segundos durante a atualização.",
  "databases.reviewUnavailableReplicasMinutes":
    "Seu banco de dados e suas réplicas ficarão indisponíveis por alguns minutos durante a atualização.",
  "databases.reviewUpdateCompute": "Atualizar computação",
  "databases.reviewUpdateStorage": "Atualizar armazenamento",
  "databases.planPickerSuccess": "Atualizando o plano para {name}…",
  "databases.planPickerError":
    "Não foi possível atualizar o plano. Tente novamente.",
  "databases.storageTitle": "Armazenamento",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "Bancos de dados gratuitos têm armazenamento fixo. Faça upgrade para um plano pago para adicionar armazenamento.",
  "databases.storageAlmostFull":
    "Seu banco de dados está quase cheio. Isso pode causar erros de leitura ou gravação no banco de dados e impedir backups automáticos. Considere liberar espaço no banco de dados ou {action}.",
  "databases.storageAlmostFullIncrease": "aumentar o armazenamento dele",
  "databases.storageAlmostFullUpgrade":
    "fazer upgrade para um plano de computação com mais armazenamento",
  "databases.storageAlmostFullSupport":
    "{support} para criar um plano de computação personalizado",
  "databases.storageFullUpgrade":
    "fazer upgrade para um plano pago e aumentar o armazenamento dele",
  "databases.storageFullTitle": "Banco de dados suspenso: armazenamento cheio",
  "databases.storageFullSuspended":
    "Seu banco de dados excedeu o limite de armazenamento e foi suspenso para evitar perda de dados. Clique em {resume} no fim desta página. Depois, você tem 30 minutos para {action}; caso contrário, ele será suspenso novamente.",
  "databases.storageFullUnavailableTitle":
    "Banco de dados indisponível: armazenamento cheio",
  "databases.storageFullUnavailable":
    "Seu banco de dados ficou sem armazenamento e não consegue iniciar. Para que ele não seja suspenso, você precisa {action}.",
  "databases.recoveryFailedTitle": "A recuperação falhou",
  "databases.recoveryFailedDelete":
    "{delete} fica no fim desta página. O banco de dados de origem e seus backups não mudam.",
  "databases.storageEdit": "Editar",
  "databases.storageEditAria": "Editar armazenamento",
  "databases.storageEditTitle": "Editar armazenamento de {name}",
  "databases.storageEditBody":
    "Informe qualquer múltiplo de {step} GB maior que os {current} GB atuais. O armazenamento não pode ser reduzido depois de aumentar.",
  "databases.storageEditLabel": "Armazenamento (GB)",
  "databases.storageCooldownLead":
    "O armazenamento foi aumentado recentemente e pode aumentar novamente",
  "databases.storageEditStep": "Informe um múltiplo inteiro de {step} GB.",
  "databases.storageEditNotGreater":
    "Informe mais que os {current} GB atuais. O armazenamento não pode ser reduzido.",
  "databases.storageEditTooLarge":
    "{name} permite até {max} GB de armazenamento.",
  "databases.storageEditSave": "Salvar",
  "databases.storageEditSuccess": "Aumentando o armazenamento para {size} GB…",
  "databases.storageEditError":
    "Não foi possível atualizar o armazenamento. Tente novamente.",
  "databases.nameEdit": "Editar nome do banco de dados",
  "databases.nameDescription":
    "Altere o nome de exibição. O ID do banco de dados e todos os detalhes de conexão permanecem os mesmos.",
  "databases.nameSuccess": "Banco de dados renomeado para {name}.",
  "databases.nameError":
    "Não foi possível renomear o banco de dados. Tente novamente.",
  "databases.nameConflict":
    "Já existe um banco de dados com esse nome neste workspace.",
  "databases.nameInvalid":
    "Informe um nome de até 100 caracteres, sem quebras de linha ou caracteres de controle.",
  "databases.replicaNameDescription":
    "Um nome exclusivo para o seu banco de dados.",
  "databases.replicaNameConflict":
    "Já existe uma réplica de leitura com esse nome neste Postgres.",
  "databases.insightsTitle": "Insights",
  "databases.insightsDescription":
    "Introspecção ao vivo de processos, desempenho de consultas, armazenamento e configuração.",
  "databases.insightsRefresh": "Atualizar insights",
  "databases.insightsUnavailable":
    "Indisponível — não foi possível ler estes dados.",
  "databases.insightsSuspended":
    "Este banco de dados está suspenso. Retome-o para ver seus insights.",
  "databases.insightsCreating":
    "Este banco de dados ainda está sendo criado. Os insights aparecem quando ele estiver Disponível.",
  "databases.insightsRecovering":
    "Este banco de dados ainda está sendo recuperado. Os insights aparecem quando ele estiver Disponível.",
  "databases.insightsRecoveryFailed":
    "A recuperação deste banco de dados falhou, então ele não tem insights. Exclua-o e inicie uma nova recuperação a partir do banco de dados de origem.",
  "databases.insightsUpgrading":
    "Uma atualização offline do PostgreSQL está em andamento. Os insights voltam quando o banco de dados estiver Disponível.",
  "databases.insightsRestarting":
    "Este banco de dados está reiniciando. Os insights aparecem quando ele estiver Disponível.",
  "databases.insightsSizeTitle": "Armazenamento",
  "databases.insightsNoSizes": "Ainda não há dados de tamanho.",
  "databases.insightsProcessesTitle": "Processos ativos",
  "databases.insightsNoProcesses": "Nenhum processo ativo.",
  "databases.insightsTopQueriesTitle": "Principais consultas",
  "databases.insightsNoTopQueries":
    "Nenhuma consulta ainda. As instruções executadas pelo seu aplicativo e pelo console SQL aparecerão aqui.",
  "databases.insightsQueryHidden": "Oculto",
  "databases.insightsMaskedNote":
    "Algumas linhas pertencem a outras roles do banco de dados, então o PostgreSQL oculta o SQL delas nesta visão. Todo o resto da linha é real.",
  "databases.insightsTableScansTitle": "Varreduras de tabela",
  "databases.insightsNoTableScans":
    "Ainda não há tabelas de usuário com estatísticas de varredura.",
  "databases.insightsParamsDeclaredValue": "Valor declarado",
  "databases.insightsParamsObservedValue": "Configuração observada",
  "databases.insightsParamsObservedHint":
    "Configuração ao vivo; isso não confirma que o valor solicitado foi aplicado.",
  "databases.insightsParamsNotObserved":
    "A substituição solicitada não foi observada. Ela pode estar pendente ou ser inválida.",
  "databases.insightsParamsObservationUnavailable":
    "Não é possível verificar esta substituição agora.",
  "databases.insightsParamsTitle": "Substituições de parâmetros",
  "databases.insightsParamsDescription":
    "Configurações que este banco de dados declarou antes de as substituições de parâmetros serem descontinuadas. Elas ainda se aplicam, mas não podem mais ser alteradas aqui; defina padrões de sessão com ALTER DATABASE … SET no console SQL.",
  "databases.insightsEffectiveParamsTitle": "Parâmetros fora do padrão",
  "databases.insightsEffectiveParamsDescription":
    "Todas as configurações atualmente em vigor que não estão no padrão, inclusive as gerenciadas pela plataforma. Somente leitura.",
  "databases.insightsNoParams": "Todos os parâmetros estão nos valores padrão.",
  "databases.insightsColTable": "Tabela",
  "databases.insightsColRelation": "Tabela ou índice",
  "databases.insightsIndexOn": "índice em {table}",
  "databases.insightsColSize": "Tamanho",
  "databases.insightsColUser": "Usuário",
  "databases.insightsColState": "Estado",
  "databases.insightsColDuration": "Duração",
  "databases.insightsColQuery": "Consulta",
  "databases.insightsColCalls": "Chamadas",
  "databases.insightsColTotalTime": "Tempo total",
  "databases.insightsColMeanTime": "Tempo médio",
  "databases.insightsColSeqScans": "Varreduras seq.",
  "databases.insightsColIdxScans": "Varreduras de índice",
  "databases.insightsColLiveRows": "Linhas ativas",
  "databases.insightsColParam": "Parâmetro",
  "databases.insightsColSetting": "Configuração",
  "databases.insightsColSource": "Origem",
  "databases.sqlTitle": "Console SQL",
  "databases.sqlDescription":
    "Execute uma única instrução SQL neste banco de dados. Os resultados são limitados a 500 linhas e as consultas expiram após 10 segundos.",
  "databases.sqlEditorLabel": "Consulta SQL",
  "databases.sqlShortcut": "Pressione Ctrl+Enter ou ⌘+Enter para executar",
  "databases.sqlCreating":
    "Este banco de dados ainda está sendo criado. O SQL é executado quando ele estiver Disponível; sua consulta e o histórico são mantidos.",
  "databases.sqlRecovering":
    "Este banco de dados ainda está sendo recuperado. O SQL é executado quando ele estiver Disponível; sua consulta e o histórico são mantidos.",
  "databases.sqlRecoveryFailed":
    "A recuperação deste banco de dados falhou, então ele não pode executar SQL. Exclua-o e inicie uma nova recuperação a partir do banco de dados de origem.",
  "databases.sqlUpgrading":
    "Uma atualização offline do PostgreSQL está em andamento. O SQL volta a ser executado quando o banco de dados estiver Disponível; sua consulta e o histórico são mantidos.",
  "databases.sqlRestarting":
    "Este banco de dados está reiniciando. Aguarde até ele estar Disponível para executar SQL; sua consulta e o histórico são mantidos.",
  "databases.sqlSuspended":
    "Este banco de dados está suspenso. Retome-o para executar SQL; sua consulta e o histórico são mantidos.",
  "databases.sqlRun": "Executar consulta",
  "databases.sqlRunning": "Executando…",
  "databases.sqlUnknownError":
    "Não foi possível executar a consulta. Tente novamente.",
  "databases.sqlReturnedRows_one": "{count} linha retornada",
  "databases.sqlReturnedRows_many": "{count} de linhas retornadas",
  "databases.sqlReturnedRows_other": "{count} linhas retornadas",
  "databases.sqlAffectedRows_one": "{count} linha afetada",
  "databases.sqlAffectedRows_many": "{count} de linhas afetadas",
  "databases.sqlAffectedRows_other": "{count} linhas afetadas",
  "databases.sqlTruncated": "Resultado limitado a {limit} linhas",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL (sem valor)",
  "databases.sqlNoRows": "A consulta não retornou nenhuma linha.",
  "databases.sqlPrevious": "Anterior",
  "databases.sqlNext": "Próxima",
  "databases.sqlPage": "Página {page} de {pages}",
  "databases.sqlHistory": "Histórico de consultas",
  "databases.sqlClearHistory": "Limpar",
  "databases.sqlNoHistory":
    "As consultas executadas nesta sessão do navegador aparecem aqui.",
  "databases.sqlConfirmTitle":
    "Executar uma instrução que pode modificar dados?",
  "databases.sqlConfirmDescription":
    "Esta instrução não é reconhecida como somente leitura. Ela pode alterar ou excluir dados do banco de dados e não pode ser desfeita pelo bex.",
  "databases.sqlConfirmCancel": "Cancelar",
  "databases.sqlConfirmRun": "Executar instrução",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "Informações",
  "databases.navLogs": "Logs",
  "databases.navMetrics": "Métricas",
  "databases.navPlan": "Plano",
  "databases.navApps": "Apps",
  "databases.navRecovery": "Recuperação",
  "databases.logsRangeLabel": "Intervalo de tempo",
  "databases.logsLoading": "Carregando logs do banco de dados…",
  "databases.logsEmptyTitle": "Nenhum log do banco de dados ainda",
  "databases.logsEmptyBody":
    "A saída do Postgres neste intervalo de tempo aparecerá aqui.",
  "databases.fieldNameDescription":
    "Um nome único para sua instância Postgres.",
  "databases.fieldDatabaseNameDescription":
    "O dbname do Postgres, definido apenas na criação. Deixe em branco para gerar um.",
  "databases.fieldDatabaseUserDescription":
    "O usuário do Postgres dono do banco de dados, definido apenas na criação. Deixe em branco para gerar um.",
  "databases.fieldPlanDescription":
    "Defina a RAM e a CPU do seu banco de dados. Você pode alterar a computação depois.",
  "databases.planPaymentAddTitle": "Adicione uma forma de pagamento",
  "databases.planPaymentUpdateTitle": "Atualize sua forma de pagamento",
  "databases.planPaymentAddToUpgradeTitle":
    "Adicione uma forma de pagamento para fazer upgrade",
  "databases.planPaymentUpdateToUpgradeTitle":
    "Atualize sua forma de pagamento para fazer upgrade",
  "databases.planPaymentHeldMessage":
    "Este banco de dados continua suspenso até que seu workspace tenha um cartão válido.",
  "databases.planPaymentInvalidMessage":
    "O cartão do seu workspace não é válido.",
  "databases.planPaymentResumeMessage":
    "Fazer upgrade retoma este banco de dados.",
  "databases.planPaymentAddCard": "Adicionar cartão",
  "databases.planPaymentUpdateCard": "Atualizar cartão",
  "databases.planPickerAddCardAndSave": "Adicionar cartão e salvar",
  "databases.planPickerUpdateCardAndSave": "Atualizar cartão e salvar",
  "databases.planCardStepAddTitle": "Adicione um cartão para fazer upgrade",
  "databases.planCardStepUpdateTitle": "Atualize seu cartão para fazer upgrade",
  "databases.planCardStepDescription":
    "{name} é um plano pago. Em seguida, você vai revisar o novo preço.",
  "databases.planCardStepWaiting":
    "Conclua na nova aba. A revisão abre aqui assim que seu cartão for salvo.",
  "databases.planPickerFree":
    "Bancos de dados gratuitos expiram após 30 dias e são destinados a testes e prototipagem.",
  "databases.fieldDiskDescription":
    "A capacidade do seu banco de dados, em GB. Você pode aumentá-la depois, mas não reduzi-la.",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription":
    "A versão principal do PostgreSQL que o banco de dados executa.",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "Implante um app de administração como serviço web no ambiente deste banco de dados, conectado a ele pela rede privada.",
  "databases.adminAppsErrorTitle": "Não foi possível carregar os apps",
  "databases.adminAppsErrorBody":
    "Algo deu errado ao carregar os apps deste banco de dados. Tente novamente em instantes.",
  "databases.adminAppPgAdminDescription":
    "Administração geral do PostgreSQL. Gerencie schemas, tabelas e índices. Execute consultas avulsas e veja seus planos de consulta.",
  "databases.adminAppPgHeroDescription":
    "Um painel de desempenho para o seu banco de dados. Monitore o uso de recursos, analise conexões ativas e inspecione consultas recentes para identificar gargalos.",
  "databases.adminAppDocs": "Ler a documentação",
  "databases.adminAppDeploy": "Implantar app",
  "databases.adminAppOpen": "Abrir app",
  "databases.adminAppManage": "Gerenciar",
  "databases.adminAppDialogTitle": "Criar um app {app}",
  "databases.adminAppDialogDescription":
    "Isso implantará um novo serviço web no mesmo ambiente do seu banco de dados. Você pode configurá-lo como qualquer outro serviço web.",
  "databases.adminAppAuthentication": "Autenticação",
  "databases.adminAppAuthenticationHint":
    "Geramos automaticamente um nome de usuário e uma senha para a sua instância do {app}. Você pode personalizá-los abaixo.",
  "databases.adminAppUsername": "Nome de usuário",
  "databases.adminAppPassword": "Senha",
  "databases.adminAppShow": "Mostrar {field}",
  "databases.adminAppHide": "Ocultar {field}",
  "databases.adminAppMonthlyCharges": "Cobranças mensais",
  "databases.adminAppMonthlyChargesHint":
    "Instâncias de serviço web são cobradas proporcionalmente por segundo. As cobranças abaixo refletem apenas as do {app}.",
  "databases.adminAppBillingStarter": "Serviço web - instância Starter",
  "databases.adminAppBillingFree": "Serviço web - instância Free",
  "databases.adminAppBillingDisk": "Disco - {size} GB",
  "databases.adminAppBillingPrice": "${usd} / mês",
  "databases.adminAppDeploySubmit": "Implantar {app}",
  "databases.adminAppDeployed": "{app} implantado em {service}.",
  "databases.adminAppDeployError":
    "Não foi possível criar o app. Tentar novamente?",
  "databases.adminAppPaymentRequired":
    "Adicione um método de pagamento a este workspace para implantar o {app}.",
  "databases.adminAppErrorTitle": "Erro",
  "databases.connectInternalTitle": "URL interna do banco de dados",
  "databases.connectExternalTitle": "URL externa do banco de dados",
  "databases.connectCliTitle": "Comando PSQL",
  "databases.connectCertPendingBody":
    "Um certificado publicamente confiável está sendo emitido (geralmente leva alguns minutos). Até lá, conecte-se com a CA do cartão {link} em Informações ou com sslmode=require. Depois de emitido, a URL externa não precisa de CA, como no Render; abra Conectar novamente para atualizar.",
  "databases.connectCertFailedBody":
    "A emissão do certificado publicamente confiável deste banco de dados falhou, e o bex tenta novamente de forma automática. Enquanto isso, o caminho da CA funciona: conecte-se com a CA do cartão {link} em Informações ou com sslmode=require.",
  "databases.datadogKeyLabel": "Chave de API do Datadog",
  "databases.datadogKeyHelp":
    "A chave de API usada para enviar métricas ao Datadog. Defini-la ativa o monitoramento do Datadog.",
  "databases.datadogSiteLabel": "Região do Datadog",
  "databases.datadogSiteHelp":
    "A chave de região usada para enviar métricas ao Datadog.",
  "databases.datadogSiteDefault": "{site} (padrão)",
  "databases.datadogRecoveryHint":
    "Deixe vazio para copiar a chave de API e a região do Datadog deste banco de dados.",
  "databases.datadogConfigured": "Configurada",
  "databases.datadogNotConfigured": "Não configurada",
  "databases.datadogAddTitle": "Adicionar chave de API do Datadog",
  "databases.datadogAddBody":
    "Ativar a integração com o Datadog fornece mais métricas sobre o host e o disco das instâncias do Postgres.",
  "databases.datadogReadDocs": "Ler a documentação",
  "databases.datadogKeyRequired": "Uma chave de API é obrigatória",
  "databases.datadogKeyTooLong":
    "datadogAPIKey deve ter no máximo {max} caracteres",
  "databases.datadogAddErrorTitle": "Erro:",
  "databases.datadogAddError":
    "Ocorreu um erro ao adicionar a chave de API do Datadog.",
  "databases.datadogAddWarning":
    "Ativar o Datadog exige reiniciar sua instância do Postgres e causará um breve tempo de inatividade. As réplicas também serão reiniciadas.",
  "databases.datadogAddSubmit": "Ativar Datadog",
  "databases.datadogRemoveTitle": "Remover chave de API do Datadog",
  "databases.datadogRemoveBody": "Remover a chave de API do Datadog {restart}.",
  "databases.datadogRemoveRestart": "reiniciará o banco de dados",
  "databases.datadogRemoved": "Chave de API do Datadog removida.",
  "databases.datadogRemoveError":
    "Ocorreu um erro ao remover a chave de API do Datadog.",
  "databases.replicaPrimary": "Primário",
  "databases.replicaPoolTooltip":
    "As réplicas espelham a configuração do banco de dados primário. Altere o primário para alterar esta réplica.",
  "databases.replicaInstanceTitle": "Instância Postgres",
  "databases.replicaComputePlan": "Plano de computação",
  "databases.replicaComputePlanNote":
    "As réplicas seguem o plano de computação do banco de dados primário. Para fazer upgrade de uma réplica, faça upgrade do primário.",
  "databases.replicaPlanNotice":
    "As réplicas seguem o plano do banco de dados primário. Para fazer upgrade do plano de uma réplica, {link}.",
  "databases.replicaPlanNoticeLink": "faça upgrade do plano do primário",
  "databases.replicaRecoveryNotice":
    "Os backups são feitos apenas para bancos de dados primários.",
  "databases.replicaDelete": "Excluir réplica",
  "databases.replicaDeleteTitle": "Excluir a réplica de leitura {name}?",
  "databases.replicaRestart": "Reiniciar réplica",
  "databases.replicaRestartBody":
    "Sua réplica ficará indisponível por alguns minutos enquanto reinicia.",
};

export default ptDatabases;
