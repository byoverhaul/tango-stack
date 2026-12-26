import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ApiError, apiFetch } from '#/lib/api'

const fetchMock = vi.fn<typeof fetch>()

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
  document.cookie = '__TANGO_NAME___csrf=csrf-token'
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('apiFetch', () => {
  it('sends credentials and mirrors the CSRF cookie on unsafe requests', async () => {
    fetchMock.mockResolvedValueOnce(Response.json({ ok: true }))

    await apiFetch('/api/users/me', {
      method: 'PATCH',
      body: { username: 'new_name' },
    })

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/users/me'),
      expect.objectContaining({
        credentials: 'include',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': 'csrf-token',
        },
      }),
    )
  })

  it('refreshes once and replays the request when the access token expired', async () => {
    fetchMock
      .mockResolvedValueOnce(
        Response.json({ error: 'unauthorized' }, { status: 401 }),
      )
      .mockResolvedValueOnce(Response.json({ message: 'refreshed' }))
      .mockResolvedValueOnce(Response.json({ id: 1 }))

    await expect(apiFetch('/api/auth/me')).resolves.toEqual({ id: 1 })
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[1][0]).toContain('/api/auth/refresh')
  })

  it('throws the 401 without looping when the refresh fails', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        Response.json({ error: 'unauthorized' }, { status: 401 }),
      ),
    )

    await expect(apiFetch('/api/auth/me')).rejects.toMatchObject({
      status: 401,
    })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('issues a single refresh for concurrent 401s', async () => {
    let refreshCalls = 0

    fetchMock.mockImplementation((input) => {
      if (String(input).includes('/api/auth/refresh')) {
        refreshCalls += 1
        return Promise.resolve(Response.json({ message: 'refreshed' }))
      }

      return Promise.resolve(
        refreshCalls > 0
          ? Response.json({ ok: true })
          : Response.json({ error: 'unauthorized' }, { status: 401 }),
      )
    })

    await Promise.all([apiFetch('/api/auth/me'), apiFetch('/api/users')])

    expect(refreshCalls).toBe(1)
  })

  it('surfaces a login 401 without attempting a refresh', async () => {
    fetchMock.mockResolvedValueOnce(
      Response.json({ error: 'invalid credentials' }, { status: 401 }),
    )

    const login = apiFetch('/api/auth/login', { method: 'POST', body: {} })

    await expect(login).rejects.toEqual(
      new ApiError(401, 'invalid credentials'),
    )
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
