import { createFileRoute, Link, useRouter } from '@tanstack/react-router'
import { useEffect } from 'react'

import { AuthCard } from '#/features/auth/components/auth-card'
import { LoginForm } from '#/features/auth/components/login-form'
import { useSession } from '#/features/auth/session'
import { safeRedirect } from '#/features/auth/validation'

export const Route = createFileRoute('/login')({
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => ({
    redirect: safeRedirect(search.redirect),
  }),
  component: LoginPage,
})

function LoginPage() {
  const router = useRouter()
  const session = useSession()
  const { redirect = '/dashboard' } = Route.useSearch()

  useEffect(() => {
    if (session.data) router.history.replace(redirect)
  }, [session.data, redirect, router])

  return (
    <AuthCard title="Sign in" description="Use your email and password.">
      <LoginForm />
      <p className="text-sm text-muted-foreground">
        No account yet?{' '}
        <Link to="/register" className="text-foreground underline">
          Create one
        </Link>
      </p>
    </AuthCard>
  )
}
