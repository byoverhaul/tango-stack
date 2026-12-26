import { describe, expect, it } from 'vitest'

import { registrationError, safeRedirect } from '#/features/auth/validation'

describe('registrationError', () => {
  it.each([
    ['valid account', 'rifki_01', 'long-password', null],
    ['short username', 'ab', 'long-password', 'Username'],
    ['username with spaces', 'a b c', 'long-password', 'Username'],
    ['short password', 'rifki', 'short', 'Password'],
    ['password over 72 bytes', 'rifki', 'é'.repeat(37), 'Password'],
  ])('%s', (_, username, password, expected) => {
    const error = registrationError({ username, password })

    if (expected === null) expect(error).toBeNull()
    else expect(error).toContain(expected)
  })
})

describe('safeRedirect', () => {
  it.each([
    ['/dashboard?tab=1', '/dashboard?tab=1'],
    ['https://evil.example.com', undefined],
    ['//evil.example.com', undefined],
    ['/\\evil.example.com', undefined],
    [undefined, undefined],
  ])('%s', (value, expected) => {
    expect(safeRedirect(value)).toBe(expected)
  })
})
