import type { TranslationEntry } from "@/i18n";

const ruInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Приглашение в рабочее пространство",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "Создайте аккаунт или войдите, чтобы просмотреть приглашение в рабочее пространство.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "Зарегистрироваться",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "Войти",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "Присоединиться к рабочему пространству",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "Не сейчас",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "Перейти в bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Приглашение недоступно",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "Эта ссылка-приглашение недействительна или была отозвана. Попросите администратора рабочего пространства прислать новое приглашение.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "Срок действия этого приглашения истёк. Попросите администратора рабочего пространства отправить его повторно.",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "Это приглашение уже использовано. Войдите в аккаунт, который присоединился, или попросите новое приглашение.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "На текущем тарифе это рабочее пространство не может принять ещё одного участника. Попросите администратора рабочего пространства проверить тариф и количество мест, затем повторите попытку.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "Не удалось выполнить этот запрос. Ваше приглашение сохранено в этой вкладке. Попробуйте ещё раз.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "Ваше участие подтверждено, но доступ к рабочему пространству ещё не готов. Попробуйте открыть рабочее пространство снова.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "Не удалось сохранить ваше приглашение в этом браузере. Разрешите хранилище сайта, затем снова откройте ссылку-приглашение.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "Повторить",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "Приглашение в организацию",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message:
      "Создайте аккаунт или войдите, чтобы посмотреть приглашение в организацию.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "Присоединиться к организации",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "Ссылка-приглашение недействительна или отозвана. Попросите владельца организации прислать новое приглашение.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "Срок действия приглашения истёк. Попросите владельца организации пригласить вас снова.",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "Членство подтверждено, но доступ к организации ещё не готов. Попробуйте открыть организацию ещё раз.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> приглашает вас в <b>{workspace}</b>",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "Вас пригласили присоединиться к <b>{workspace}</b>",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "Вас пригласили присоединиться к <b>{organization}</b>",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "Присоединяйтесь к <b>{workspace}</b>, чтобы создавать и развёртывать приложения вместе с <b>{inviter}</b> и другими участниками команды.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "Присоединяйтесь к <b>{workspace}</b>, чтобы создавать и развёртывать приложения вместе с другими участниками команды.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "Присоединяйтесь к <b>{organization}</b>, чтобы создавать и развёртывать приложения вместе с другими участниками вашей организации.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "Нужно присоединиться с другой учётной записью?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "Сменить учётную запись",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "Это приглашение отправлено на другой адрес электронной почты. Смените учётную запись, чтобы принять приглашение.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message:
      "К сожалению, нам не удалось добавить вас в эту команду. Попробовать ещё раз?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "К сожалению, нам не удалось добавить вас в эту организацию. Попробовать ещё раз?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "Скрыть приглашение",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "Теперь вы официально участник <b>{name}</b>!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "Перейти в рабочее пространство",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "Перейти в организацию",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "Это приглашение больше недействительно",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message:
      "Если вы ещё ждёте приглашение, попросите администратора отправить новое.",
    description: "Render's expired invite dialog: sentence",
  },
};

export default ruInvites;
