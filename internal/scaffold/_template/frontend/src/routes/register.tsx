import { createFileRoute, Link } from '@tanstack/react-router'

import { AuthCard } from '#/features/auth/components/auth-card'
import { RegisterForm } from '#/features/auth/components/register-form'

export const Route = createFileRoute('/register')({ component: RegisterPage })

function RegisterPage() {
  return (
    <AuthCard
      title="Create account"
      description="We will email you a link to verify your address."
    >
      <RegisterForm />
      <p className="text-sm text-muted-foreground">
        Already have an account?{' '}
        <Link to="/login" className="text-foreground underline">
          Sign in
        </Link>
      </p>
    </AuthCard>
  )
}
