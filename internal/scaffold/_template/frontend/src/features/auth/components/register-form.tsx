import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'

import { FormError, FormField } from '#/components/form-field'
import { Button } from '#/components/ui/button'
import { registerRequest } from '#/features/auth/api'
import { registrationError } from '#/features/auth/validation'

export function RegisterForm() {
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [validationError, setValidationError] = useState<string | null>(null)

  const registration = useMutation({ mutationFn: registerRequest })

  if (registration.isSuccess) {
    return (
      <output className="block text-sm">
        We sent a verification link to{' '}
        <strong className="break-all">{registration.data.email}</strong>. Open
        it to activate your account.
      </output>
    )
  }

  return (
    <form
      method="post"
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()

        const account = {
          username: username.trim(),
          email: email.trim(),
          password,
        }
        const error = registrationError(account)
        setValidationError(error)

        if (!error) registration.mutate(account)
      }}
    >
      <FormField
        label="Username"
        name="username"
        autoComplete="username"
        required
        value={username}
        onChange={(event) => setUsername(event.target.value)}
      />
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
        autoComplete="new-password"
        hint="At least 12 characters."
        required
        value={password}
        onChange={(event) => setPassword(event.target.value)}
      />
      <FormError message={validationError ?? registration.error?.message} />
      <Button type="submit" size="lg" disabled={registration.isPending}>
        {registration.isPending ? 'Creating account…' : 'Create account'}
      </Button>
    </form>
  )
}
