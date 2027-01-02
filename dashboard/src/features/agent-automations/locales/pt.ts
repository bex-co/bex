const ptAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "Automações",
  "agentAutomations.detailTitle": "Automação",
  "agentAutomations.pageDescription":
    "Inicie uma sessão de agente em um agendamento. Cada execução usa a tarefa e as configurações que você salvar aqui.",
  "agentAutomations.create": "Criar automação",
  "agentAutomations.createTitle": "Criar automação",
  "agentAutomations.editTitle": "Editar automação",
  "agentAutomations.createSubmit": "Criar automação",
  "agentAutomations.editSubmit": "Salvar alterações",
  "agentAutomations.createDenied":
    "Somente membros com a função de desenvolvedor ou superior podem criar automações.",
  "agentAutomations.backToList": "Voltar para automações",
  "agentAutomations.backToAutomation": "Voltar para a automação",
  "agentAutomations.tabMine": "Minhas",
  "agentAutomations.tabAll": "Todas",
  "agentAutomations.emptyMineTitle": "Você ainda não tem automações",
  "agentAutomations.emptyAllTitle": "Este workspace ainda não tem automações",
  "agentAutomations.emptyBody":
    "Uma automação inicia uma sessão de agente em um agendamento, como todo dia útil às 09:00, com a tarefa, o repositório e os limites que você escolher.",
  "agentAutomations.loadMore": "Carregar mais",
  "agentAutomations.loadFailed": "Não foi possível carregar as automações.",
  "agentAutomations.retry": "Tentar novamente",
  "agentAutomations.forbidden":
    "Somente membros com a função de desenvolvedor ou superior podem usar automações.",
  "agentAutomations.notFound": "Esta automação não existe ou foi excluída.",
  "agentAutomations.noTrigger": "Sem agendamento",
  "agentAutomations.nextRun": "Próxima execução",
  "agentAutomations.lastRun": "Última execução",
  "agentAutomations.neverRun": "nunca",
  "agentAutomations.lastSession": "Ver sessão",
  "agentAutomations.pauseLabel": "Pausar {name}",
  "agentAutomations.resumeLabel": "Retomar {name}",
  "agentAutomations.pausedBadge": "Pausada",
  "agentAutomations.ended": "Encerrada",
  "agentAutomations.active": "Ativa",
  "agentAutomations.paused.repeated_failures": "Pausada: falhas repetidas",
  "agentAutomations.paused.creator_lost_access":
    "Pausada: o criador perdeu o acesso",
  "agentAutomations.paused.template_invalid": "Pausada: modelo inválido",
  "agentAutomations.paused.app_disconnected":
    "Pausada: aplicativo conectado desconectado",
  "agentAutomations.paused.unknown": "Pausada pela plataforma",
  "agentAutomations.pausedExplain.repeated_failures":
    "Esta automação foi pausada após {failures} execuções com falha seguidas. Confira o histórico de execuções, corrija a causa e depois retome-a.",
  "agentAutomations.pausedExplain.creator_lost_access":
    "O membro que criou esta automação não tem mais acesso para iniciar sessões. Um administrador do workspace pode assumi-la, o que a retoma.",
  "agentAutomations.pausedExplain.template_invalid":
    "O modelo de sessão não passa mais na validação, por exemplo porque um segredo ou uma configuração de modelo mudou. Quem a criou pode editá-la e depois retomá-la.",
  "agentAutomations.pausedExplain.app_disconnected":
    "O aplicativo conectado que criou ou alterou por último esta automação foi desconectado. Confira o que ela executa e retome-a para manter a programação.",
  "agentAutomations.pausedExplain.unknown":
    "A plataforma pausou esta automação. Retome-a quando a causa for corrigida.",
  "agentAutomations.pausedToast": "{name} pausada.",
  "agentAutomations.resumedToast": "{name} retomada.",
  "agentAutomations.resumeTimePast":
    "Não é possível retomar {name}: o horário definido para a execução já passou. Edite-a, escolha outro horário e depois retome-a.",
  "agentAutomations.resumeEnded":
    "Não é possível retomar {name}: não resta nenhuma execução antes da data de término do agendamento. Edite-a, escolha uma data de término posterior e depois retome-a.",
  "agentAutomations.runStartedToast": "{name} iniciou uma sessão.",
  "agentAutomations.runSettledToast": "{name} executada: {outcome}.",
  "agentAutomations.tookOverToast": "Agora você é o proprietário de {name}.",
  "agentAutomations.deletedToast": "{name} excluída.",
  "agentAutomations.createdToast": "{name} criada.",
  "agentAutomations.updatedToast": "{name} salva.",
  "agentAutomations.actionFailed": "Isso não funcionou. Tente novamente.",
  "agentAutomations.saveFailed":
    "Não foi possível salvar a automação. Tente novamente.",
  "agentAutomations.actionsLabel": "Ações da automação",
  "agentAutomations.runNow": "Executar agora",
  "agentAutomations.runNowPausedHint":
    "Retome esta automação antes de executá-la.",
  "agentAutomations.pause": "Pausar",
  "agentAutomations.resume": "Retomar",
  "agentAutomations.edit": "Editar",
  "agentAutomations.editCreatorOnly":
    "Somente o membro que criou esta automação pode editá-la.",
  "agentAutomations.takeOver": "Assumir",
  "agentAutomations.takeOverAdminOnly":
    "Somente um administrador do workspace que não criou esta automação pode assumi-la.",
  "agentAutomations.takeOverTitle": "Assumir {name}?",
  "agentAutomations.takeOverBody":
    "As próximas execuções iniciarão sessões como você, com o seu acesso, e o modelo será verificado novamente com o seu acesso. Uma automação pausada porque o criador perdeu o acesso será retomada.",
  "agentAutomations.delete": "Excluir",
  "agentAutomations.deleteTitle": "Excluir {name}?",
  "agentAutomations.deleteBody":
    "A automação e o histórico de execuções serão excluídos. As sessões que ela já iniciou são mantidas.",
  "agentAutomations.settingsTitle": "Configurações",
  "agentAutomations.row.status": "Status",
  "agentAutomations.row.schedule": "Agendamento",
  "agentAutomations.row.nextRun": "Próxima execução",
  "agentAutomations.row.lastRun": "Última execução",
  "agentAutomations.row.createdBy": "Criada por",
  "agentAutomations.row.repo": "Repositório",
  "agentAutomations.row.agent": "Agente",
  "agentAutomations.row.spendLimit": "Limite de gastos por execução",
  "agentAutomations.row.emailNotifications": "Notificações por e-mail",
  "agentAutomations.row.secrets": "Segredos",
  "agentAutomations.row.skills": "Skills",
  "agentAutomations.taskTitle": "Tarefa",
  "agentAutomations.noRepo": "Nenhum (sessão somente de chat)",
  "agentAutomations.noSpendLimit": "Sem limite",
  "agentAutomations.none": "Nenhum",
  "agentAutomations.runsTitle": "Histórico de execuções",
  "agentAutomations.runsDescription":
    "Todas as execuções agendadas e manuais, da mais recente para a mais antiga.",
  "agentAutomations.runsEmpty": "Nenhuma execução ainda.",
  "agentAutomations.runs.fireAt": "Horário de disparo",
  "agentAutomations.runs.outcome": "Resultado",
  "agentAutomations.runs.session": "Sessão",
  "agentAutomations.runs.missed": "Perdidas",
  "agentAutomations.runs.error": "Erro",
  "agentAutomations.runs.openSession": "Abrir sessão",
  "agentAutomations.outcome.started": "Iniciada",
  "agentAutomations.outcome.claimed": "Em andamento",
  "agentAutomations.outcome.skipped_overlap": "Ignorada",
  "agentAutomations.outcome.failed_create": "Falhou",
  "agentAutomations.outcome.denied": "Negada",
  "agentAutomations.outcome.didNotStart": "Não iniciou",
  "agentAutomations.outcome.unknown": "Desconhecido",
  "agentAutomations.section.details": "Detalhes",
  "agentAutomations.section.schedule": "Agendamento",
  "agentAutomations.section.scheduleDescription":
    "Quando a automação é executada. O fuso horário define o que significa 09:00.",
  "agentAutomations.section.session": "Sessão",
  "agentAutomations.section.sessionDescription":
    "A sessão de agente que cada execução inicia, com as mesmas opções de uma nova sessão na página Agentes.",
  "agentAutomations.field.name": "Nome",
  "agentAutomations.field.frequency": "Repetir",
  "agentAutomations.field.minute": "Minuto da hora",
  "agentAutomations.field.at": "Horário",
  "agentAutomations.field.weekdays": "Dias",
  "agentAutomations.field.runAt": "Data e hora",
  "agentAutomations.field.cron": "Expressão cron",
  "agentAutomations.field.timezone": "Fuso horário",
  "agentAutomations.field.endsOn": "Termina em (opcional)",
  "agentAutomations.field.task": "Tarefa",
  "agentAutomations.field.repo": "Repositório",
  "agentAutomations.field.agent": "Agente",
  "agentAutomations.field.model": "Modelo",
  "agentAutomations.field.template": "Sandbox",
  "agentAutomations.field.spendLimit": "Limite de gastos por execução (USD)",
  "agentAutomations.field.emailNotifications": "Notificações por e-mail",
  "agentAutomations.field.secrets": "Segredos",
  "agentAutomations.field.skills": "Skills",
  "agentAutomations.frequency.hour": "A cada hora",
  "agentAutomations.frequency.day": "Todos os dias",
  "agentAutomations.frequency.week": "Toda semana",
  "agentAutomations.frequency.once": "Uma vez",
  "agentAutomations.frequency.custom": "Personalizado (cron)",
  "agentAutomations.emailNotifications.always": "Sempre",
  "agentAutomations.emailNotifications.on_failure": "Em caso de falha",
  "agentAutomations.emailNotifications.on_success": "Em caso de sucesso",
  "agentAutomations.emailNotifications.never": "Nunca",
  "agentAutomations.weekday.mon": "Seg",
  "agentAutomations.weekday.tue": "Ter",
  "agentAutomations.weekday.wed": "Qua",
  "agentAutomations.weekday.thu": "Qui",
  "agentAutomations.weekday.fri": "Sex",
  "agentAutomations.weekday.sat": "Sáb",
  "agentAutomations.weekday.sun": "Dom",
  "agentAutomations.help.name":
    "Letras minúsculas, dígitos e hifens simples, até 64 caracteres.",
  "agentAutomations.help.minute": "De 0 a 59.",
  "agentAutomations.help.runAt":
    "Interpretado no fuso horário escolhido abaixo ({zone}).",
  "agentAutomations.help.cron":
    "Cinco campos: minuto hora dia-do-mês mês dia-da-semana. As execuções não podem ter intervalo menor que 5 minutos.",
  "agentAutomations.help.endsOn":
    "O último dia em que pode ser executada. Deixe vazio para executar até você pausá-la.",
  "agentAutomations.help.task":
    "O que o agente deve fazer a cada execução. Mencione o resultado esperado.",
  "agentAutomations.help.repo":
    "Opcional. Sem repositório, cada execução é uma sessão somente de chat. Cada execução trabalha em uma branch bex-agent nova.",
  "agentAutomations.help.spendLimit":
    "Um teto de gasto com modelo para cada execução. Obrigatório quando as execuções usam o modelo da plataforma.",
  "agentAutomations.help.model":
    "O modelo que cada execução usa. Deixe no padrão para seguir o do workspace.",
  "agentAutomations.help.modelUnoffered":
    "{model} não é mais oferecido neste workspace: um administrador o desativou ou ele saiu do catálogo da plataforma. As execuções usam o padrão do workspace, {fallback}, no lugar dele. Escolha um modelo oferecido para salvar as alterações.",
  "agentAutomations.help.template":
    "A máquina que o sandbox de cada execução recebe. O padrão do workspace segue Configurações → Agentes a cada execução.",
  "agentAutomations.help.githubCli":
    "Se as sessões dela recebem o gh. “Herdar” segue “GitHub CLI para automações” em Configurações → Agentes.",
  "agentAutomations.help.emailNotifications":
    "Quais execuções enviam e-mail para você. Uma pausa da plataforma sempre envia.",
  "agentAutomations.field.includeFinalResponse":
    "Incluir a resposta final do agente no e-mail",
  "agentAutomations.help.includeFinalResponse":
    "Adiciona a última mensagem do agente ao e-mail após uma execução concluída ou com falha. Respostas longas são encurtadas.",
  "agentAutomations.row.finalResponse": "Resposta final no e-mail",
  "agentAutomations.finalResponse.included": "Incluída",
  "agentAutomations.finalResponse.notIncluded": "Não incluída",
  "agentAutomations.help.secrets":
    "Segredos do workspace que o agente recebe como variáveis de ambiente. Adicione-os nas configurações do workspace.",
  "agentAutomations.noSecrets": "Nenhum segredo",
  "agentAutomations.noSkills": "Nenhuma skill",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model": "Padrão do workspace",
  "agentAutomations.placeholder.template": "Padrão do workspace",
  "agentAutomations.summary": "Executa: {schedule}",
  "agentAutomations.schedule.hour": "A cada hora aos :{minute}",
  "agentAutomations.schedule.day": "Todos os dias às {at}",
  "agentAutomations.schedule.week": "Toda {days} às {at}",
  "agentAutomations.schedule.once": "Uma vez em {when}",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "até {date}",
  "agentAutomations.problem.nameRequired": "Insira um nome.",
  "agentAutomations.problem.nameInvalid":
    "Use letras minúsculas, dígitos e hifens simples, até 64 caracteres.",
  "agentAutomations.problem.nameTaken":
    "Já existe uma automação com este nome neste workspace. Escolha outro nome.",
  "agentAutomations.problem.taskRequired": "Descreva a tarefa.",
  "agentAutomations.problem.spendLimit":
    "Insira um valor acima de 0 e até 100000, ou deixe vazio.",
  "agentAutomations.problem.spendLimitRequired":
    "Insira um valor acima de 0 e até 100000. As execuções com o modelo da plataforma precisam de um limite de gastos.",
  "agentAutomations.problem.skills":
    "Os argumentos de uma skill devem ter uma linha de no máximo 4 KB.",
  "agentAutomations.problem.githubCliMandatory":
    "Neste workspace a desativação do GitHub CLI é obrigatória, então uma automação não pode ativar o gh. Escolha “Desativado” ou “Herdar”.",
  "agentAutomations.problem.githubCliAdminRequired":
    "Somente um administrador do workspace pode escolher ou alterar o GitHub CLI de uma automação. Deixe como estava.",
  "agentAutomations.problem.timezone": "Escolha um fuso horário válido.",
  "agentAutomations.problem.minute": "Insira um minuto de 0 a 59.",
  "agentAutomations.problem.at": "Insira um horário.",
  "agentAutomations.problem.weekdays": "Escolha pelo menos um dia.",
  "agentAutomations.problem.runAtRequired": "Escolha uma data e hora.",
  "agentAutomations.problem.runAtPast": "Escolha um horário no futuro.",
  "agentAutomations.problem.cron":
    "Insira cinco campos: minuto hora dia-do-mês mês dia-da-semana.",
  "agentAutomations.problem.endsOn": "Insira uma data válida.",
  "agentAutomations.problem.endsOnPast": "Escolha uma data no futuro.",
  "agentAutomations.problem.cronInvalid":
    "Esta expressão não é válida. Os valores são minuto 0-59, hora 0-23, dia do mês 1-31, mês 1-12 e dia da semana 0-6 (0 é domingo).",
  "agentAutomations.problem.cronTooFrequent":
    "Com esta expressão, há execuções com menos de 5 minutos de intervalo. Deixe pelo menos 5 minutos entre duas execuções.",
  "agentAutomations.problem.endsOnTooEarly":
    "Não há nenhuma execução até esta data. Escolha uma data posterior ou deixe o campo vazio.",
  "agentAutomations.startedBy": "Iniciada por automação",
};

export default ptAgentAutomations;
