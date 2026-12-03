// What the app says for each API error code. A code without its own text
// gets the generic one.
export const messages: Record<string, string> = {
  'auth.invalid_credentials': 'Correo o contraseña incorrectos.',
  'auth.email_taken': 'Ya existe una cuenta con ese correo.',
  'auth.too_many_attempts': 'Demasiados intentos. Espera 15 minutos e intenta de nuevo.',
  'auth.password_too_short': 'La contraseña debe tener al menos 8 caracteres.',
  'auth.password_too_long': 'La contraseña puede tener como máximo 128 caracteres.',
  'auth.reset_invalid': 'El enlace ya no sirve. Pide uno nuevo.',
  'user.email_invalid': 'Revisa tu correo.',
  'user.name_invalid': 'Revisa tu nombre.',
  'organization.name_invalid': 'El nombre del negocio debe tener entre 2 y 80 caracteres.',
  'request.too_large': 'Los datos son demasiado largos.',
  network: 'No hay conexión. Revisa tu internet e intenta de nuevo.',
  internal: 'Ocurrió un error inesperado. Intenta de nuevo.',
}

export function messageFor(code: string): string {
  // Own keys only: "constructor" or "__proto__" are not messages.
  return Object.hasOwn(messages, code) ? (messages[code] as string) : (messages.internal as string)
}
