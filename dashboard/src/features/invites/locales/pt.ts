import type { TranslationEntry } from "@/i18n";

const ptInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Convite para o workspace",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "Crie uma conta ou entre para analisar seu convite para o workspace.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "Cadastrar-se",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "Entrar",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "Participar do workspace",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "Agora não",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "Continuar para o bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Convite indisponível",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "Este link de convite é inválido ou foi revogado. Peça um novo convite ao administrador do workspace.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "Este convite expirou. Peça ao administrador do workspace para reenviá-lo.",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "Este convite já foi usado. Entre com a conta que participou ou peça um novo convite.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "Este workspace não pode aceitar mais um membro no plano atual. Peça ao administrador do workspace para verificar o plano e os assentos e tente novamente.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "Não foi possível concluir essa solicitação. Seu convite está salvo nesta aba. Tente novamente.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "Sua participação foi confirmada, mas o acesso ao workspace ainda não está pronto. Tente abrir o workspace novamente.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "Não foi possível salvar seu convite neste navegador. Permita o armazenamento do site e reabra o link do convite.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "Tentar novamente",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "Convite para a organização",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message: "Crie uma conta ou entre para ver seu convite para a organização.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "Participar da organização",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "Este link de convite é inválido ou foi revogado. Peça um novo convite a um Proprietário da organização.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "Este convite expirou. Peça a um Proprietário da organização para convidar você novamente.",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "Sua participação foi confirmada, mas o acesso à organização ainda não está pronto. Tente abrir a organização novamente.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> convidou você para <b>{workspace}</b>",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "Você foi convidado a entrar em <b>{workspace}</b>",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "Você foi convidado a entrar em <b>{organization}</b>",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "Entre em <b>{workspace}</b> para criar e implantar apps com <b>{inviter}</b> e outros membros da equipe.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "Entre em <b>{workspace}</b> para criar e implantar apps com outros membros da equipe.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "Entre em <b>{organization}</b> para criar e implantar apps com os outros membros da sua organização.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "Precisa entrar com outra conta?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "Trocar de conta",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "Este convite foi enviado para outro endereço de e-mail. Troque de conta para aceitar o convite.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message:
      "Sentimos muito. Não conseguimos adicionar você a esta equipe. Tentar novamente?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "Sentimos muito. Não conseguimos adicionar você a esta organização. Tentar novamente?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "Dispensar convite",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "Agora você faz parte oficialmente de <b>{name}</b>!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "Ir para o workspace",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "Ir para a organização",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "Este convite não é mais válido",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message:
      "Se ainda está esperando um convite, peça um novo ao seu administrador.",
    description: "Render's expired invite dialog: sentence",
  },
};

export default ptInvites;
