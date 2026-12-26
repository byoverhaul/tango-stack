import { apiFetch, hasSessionCookie } from '#/lib/api'

export interface SessionUser {
  id: number
  username: string
  email: string
  role: 'user' | 'admin'
  email_verified: boolean
  pending_email?: string
}

interface MessageResponse {
  message: string
}

export function fetchMe(signal?: AbortSignal) {
  return apiFetch<SessionUser>('/api/auth/me', { signal })
}

export function loginRequest(credentials: { email: string; password: string }) {
  return apiFetch<MessageResponse>('/api/auth/login', {
    method: 'POST',
    body: credentials,
  })
}

export function registerRequest(account: {
  username: string
  email: string
  password: string
}) {
  return apiFetch<MessageResponse & { email: string }>('/api/auth/register', {
    method: 'POST',
    body: account,
  })
}

export function verifyEmailRequest(token: string) {
  return apiFetch<MessageResponse>('/api/auth/verify-email', {
    method: 'POST',
    body: { token },
  })
}

export function resendVerificationRequest(email: string) {
  return apiFetch<MessageResponse>('/api/auth/resend-verification', {
    method: 'POST',
    body: { email },
  })
}

export async function logoutRequest() {
  if (!hasSessionCookie()) return
  await apiFetch<MessageResponse>('/api/auth/logout', { method: 'POST' })
}
