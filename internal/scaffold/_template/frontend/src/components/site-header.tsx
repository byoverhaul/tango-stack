import { Link } from '@tanstack/react-router'

import { Button, buttonVariants } from '#/components/ui/button'
import { useLogout, useSession } from '#/features/auth/session'
import { APP_NAME } from '#/lib/app'

export function SiteHeader() {
  const session = useSession()
  const logout = useLogout()

  return (
    <header className="border-b">
      <nav className="mx-auto flex h-14 max-w-5xl items-center gap-2 px-6">
        <Link to="/" className="mr-auto font-semibold">
          {APP_NAME}
        </Link>
        {session.data ? (
          <>
            <Link
              to="/dashboard"
              className={buttonVariants({ variant: 'ghost' })}
            >
              Dashboard
            </Link>
            <Button
              variant="outline"
              disabled={logout.isPending}
              onClick={() => logout.mutate()}
            >
              Sign out
            </Button>
          </>
        ) : null}
        {session.data === null ? (
          <>
            <Link to="/login" className={buttonVariants({ variant: 'ghost' })}>
              Sign in
            </Link>
            <Link to="/register" className={buttonVariants()}>
              Create account
            </Link>
          </>
        ) : null}
      </nav>
    </header>
  )
}
