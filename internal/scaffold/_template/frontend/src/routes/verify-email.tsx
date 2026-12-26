import { createFileRoute, useLocation } from '@tanstack/react-router'

import { AuthCard } from '#/features/auth/components/auth-card'
import { VerifyEmailPanel } from '#/features/auth/components/verify-email-panel'

/** Client-rendered: the token is in the URL fragment, which servers never see. */
export const Route = createFileRoute('/verify-email')({
  ssr: false,
  component: VerifyEmailPage,
})

function VerifyEmailPage() {
  const hash = useLocation({ select: (location) => location.hash })
  const token = new URLSearchParams(hash).get('token') ?? undefined

  return (
    <AuthCard
      title="Verify your email"
      description={
        token
          ? 'Confirm this address to activate your account.'
          : 'Enter your email to receive a new verification link.'
      }
    >
      <VerifyEmailPanel token={token} />
    </AuthCard>
  )
}
