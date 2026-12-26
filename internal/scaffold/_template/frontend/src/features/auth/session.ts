import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'

import type { SessionUser } from '#/features/auth/api'
import { fetchMe, logoutRequest } from '#/features/auth/api'
import { ApiError, hasSessionCookie } from '#/lib/api'

/** The signed-in user, or null. Being signed out is a result, not an error. */
export const sessionQueryOptions = queryOptions({
  queryKey: ['session'],
  retry: false,
  staleTime: 60_000,
  queryFn: async ({ signal }): Promise<SessionUser | null> => {
    if (!hasSessionCookie()) return null

    try {
      return await fetchMe(signal)
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) return null
      throw error
    }
  },
})

/** Runs only in the browser: the server render has no access to the session. */
export function useSession() {
  return useQuery({
    ...sessionQueryOptions,
    enabled: typeof window !== 'undefined',
  })
}

export function useLogout() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  return useMutation({
    mutationFn: logoutRequest,
    onSuccess: async () => {
      queryClient.setQueryData(sessionQueryOptions.queryKey, null)
      await navigate({ to: '/login' })
      queryClient.removeQueries({ type: 'inactive' })
    },
  })
}
