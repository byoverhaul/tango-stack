import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'

import { FormError, FormField } from '#/components/form-field'
import { Button, buttonVariants } from '#/components/ui/button'
import {
  resendVerificationRequest,
  verifyEmailRequest,
} from '#/features/auth/api'

/**
 * Verification waits for a click. Tokens are single-use, and mail scanners open
 * links on their own.
 */
export function VerifyEmailPanel({ token }: { token?: string }) {
  const verification = useMutation({ mutationFn: verifyEmailRequest })

  if (verification.isSuccess) {
    return (
      <>
        <p role="status" className="text-sm">
          Your email is verified.
        </p>
        <Link to="/login" className={buttonVariants({ size: 'lg' })}>
          Sign in
        </Link>
      </>
    )
  }

  if (token && !verification.isError) {
    return (
      <Button
        size="lg"
        disabled={verification.isPending}
        onClick={() => verification.mutate(token)}
      >
        {verification.isPending ? 'Verifying…' : 'Verify email'}
      </Button>
    )
  }

  return (
    <>
      <FormError message={verification.error?.message} />
      <ResendVerificationForm />
    </>
  )
}

function ResendVerificationForm() {
  const [email, setEmail] = useState('')
  const resend = useMutation({ mutationFn: resendVerificationRequest })

  if (resend.isSuccess) {
    return (
      <p role="status" className="text-sm">
        If the account needs verification, a new link is on its way.
      </p>
    )
  }

  return (
    <form
      method="post"
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        resend.mutate(email.trim())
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
      <FormError message={resend.error?.message} />
      <Button type="submit" size="lg" disabled={resend.isPending}>
        {resend.isPending ? 'Sending…' : 'Send a new link'}
      </Button>
    </form>
  )
}
