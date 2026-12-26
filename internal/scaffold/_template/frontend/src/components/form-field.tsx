import type { ComponentProps } from 'react'
import { useId } from 'react'

import { Input } from '#/components/ui/input'
import { Label } from '#/components/ui/label'

interface FormFieldProps extends Omit<ComponentProps<'input'>, 'id'> {
  label: string
  hint?: string
}

export function FormField({ label, hint, ...props }: FormFieldProps) {
  const id = useId()

  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        aria-describedby={hint ? `${id}-hint` : undefined}
        {...props}
      />
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  )
}

export function FormError({ message }: { message?: string | null }) {
  if (!message) return null

  return (
    <p role="alert" className="text-sm text-destructive">
      {message}
    </p>
  )
}
