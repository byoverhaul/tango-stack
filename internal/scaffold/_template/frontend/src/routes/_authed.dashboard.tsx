import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/_authed/dashboard')({
  component: DashboardPage,
})

function DashboardPage() {
  const { user } = Route.useRouteContext()

  const details = [
    ['Username', user.username],
    ['Email', user.email],
    ['Role', user.role],
  ]

  return (
    <main className="mx-auto max-w-5xl px-6 py-16">
      <h1 className="text-2xl font-semibold">Dashboard</h1>
      <dl className="mt-6 divide-y border-y text-sm">
        {details.map(([term, value]) => (
          <div key={term} className="grid grid-cols-3 py-3">
            <dt className="text-muted-foreground">{term}</dt>
            <dd className="col-span-2 break-all">{value}</dd>
          </div>
        ))}
      </dl>
    </main>
  )
}
