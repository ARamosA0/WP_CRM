import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { expect, test } from 'vitest'
import { AppShell } from './AppShell'
import { NAV_ITEMS } from './NavItems'

const LABELS = ['Hoy', 'Chats', 'Clientes', 'Más']

function renderAt(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppShell>
        <p>x</p>
      </AppShell>
    </MemoryRouter>,
  )
}

function renderNavAt(path: string) {
  renderAt(path)
  return screen.getByRole('navigation', { name: 'Principal' })
}

test('muestra las 4 secciones con su ruta y marca la actual', () => {
  render(<MemoryRouter initialEntries={['/chats']}><AppShell><p>x</p></AppShell></MemoryRouter>)
  const nav = screen.getByRole('navigation', { name: 'Principal' })
  const links = within(nav).getAllByRole('link')
  expect(links.map(l => [l.textContent, l.getAttribute('href')])).toEqual([
    ['Hoy', '/hoy'], ['Chats', '/chats'], ['Clientes', '/clientes'], ['Más', '/mas'],
  ])
  expect(within(nav).getByRole('link', { name: 'Chats' })).toHaveAttribute('aria-current', 'page')
  expect(screen.getByRole('main')).toHaveTextContent('x')
})

test('NAV_ITEMS lista las 4 secciones en orden', () => {
  expect(NAV_ITEMS.map(({ to, label }) => ({ to, label }))).toEqual([
    { to: '/hoy', label: 'Hoy' },
    { to: '/chats', label: 'Chats' },
    { to: '/clientes', label: 'Clientes' },
    { to: '/mas', label: 'Más' },
  ])
})

test.each([
  ['/hoy', 'Hoy'],
  ['/chats', 'Chats'],
  ['/chats/123', 'Chats'],
  ['/clientes', 'Clientes'],
  ['/mas', 'Más'],
])('en %s solo "%s" lleva aria-current="page"', (path, actual) => {
  const nav = renderNavAt(path)
  const marcados = within(nav)
    .getAllByRole('link')
    .filter((l) => l.hasAttribute('aria-current'))
    .map((l) => [l.textContent, l.getAttribute('aria-current')])
  expect(marcados).toEqual([[actual, 'page']])
})

test('el nombre accesible de cada enlace es su etiqueta y los íconos están ocultos', () => {
  const nav = renderNavAt('/hoy')
  const links = within(nav).getAllByRole('link')
  expect(links).toHaveLength(LABELS.length)
  LABELS.forEach((label, i) => expect(links[i]).toHaveAccessibleName(label))
  for (const icono of nav.querySelectorAll('svg, img')) {
    expect(icono.closest('[aria-hidden="true"]'), icono.outerHTML).not.toBeNull()
  }
})

test('hay una sola navegación', () => {
  renderAt('/hoy')
  expect(screen.getAllByRole('navigation')).toHaveLength(1)
})

test('la marca "Casero" aparece una sola vez', () => {
  renderAt('/hoy')
  expect(screen.getAllByText('Casero')).toHaveLength(1)
})
