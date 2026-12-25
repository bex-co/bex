const esGit: Record<string, string> = {
  "git.title": "Conectar GitHub",
  "git.description":
    "Conecta una cuenta de GitHub para desplegar repositorios privados y obtener despliegue automático con cada push, sin configuración, en todos los repositorios instalados.",
  "git.connectedBadge": "Conectado",
  "git.disconnectedBody":
    "Conecta las cuentas y organizaciones de GitHub desde las que despliega este espacio de trabajo. Se te redirigirá a GitHub.",
  "git.connectButton": "Conectar cuenta de GitHub",
  "git.connectAnotherButton": "Conectar otra cuenta",
  "git.installAnotherButton": "Instalar en otra cuenta de GitHub",
  "git.connectedAs": "Conectado como",
  "git.manageAccess": "Administrar el acceso a repositorios en GitHub",
  "git.disconnectButton": "Desconectar",
  "git.disconnectConfirmTitle": "¿Desconectar GitHub?",
  "git.disconnectConfirmBody":
    "Los despliegues de repositorios privados y el despliegue automático con cada push se detendrán hasta que vuelvas a conectar. La instalación de la app permanece en GitHub hasta que la quites allí.",
  "git.cancel": "Cancelar",
  "git.unavailableTitle": "La integración con GitHub no está configurada",
  "git.unavailableBody":
    "Este despliegue de bex no tiene una GitHub App configurada. Pide al operador de tu plataforma que configure BEX_GITHUB_APP_ID, BEX_GITHUB_APP_PRIVATE_KEY y BEX_GITHUB_APP_SLUG.",
  "git.errorTitle": "No se pudo cargar la conexión con GitHub",
  "git.errorBody": "Algo salió mal. Inténtalo de nuevo en un momento.",
  "git.connectError": "No se pudo iniciar la conexión con GitHub.",
  "git.callbackErrorTitle": "La conexión con GitHub no se completó",
  "git.callbackErrorExpired":
    "Esta solicitud de conexión caducó. Selecciona Conectar cuenta de GitHub para intentarlo de nuevo.",
  "git.callbackErrorExpiredInstalled":
    "GitHub instaló la app, pero esta solicitud de conexión caducó antes de poder vincularla. Selecciona Conectar cuenta de GitHub y elige esa cuenta para terminar de conectar.",
  "git.callbackErrorInvalid":
    "No se pudo verificar esta solicitud de conexión. Selecciona Conectar cuenta de GitHub para intentarlo de nuevo.",
  "git.callbackErrorLoginRequired":
    "Vuelve a iniciar sesión en bex con un método de inicio de sesión que este espacio de trabajo permita y selecciona Conectar cuenta de GitHub para intentarlo de nuevo.",
  "git.callbackErrorMissing":
    "Esta instalación de GitHub aún no está conectada a un espacio de trabajo. GitHub no puede completar el flujo de instalación para una cuenta que ya tiene la app. Selecciona Conectar cuenta de GitHub y elige esa cuenta.",
  "git.callbackErrorNoClaimable":
    "No se encontró ninguna cuenta de GitHub que administres. Comprueba que autorizaste al usuario de GitHub correcto o instala primero la GitHub App de bex en la cuenta.",
  "git.callbackErrorAmbiguous":
    "Se encontraron varias cuentas de GitHub que administras y no se pudo registrar la elección. Selecciona Conectar cuenta de GitHub para empezar de nuevo.",
  "git.claimSelectionTitle": "Elige una cuenta de GitHub para conectar",
  "git.claimSelectionBody":
    "Estas cuentas de GitHub tienen la GitHub App de bex y tú las administras. Elige una para conectarla a este espacio de trabajo o instala la App en otra cuenta.",
  "git.claimSelectionEmpty":
    "Ninguna de las cuentas de GitHub que administras tiene todavía la GitHub App de bex. Instálala en una para conectarla.",
  "git.claimSelectionGoneTitle": "Esta elección ha caducado",
  "git.claimSelectionGoneBody":
    "Selecciona Conectar cuenta de GitHub para empezar de nuevo.",
  "git.selectClaimError": "No se pudo conectar esa cuenta de GitHub.",
  "git.claimConnectedToast":
    "{account} está conectada a este espacio de trabajo.",
  "git.callbackErrorGeneric":
    "GitHub no pudo completar la conexión. Selecciona Conectar cuenta de GitHub para intentarlo de nuevo.",
  "git.callbackErrorInstallRequested":
    "Tu solicitud para instalar la GitHub App de bex se envió a los propietarios de la organización. Cuando uno de ellos la apruebe, vuelve a conectar.",
  "git.disconnectSuccess": "GitHub desconectado.",
  "git.disconnectError": "No se pudo desconectar GitHub.",
  "git.credentialsTrigger": "Credenciales ({count})",
  "git.credentialsMenuLabel": "Credenciales",
  "git.credentialsAccountsHeading": "Cuentas y organizaciones",
  "git.repoCount_one": "{count} repositorio",
  "git.repoCount_many": "{count} de repositorios",
  "git.repoCount_other": "{count} repositorios",
  "git.openInGitHub": "Abrir en GitHub",
  "git.configureInGitHub": "Configurar en GitHub",
  "git.disconnectAccount": "Desconectar {account}",
  "git.branchNotFound":
    "No se encontró la rama en este repositorio. Elige otra rama.",
  "git.branchLookupFailed":
    "No se pudo comprobar esa rama. Inténtalo de nuevo.",
};

export default esGit;
