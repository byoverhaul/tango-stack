import { createFileRoute, Outlet, redirect } from '@tanstack/react-router'

import { sessionQueryOptions } from '#/features/auth/session'

/**
 * Layout for signed-in pages. It is client-rendered because the browser holds
 * the session. The API still authorizes every request; this only guides users.
 */
export const Route = createFileRoute('/_authed')({
  ssr: false,
  beforeLoad: async ({ context, location }) => {
    const user = await context.queryClient.ensureQueryData(sessionQueryOptions)
    if (!user) {
      throw redirect({ to: '/login', search: { redirect: location.href } })
    }

    return { user }
  },
  component: Outlet,
})
