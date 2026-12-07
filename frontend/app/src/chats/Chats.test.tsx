import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { connectWhatsApp, mockApi, server, signIn } from '../test/msw'
import { expectPath, renderAt } from '../test/renderAt'

// Story 2, criterion 3: what people write shows up in Chats.

mockApi()

const ROSA_ID = '3f2b8c1a-0d4e-4f6a-9b8c-7d6e5f4a3b2c'
const MARIO_ID = '9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d'

const conversations = [
  {
    id: ROSA_ID,
    contact_name: 'Rosa Quispe',
    contact_phone: '51911222333',
    last_message: { id: 'm2', direction: 'in', type: 'text', text: '¿Tienen talla 38?', sent_at: '2026-12-07T15:02:00Z' },
  },
  {
    id: MARIO_ID,
    contact_name: '',
    last_message: { id: 'm3', direction: 'in', type: 'audio', text: '', sent_at: '2026-12-07T15:01:00Z' },
  },
]

function withConversations() {
  server.use(
    http.get('/api/conversations', () => HttpResponse.json({ conversations })),
    http.get(`/api/conversations/${ROSA_ID}/messages`, () =>
      HttpResponse.json({
        messages: [
          { id: 'm1', direction: 'in', type: 'image', text: '¿Lo tienen en negro?', sent_at: '2026-12-07T15:00:00Z' },
          { id: 'm2', direction: 'in', type: 'text', text: '¿Tienen talla 38?', sent_at: '2026-12-07T15:02:00Z' },
        ],
      }),
    ),
  )
}

test('Chats lista las conversaciones con su último mensaje, y dice de qué tipo es si no es texto', async () => {
  signIn()
  connectWhatsApp()
  withConversations()
  renderAt('/chats')

  const list = await screen.findByRole('list', { name: 'Conversaciones' })
  const items = within(list).getAllByRole('listitem')
  expect(items).toHaveLength(2)
  expect(items[0]).toHaveTextContent('Rosa Quispe')
  expect(items[0]).toHaveTextContent('¿Tienen talla 38?')
  // Without a profile name, the person shows as "Sin nombre"; an audio says so.
  expect(items[1]).toHaveTextContent('Sin nombre')
  expect(items[1]).toHaveTextContent('Audio')
})

test('una conversación muestra sus mensajes en orden, y una foto dice que es foto', async () => {
  signIn()
  connectWhatsApp()
  withConversations()
  const { user, router } = renderAt('/chats')

  await user.click(await screen.findByRole('link', { name: /Rosa Quispe/ }))
  await expectPath(router, `/chats/${ROSA_ID}`)
  expect(await screen.findByRole('heading', { name: 'Rosa Quispe' })).toBeInTheDocument()
  const msgs = within(screen.getByRole('list', { name: 'Mensajes' })).getAllByRole('listitem')
  expect(msgs).toHaveLength(2)
  expect(msgs[0]).toHaveTextContent('Foto')
  expect(msgs[0]).toHaveTextContent('¿Lo tienen en negro?')
  expect(msgs[1]).toHaveTextContent('¿Tienen talla 38?')
})

test('sin número conectado, Chats invita a conectar WhatsApp', async () => {
  signIn()
  renderAt('/chats')
  expect(await screen.findByText('Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí.')).toBeInTheDocument()
  expect(await screen.findByRole('link', { name: 'Conectar WhatsApp' })).toBeInTheDocument()
})

test('con el número conectado y sin mensajes, Chats dice que aún no te escriben', async () => {
  signIn()
  connectWhatsApp()
  renderAt('/chats')
  expect(await screen.findByText('Todavía nadie te escribe. Los mensajes nuevos aparecen aquí solos.')).toBeInTheDocument()
})

test('una conversación que no es del negocio lleva de vuelta a Chats', async () => {
  signIn()
  connectWhatsApp()
  server.use(
    http.get(`/api/conversations/${MARIO_ID}/messages`, () =>
      HttpResponse.json({ error: { code: 'conversation.not_found', message: 'La conversación no existe.' } }, { status: 404 }),
    ),
  )
  renderAt(`/chats/${MARIO_ID}`)
  expect(await screen.findByText('La conversación no existe.')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Volver a Chats' })).toBeInTheDocument()
})
