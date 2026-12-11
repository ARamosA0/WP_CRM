import { createBrowserRouter, Navigate, Outlet, type RouteObject } from 'react-router'
import { ForgotPasswordPage } from './auth/ForgotPasswordPage'
import { LoginPage } from './auth/LoginPage'
import { RegisterPage } from './auth/RegisterPage'
import { RequireAuth } from './auth/RequireAuth'
import { ResetPasswordPage } from './auth/ResetPasswordPage'
import { ConversationPage } from './chats/ConversationPage'
import { ChatsPage } from './pages/ChatsPage'
import { ClientesPage } from './pages/ClientesPage'
import { HoyPage } from './pages/HoyPage'
import { MasPage } from './pages/MasPage'
import { AppShell } from './shell/AppShell'
import { ConnectionNotice } from './whatsapp/ConnectionNotice'
import { ConnectWhatsAppPage } from './whatsapp/ConnectWhatsAppPage'

export const routes: RouteObject[] = [
  // Public: no session needed.
  { path: '/registro', element: <RegisterPage /> },
  { path: '/ingresar', element: <LoginPage /> },
  { path: '/recuperar', element: <ForgotPasswordPage /> },
  { path: '/restablecer', element: <ResetPasswordPage /> },
  // The app: only with a session.
  {
    element: (
      <RequireAuth>
        <AppShell>
          <ConnectionNotice />
          <Outlet />
        </AppShell>
      </RequireAuth>
    ),
    children: [
      { path: '/', element: <Navigate to="/hoy" replace /> },
      { path: '/hoy', element: <HoyPage /> },
      { path: '/chats', element: <ChatsPage /> },
      { path: '/chats/:id', element: <ConversationPage /> },
      { path: '/clientes/*', element: <ClientesPage /> },
      { path: '/mas', element: <MasPage /> },
      { path: '/mas/whatsapp', element: <ConnectWhatsAppPage /> },
      { path: '*', element: <Navigate to="/hoy" replace /> },
    ],
  },
]

export const router = createBrowserRouter(routes)
