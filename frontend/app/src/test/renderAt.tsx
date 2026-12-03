import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { expect } from 'vitest'
import { routes } from '../router'

export type TestRouter = ReturnType<typeof createMemoryRouter>

// renderAt opens the whole app (the real routes) at a path, with a fresh
// QueryClient that has the same defaults as main.tsx.
export function renderAt(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
  })
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { router, queryClient, user }
}

// expectPath waits until the app is at a path.
export async function expectPath(router: TestRouter, pathname: string) {
  await waitFor(() => expect(router.state.location.pathname).toBe(pathname))
}

// expectAlert waits for a text inside a role="alert" region.
export async function expectAlert(text: string) {
  const el = await screen.findByText(text)
  expect(el.closest('[role="alert"]'), `"${text}" dentro de role="alert"`).not.toBeNull()
}

// expectFieldError waits until a field says what is wrong with it: the
// message is part of its accessible description (next to the field and
// read with it) and the field is marked invalid.
export async function expectFieldError(label: string, message: string) {
  const field = screen.getByLabelText(label)
  await waitFor(() => expect(field).toHaveAccessibleDescription(expect.stringContaining(message)))
  expect(field).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByText(message)).toBeVisible()
}
