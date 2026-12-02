import { createBrowserRouter, Navigate, Outlet, type RouteObject } from 'react-router'
import { ChatsPage } from './pages/ChatsPage'
import { ClientesPage } from './pages/ClientesPage'
import { HoyPage } from './pages/HoyPage'
import { MasPage } from './pages/MasPage'
import { AppShell } from './shell/AppShell'

export const routes: RouteObject[] = [
  { path: '/', element: <Navigate to="/hoy" replace /> },
  {
    element: (
      <AppShell>
        <Outlet />
      </AppShell>
    ),
    children: [
      { path: '/hoy', element: <HoyPage /> },
      { path: '/chats/*', element: <ChatsPage /> },
      { path: '/clientes/*', element: <ClientesPage /> },
      { path: '/mas', element: <MasPage /> },
    ],
  },
  { path: '*', element: <Navigate to="/hoy" replace /> },
]

export const router = createBrowserRouter(routes)
