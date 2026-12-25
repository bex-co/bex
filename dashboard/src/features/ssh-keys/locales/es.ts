const esSSHKeys: Record<string, string> = {
  "sshKeys.title": "Claves públicas SSH",
  "sshKeys.description":
    "Claves públicas registradas en tu identidad. Las claves privadas nunca salen de tu dispositivo.",
  "sshKeys.add": "Añadir clave SSH",
  "sshKeys.addTitle": "Añadir clave pública SSH",
  "sshKeys.addDescription":
    "Pega una clave pública OpenSSH. Los comentarios se eliminan al guardarla.",
  "sshKeys.name": "Nombre",
  "sshKeys.publicKey": "Clave pública",
  "sshKeys.invalid":
    "Introduce una clave pública OpenSSH compatible (RSA debe tener al menos 2048 bits).",
  "sshKeys.cancel": "Cancelar",
  "sshKeys.save": "Añadir clave",
  "sshKeys.fingerprint": "Huella digital",
  "sshKeys.created": "Creada",
  "sshKeys.actions": "Acciones",
  "sshKeys.emptyTitle": "No hay claves SSH",
  "sshKeys.emptyBody":
    "Añade una clave pública antes de conectarte a un servicio en ejecución.",
  "sshKeys.errorTitle": "No se pudieron cargar las claves SSH",
  "sshKeys.errorBody":
    "Inténtalo de nuevo o consulta a un administrador del espacio de trabajo si se deniega el acceso.",
  "sshKeys.createSuccess": "{name} añadida",
  "sshKeys.createError":
    "No se pudo añadir esta clave SSH. Comprueba su formato y usa RSA de 2048 bits o más.",
  "sshKeys.duplicateError": "Esta clave pública ya está registrada",
  "sshKeys.delete": "Eliminar",
  "sshKeys.deleteNamed": "Eliminar la clave SSH {name}",
  "sshKeys.deleteTitle": "¿Eliminar {name}?",
  "sshKeys.deleteBody":
    "Las nuevas conexiones SSH que usen esta clave se rechazarán de inmediato.",
  "sshKeys.deleteSuccess": "{name} eliminada",
  "sshKeys.deleteError": "No se pudo eliminar esta clave SSH",
  "sshKeys.gateTitle": "Añade una clave SSH para conectarte",
  "sshKeys.gateBody":
    "Esto se conecta por SSH con tu propia clave. Añade tu clave pública una vez y vuelve para conectarte.",
  "sshKeys.gateAddKey": "Añadir clave SSH",
};

export default esSSHKeys;
