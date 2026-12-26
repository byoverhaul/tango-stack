import { createFileRoute } from '@tanstack/react-router'

import { APP_NAME } from '#/lib/app'

export const Route = createFileRoute('/')({ component: HomePage })

const startingPoints = [
  {
    path: 'frontend/src/routes/index.tsx',
    description: 'This page. Add files beside it to add routes.',
  },
  {
    path: 'frontend/src/features/auth',
    description: 'A complete feature: API calls, session query, and forms.',
  },
  {
    path: 'backend/internal/user',
    description: 'A core package: entities and use cases, no framework code.',
  },
  {
    path: 'backend/internal/adapter/http/router/router.go',
    description: 'Every HTTP route the API serves.',
  },
]

function HomePage() {
  return (
    <main className="mx-auto max-w-5xl px-6 py-16">
      <h1 className="text-3xl font-semibold tracking-tight">{APP_NAME}</h1>
      <p className="mt-3 max-w-prose text-muted-foreground">
        TanStack Start in front, a Clean Architecture Go API behind. Accounts,
        email verification, and sessions already work.
      </p>
      <h2 className="mt-12 text-sm font-medium">Where to start</h2>
      <ul className="mt-3 divide-y border-y">
        {startingPoints.map(({ path, description }) => (
          <li key={path} className="grid gap-1 py-4 md:grid-cols-2">
            <code className="text-sm break-all">{path}</code>
            <span className="text-sm text-muted-foreground">{description}</span>
          </li>
        ))}
      </ul>
    </main>
  )
}
