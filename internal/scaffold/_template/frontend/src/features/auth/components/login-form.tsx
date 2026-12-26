import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'

import { FormError, FormField } from '#/components/form-field'
import { Button } from '#/components/ui/button'
import { loginRequest } from '#/features/auth/api'
import { sessionQueryOptions } from '#/features/auth/session'
import { ApiError } from '#/lib/api'

export function LoginForm() {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  const login = useMutation({
    mutationFn: loginRequest,
    onSuccess: () =>
      queryClient.fetchQuery({ ...sessionQueryOptions, staleTime: 0 }),
  })

  const unverified =
    login.error instanceof ApiError && login.error.status === 403

  return (
    <form
      method="post"
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        login.mutate({ email: email.trim(), password })
      }}
    >
      <FormField
        label="Email"
        name="email"
        type="email"
        autoComplete="email"
        required
        value={email}
        onChange={(event) => setEmail(event.target.value)}
      />
      <FormField
        label="Password"
        name="password"
        type="password"
        autoComplete="current-password"
        required
        value={password}
        onChange={(event) => setPassword(event.target.value)}
      />
      <FormError message={login.error?.message} />
      {unverified ? (
        <Link to="/verify-email" className="text-sm underline">
          Send a new verification link
        </Link>
      ) : null}
      <Button type="submit" size="lg" disabled={login.isPending}>
        {login.isPending ? 'Signing in…' : 'Sign in'}
      </Button>
    </form>
  )
}
