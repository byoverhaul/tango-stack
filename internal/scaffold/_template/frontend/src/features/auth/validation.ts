const USERNAME_PATTERN = /^[A-Za-z0-9_-]{3,50}$/

/** Mirrors the API's rules. bcrypt limits the password by bytes, not characters. */
export function registrationError(account: {
  username: string
  password: string
}): string | null {
  if (!USERNAME_PATTERN.test(account.username)) {
    return 'Username must be 3–50 letters, digits, underscores, or hyphens.'
  }

  const passwordBytes = new TextEncoder().encode(account.password).length
  if (passwordBytes < 12 || passwordBytes > 72) {
    return 'Password must be 12–72 bytes.'
  }

  return null
}

/** Accepts only same-site paths, so a crafted link cannot redirect elsewhere. */
export function safeRedirect(value: unknown): string | undefined {
  return typeof value === 'string' && /^\/(?![/\\])/.test(value)
    ? value
    : undefined
}
