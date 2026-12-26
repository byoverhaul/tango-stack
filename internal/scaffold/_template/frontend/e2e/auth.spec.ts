import type { APIRequestContext } from '@playwright/test'
import { expect, test } from '@playwright/test'

const MAILPIT_URL = process.env.E2E_MAILPIT_URL ?? 'http://localhost:8025'

/** The link points at the configured frontend, so only its path is reused. */
async function verificationPath(request: APIRequestContext, email: string) {
  let path = ''

  await expect(async () => {
    const response = await request.get(
      `${MAILPIT_URL}/view/latest.txt?query=${encodeURIComponent(`to:${email} subject:verify`)}`,
    )
    const link = /https?:\/\/\S+\/verify-email#token=\S+/.exec(
      await response.text(),
    )?.[0]
    expect(link).toBeDefined()

    const url = new URL(link as string)
    path = url.pathname + url.hash
  }).toPass({ timeout: 30_000 })

  return path
}

test('a new user can register, verify, sign in, and sign out', async ({
  page,
  request,
}) => {
  const username = `e2e_${Date.now()}`
  const email = `${username}@example.com`
  const password = 'correct-horse-battery'

  await page.goto('/register')
  await page.waitForLoadState('networkidle')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page
    .getByRole('main')
    .getByRole('button', { name: 'Create account' })
    .click()
  await expect(page.getByRole('status')).toContainText(email)

  await page.goto(await verificationPath(request, email))
  await page.getByRole('button', { name: 'Verify email' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Sign in' }).click()

  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('main').getByRole('button', { name: 'Sign in' }).click()

  await expect(page).toHaveURL(/\/dashboard$/)
  await expect(page.getByRole('main')).toContainText(username)

  await page.reload()
  await expect(page.getByRole('main')).toContainText(username)

  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login$/)

  await page.goto('/dashboard')
  await expect(page).toHaveURL(/\/login\?redirect=/)
})
