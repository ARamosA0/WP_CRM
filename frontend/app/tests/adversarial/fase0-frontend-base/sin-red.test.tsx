// Adversarial (Task 20, "sin red al enviar el formulario"): the phone loses
// its signal while the form is open. The browser says so with the "offline"
// event and navigator.onLine === false, and every fetch fails at once.
//
// Requirement: a request that cannot reach the API ends in ApiError
// "network" (src/api/client.ts) and the form says "No hay conexión. Revisa tu
// internet e intenta de nuevo." (src/auth/messages.ts; the identity's voice:
// "Los errores dicen qué pasó y qué hacer"), with the button usable again.
import { onlineManager } from '@tanstack/react-query'
import { act, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { mockApi, sentTo, server } from '../../../src/test/msw'
import { renderAt } from '../../../src/test/renderAt'

mockApi()

test('registro: con el celular sin señal avisa "No hay conexión" y no deja el botón trabado', async () => {
  server.use(http.post('/api/auth/signup', () => HttpResponse.error()))
  const { user, queryClient } = renderAt('/registro')
  try {
    await user.type(await screen.findByLabelText('Nombre de tu negocio'), 'Bodega Sin Señal')
    await user.selectOptions(screen.getByLabelText('Giro'), 'Bodega')
    await user.type(screen.getByLabelText('Tu nombre'), 'Lucho')
    await user.type(screen.getByLabelText('Correo'), 'lucho@example.com')
    await user.type(screen.getByLabelText('Contraseña'), 'ñandú-2026')

    act(() => {
      window.dispatchEvent(new Event('offline'))
    })
    const boton = screen.getByRole('button', { name: 'Crear cuenta gratis' })
    await user.click(boton)

    await waitFor(
      () => expect(screen.getByText('No hay conexión. Revisa tu internet e intenta de nuevo.')).toBeInTheDocument(),
      { timeout: 2000 },
    )
    expect(boton).toBeEnabled()
    // The request was tried (and failed), not put on hold.
    expect(sentTo('POST', '/api/auth/signup').length).toBeGreaterThan(0)
  } finally {
    // A request on hold must not run after this test, in the next one.
    queryClient.getMutationCache().clear()
    onlineManager.setOnline(true)
  }
})
