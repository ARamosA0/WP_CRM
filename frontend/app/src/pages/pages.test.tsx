import { render, screen } from '@testing-library/react'
import type { ComponentType } from 'react'
import { MemoryRouter } from 'react-router'
import { expect, test } from 'vitest'
import { ChatsPage } from './ChatsPage'
import { ClientesPage } from './ClientesPage'
import { HoyPage } from './HoyPage'
import { MasPage } from './MasPage'

// Each page renders with nothing but a router around it: no QueryClient,
// no session, no network.
function renderPage(Page: ComponentType) {
  render(
    <MemoryRouter>
      <Page />
    </MemoryRouter>,
  )
}

test.each([
  { seccion: 'Hoy', Page: HoyPage },
  { seccion: 'Chats', Page: ChatsPage },
  { seccion: 'Clientes', Page: ClientesPage },
  { seccion: 'Más', Page: MasPage },
])('$seccion tiene su título de nivel 1', ({ seccion, Page }) => {
  renderPage(Page)
  expect(screen.getByRole('heading', { level: 1, name: seccion })).toBeInTheDocument()
})

test.each([
  { seccion: 'Hoy', Page: HoyPage, vacio: 'Aquí verás a quién contestar y a quién dar seguimiento.' },
  { seccion: 'Chats', Page: ChatsPage, vacio: 'Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí.' },
  { seccion: 'Clientes', Page: ClientesPage, vacio: 'Cada persona que te escriba se convertirá en un cliente.' },
])('$seccion muestra su estado vacío', ({ Page, vacio }) => {
  renderPage(Page)
  expect(screen.getByText(vacio)).toBeInTheDocument()
})
