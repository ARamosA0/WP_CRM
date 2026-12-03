import { expect, test } from 'vitest'
import { messageFor, messages } from './messages'

const GENERICO = 'Ocurrió un error inesperado. Intenta de nuevo.'

test('los mensajes son exactamente estos', () => {
  expect(messages).toEqual({
    'auth.invalid_credentials': 'Correo o contraseña incorrectos.',
    'auth.email_taken': 'Ya existe una cuenta con ese correo.',
    'auth.too_many_attempts': 'Demasiados intentos. Espera 15 minutos e intenta de nuevo.',
    'auth.password_too_short': 'La contraseña debe tener al menos 8 caracteres.',
    'user.email_invalid': 'Revisa tu correo.',
    'organization.name_invalid': 'El nombre del negocio debe tener entre 2 y 80 caracteres.',
    internal: GENERICO,
    network: 'No hay conexión. Revisa tu internet e intenta de nuevo.',
    'auth.password_too_long': 'La contraseña puede tener como máximo 128 caracteres.',
    'user.name_invalid': 'Revisa tu nombre.',
    'auth.reset_invalid': 'El enlace ya no sirve. Pide uno nuevo.',
    'request.too_large': 'Los datos son demasiado largos.',
  })
})

test('messageFor da el mensaje de cada código conocido', () => {
  for (const [code, text] of Object.entries(messages)) {
    expect(messageFor(code), code).toBe(text)
  }
  expect(messageFor('auth.email_taken')).toBe('Ya existe una cuenta con ese correo.')
})

// Codes the app has no text for, including names that a plain object
// inherits (the code comes from the server).
test.each(['organization.timezone_invalid', 'auth.bad_origin', '', 'toString', 'constructor', '__proto__'])(
  'messageFor(%j) da el mensaje genérico',
  (code) => {
    expect(messageFor(code)).toBe(GENERICO)
  },
)
