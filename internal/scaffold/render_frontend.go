package scaffold

func renderFrontendFiles(data renderData) ([]renderedFile, error) {
	f := data.Features
	var files []renderedFile

	dockerfile, err := renderTextTemplate("frontend/Dockerfile", frontendDockerfileTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/Dockerfile", content: dockerfile})

	indexTSX, err := renderTextTemplate("index.tsx", indexTSXTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/src/routes/index.tsx", content: indexTSX})

	if f.Frontend.Vitest {
		vitestConfig, err := renderTextTemplate("vitest.config.ts", vitestConfigTmpl, data)
		if err != nil {
			return nil, err
		}

		files = append(files, renderedFile{path: "frontend/vitest.config.ts", content: vitestConfig})
	}

	if !f.Backend.Auth {
		headerTSX, err := renderTextTemplate("site-header.tsx", minimalSiteHeaderTmpl, data)
		if err != nil {
			return nil, err
		}

		files = append(files, renderedFile{path: "frontend/src/components/site-header.tsx", content: headerTSX})
		files = append(files, renderedFile{path: "frontend/src/lib/api.ts", content: minimalAPITS})

		if f.Frontend.Vitest {
			files = append(files, renderedFile{path: "frontend/src/lib/api.test.ts", content: minimalAPITestTS})
		}

		if f.Frontend.Playwright {
			smokeSpec, err := renderTextTemplate("smoke.spec.ts", smokeE2ESpecTmpl, data)
			if err != nil {
				return nil, err
			}

			files = append(files, renderedFile{path: "frontend/e2e/smoke.spec.ts", content: smokeSpec})
		}
	}

	agentsMD, err := renderTextTemplate("frontend/AGENTS.md", frontendAgentsTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/AGENTS.md", content: agentsMD})

	return files, nil
}

const frontendDockerfileTmpl = `FROM oven/bun:1.4.5-alpine AS dependencies
WORKDIR /app
COPY package.json bun.lock* ./
RUN if [ -f bun.lock ]; then bun install --frozen-lockfile; else bun install; fi

FROM dependencies AS development
# Runs as uid 1000 so files written to the bind mount are not owned by root.
# The node_modules volume copies this ownership when Docker creates it.
RUN chown -R bun:bun /app
USER bun
COPY --chown=bun:bun . .
EXPOSE 3000
CMD ["bun", "run", "dev", "--host", "0.0.0.0"]

FROM dependencies AS build
# Empty means same-origin: the browser calls /api through the gateway.
ARG VITE_API_URL=""
ENV VITE_API_URL=$VITE_API_URL \
    NITRO_PRESET=node-server
COPY . .
RUN bun run build

FROM oven/bun:1.4.5-alpine AS production
ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=3000
WORKDIR /app
COPY --from=build --chown=bun:bun /app/.output ./.output
USER bun
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/ || exit 1
CMD ["bun", ".output/server/index.mjs"]
`

const vitestConfigTmpl = `import viteReact from '@vitejs/plugin-react'
import { configDefaults, defineConfig } from 'vitest/config'

export default defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [viteReact()],
  test: {
    environment: 'jsdom',
<%- if .Features.Frontend.Playwright%>
    exclude: [...configDefaults.exclude, 'e2e/**'],
<%- else%>
    exclude: [...configDefaults.exclude],
<%- end%>
  },
})
`

const indexTSXTmpl = `import { createFileRoute } from '@tanstack/react-router'

import { APP_NAME } from '#/lib/app'

export const Route = createFileRoute('/')({ component: HomePage })

const startingPoints = [
  {
    path: 'frontend/src/routes/index.tsx',
    description: 'This page. Add files beside it to add routes.',
  },
<%- if .Features.Backend.Auth%>
  {
    path: 'frontend/src/features/auth',
    description: 'A complete feature: API calls, session query, and forms.',
  },
  {
    path: 'backend/internal/user',
    description: 'A core package: entities and use cases, no framework code.',
  },
<%- end%>
  {
    path: '<%.Features.BackendRouterPath%>',
    description: 'Every HTTP route the API serves.',
  },
]

function HomePage() {
  return (
<%- if not .Features.UseBlankTanStack%>
    <main className="mx-auto max-w-5xl px-6 py-16">
      <h1 className="text-3xl font-semibold tracking-tight">{APP_NAME}</h1>
      <p className="mt-3 max-w-prose text-muted-foreground">
<%- if .Features.Backend.Auth%>
        TanStack Start in front, a Clean Architecture Go API behind. Accounts,
        email verification, and sessions already work.
<%- else%>
        TanStack Start in front, a Clean Architecture Go API behind. Ready for
        your routes and domain packages.
<%- end%>
      </p>
      <h2 className="mt-12 text-sm font-medium">Where to start</h2>
      <ul className="mt-3 divide-y border-y">
        {startingPoints.map(({ path, description }) => (
          <li key={path} className="grid gap-1 py-4 md:grid-cols-2">
            <code className="text-sm break-all">{path}</code>
            <span className="text-sm text-muted-foreground">{description}</span>
          </li>
        ))}
      </ul>
    </main>
<%- else%>
    <main style={{ maxWidth: '64rem', margin: '0 auto', padding: '4rem 1.5rem' }}>
      <h1 style={{ fontSize: '1.875rem', fontWeight: 600 }}>{APP_NAME}</h1>
      <p style={{ marginTop: '0.75rem', maxWidth: '65ch' }}>
        TanStack Start in front, a Clean Architecture Go API behind. Ready for
        your routes and domain packages.
      </p>
      <h2 style={{ marginTop: '3rem', fontSize: '0.875rem', fontWeight: 500 }}>
        Where to start
      </h2>
      <ul style={{ marginTop: '0.75rem', padding: 0, listStyle: 'none' }}>
        {startingPoints.map(({ path, description }) => (
          <li key={path} style={{ padding: '0.75rem 0' }}>
            <code>{path}</code> — <span>{description}</span>
          </li>
        ))}
      </ul>
    </main>
<%- end%>
  )
}
`

const minimalSiteHeaderTmpl = `import { Link } from '@tanstack/react-router'

import { APP_NAME } from '#/lib/app'

export function SiteHeader() {
  return (
<%- if not .Features.UseBlankTanStack%>
    <header className="border-b">
      <nav className="mx-auto flex h-14 max-w-5xl items-center gap-2 px-6">
        <Link to="/" className="mr-auto font-semibold">
          {APP_NAME}
        </Link>
      </nav>
    </header>
<%- else%>
    <header style={{ borderBottom: '1px solid #e5e7eb' }}>
      <nav
        style={{
          maxWidth: '64rem',
          height: '3.5rem',
          margin: '0 auto',
          padding: '0 1.5rem',
          display: 'flex',
          alignItems: 'center',
        }}
      >
        <Link to="/" style={{ fontWeight: 600, textDecoration: 'none' }}>
          {APP_NAME}
        </Link>
      </nav>
    </header>
<%- end%>
  )
}
`

const minimalAPITS = `export const API_BASE_URL: string =
  (import.meta.env.VITE_API_URL as string | undefined) ??
  'http://localhost:8080'

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

interface ApiFetchOptions {
  method?: string
  body?: unknown
  signal?: AbortSignal
}

function isErrorPayload(value: unknown): value is { error: string } {
  return (
    typeof value === 'object' &&
    value !== null &&
    'error' in value &&
    typeof value.error === 'string'
  )
}

export async function apiFetch<T>(
  path: string,
  { method = 'GET', body, signal }: ApiFetchOptions = {},
): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  const response = await fetch(` + "`${API_BASE_URL}${path}`" + `, {
    method,
    headers,
    credentials: 'include',
    signal,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

  if (!response.ok) {
    const payload: unknown = await response.json().catch(() => null)

    throw new ApiError(
      response.status,
      isErrorPayload(payload)
        ? payload.error
        : ` + "`request failed with status ${response.status}`" + `,
    )
  }

  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}
`

const minimalAPITestTS = `import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ApiError, apiFetch } from '#/lib/api'

const fetchMock = vi.fn<typeof fetch>()

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('apiFetch', () => {
  it('sends JSON requests to the API base URL', async () => {
    fetchMock.mockResolvedValueOnce(Response.json({ status: 'ok' }))

    await expect(apiFetch('/api/health')).resolves.toEqual({ status: 'ok' })
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/health'),
      expect.objectContaining({
        method: 'GET',
        credentials: 'include',
      }),
    )
  })

  it('throws ApiError on non-2xx responses', async () => {
    fetchMock.mockResolvedValueOnce(
      Response.json({ error: 'bad request' }, { status: 400 }),
    )

    await expect(
      apiFetch('/api/example', { method: 'POST', body: { ok: false } }),
    ).rejects.toEqual(new ApiError(400, 'bad request'))
  })
})
`

const smokeE2ESpecTmpl = `import { expect, test } from '@playwright/test'

test('home page and API health check respond', async ({ page, request }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    '<%.Title%>',
  )

  const response = await request.get('/api/health')
  expect(response.ok()).toBe(true)
  await expect(response.json()).resolves.toEqual({ status: 'ok' })
})
`

const frontendAgentsTmpl = `# Frontend guidelines

TanStack Start (React, Vite, Nitro) scaffolded with ` + "`@tanstack/cli`" + `<%if .Features.Frontend.TanStack.Query%>, TanStack Query<%end%><%if not .Features.UseBlankTanStack%>, Tailwind CSS<%end%><%if .Features.Frontend.Shadcn%>, and shadcn/ui<%end%>. The [root guide](../AGENTS.md) and [fullstack contract](../docs/fullstack-contract.md) also apply here.

## Structure

- ` + "`src/routes/`" + `: file-based routes.<%if .Features.Backend.Auth%> Pages under ` + "`_authed`" + ` require a session.<%end%>
<%- if .Features.Backend.Auth%>
- ` + "`src/features/<feature>/`" + `: API calls, queries, and components of one feature.
<%- end%>
- ` + "`src/components/`" + `: shared components.<%if .Features.Frontend.Shadcn%> ` + "`ui/`" + ` holds shadcn/ui primitives.<%end%>
- ` + "`src/lib/api.ts`" + `: the only way to call the Go API (includes ` + "`credentials: 'include'`" + `<%if .Features.Backend.Auth%> and double-submit ` + "`X-CSRF-Token`" + `<%end%>).
- ` + "`.cta.json`" + `: tracks official ` + "`@tanstack/cli`" + ` add-ons installed in this frontend. Add more anytime with ` + "`bunx @tanstack/cli add`" + `.

` + "`src/routeTree.gen.ts`" + ` is generated. Do not edit it.

## Commands

- ` + "`bun run dev`" + `: start Vite on port 3000.
<%- if .Features.Frontend.Biome%>
- ` + "`bun run check`" + `: check formatting and lint rules. ` + "`bun run format`" + ` fixes them.
<%- end%>
- ` + "`bun run typecheck`" + `: regenerate routes (` + "`tsr generate`" + `) and run TypeScript.
<%- if .Features.Frontend.Vitest%>
- ` + "`bun run test`" + `: run Vitest unit tests (` + "`vitest.config.ts`" + `).
<%- end%>
<%- if .Features.Frontend.Playwright%>
- ` + "`bun run test:e2e`" + `: run Playwright against the running Compose stack.
<%- end%>

## Conventions

- Use kebab-case filenames and the ` + "`#/*`" + ` alias for ` + "`src/`" + `.
<%- if .Features.Frontend.Shadcn%>
- Add UI primitives with ` + "`bunx shadcn@latest add <name>`" + ` and merge classes with ` + "`cn`" + ` from ` + "`#/lib/utils`" + `.
- Use the color tokens in ` + "`src/styles.css`" + ` instead of fixed colors.
<%- end%>
<%- if .Features.Frontend.TanStack.Query%>
- Load API data in the browser with TanStack Query.
<%- end%>
<%- if .Features.Frontend.Vitest%>
- Place ` + "`*.test.ts`" + ` files beside the code they cover.
<%- end%>
`
