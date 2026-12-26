package scaffold

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func renderFrontendFiles(data renderData) ([]renderedFile, error) {
	f := data.Features
	var files []renderedFile

	pkgJSON, err := buildFrontendPackageJSON(f)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/package.json", content: pkgJSON})

	viteConfig, err := renderTextTemplate("vite.config.ts", viteConfigTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/vite.config.ts", content: viteConfig})

	dockerfile, err := renderTextTemplate("frontend/Dockerfile", frontendDockerfileTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/Dockerfile", content: dockerfile})

	routerTSX, err := renderTextTemplate("router.tsx", routerTSXTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/src/router.tsx", content: routerTSX})

	rootTSX, err := renderTextTemplate("__root.tsx", rootTSXTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/src/routes/__root.tsx", content: rootTSX})

	indexTSX, err := renderTextTemplate("index.tsx", indexTSXTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/src/routes/index.tsx", content: indexTSX})

	if !f.Backend.Auth {
		headerTSX, err := renderTextTemplate("site-header.tsx", minimalSiteHeaderTmpl, data)
		if err != nil {
			return nil, err
		}

		files = append(files, renderedFile{path: "frontend/src/components/site-header.tsx", content: headerTSX})
		files = append(files, renderedFile{path: "frontend/src/routeTree.gen.ts", content: minimalRouteTreeGen})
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

	if !f.Frontend.Shadcn {
		if f.Frontend.Tailwind {
			files = append(files, renderedFile{path: "frontend/src/styles.css", content: tailwindOnlyStylesCSS})
		} else {
			files = append(files, renderedFile{path: "frontend/src/styles.css", content: plainStylesCSS})
		}
	}

	if f.Frontend.TanStack.Form {
		files = append(files, renderedFile{path: "frontend/src/integrations/tanstack-form/index.ts", content: tanstackFormIntegrationTS})
	}

	if f.Frontend.TanStack.Table {
		files = append(files, renderedFile{path: "frontend/src/integrations/tanstack-table/index.ts", content: tanstackTableIntegrationTS})
	}

	if f.Frontend.TanStack.Store {
		files = append(files, renderedFile{path: "frontend/src/integrations/tanstack-store/index.ts", content: tanstackStoreIntegrationTS})
	}

	agentsMD, err := renderTextTemplate("frontend/AGENTS.md", frontendAgentsTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "frontend/AGENTS.md", content: agentsMD})

	return files, nil
}

type orderedKV struct {
	key   string
	value string
}

func marshalStringMapSorted(m map[string]string) string {
	keys := slices.Sorted(maps.Keys(m))
	lines := make([]string, 0, len(keys))

	for _, k := range keys {
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(m[k])
		lines = append(lines, fmt.Sprintf("    %s: %s", kb, vb))
	}

	return strings.Join(lines, ",\n")
}

func marshalOrderedKV(items []orderedKV) string {
	lines := make([]string, 0, len(items))

	for _, item := range items {
		kb, _ := json.Marshal(item.key)
		vb, _ := json.Marshal(item.value)
		lines = append(lines, fmt.Sprintf("    %s: %s", kb, vb))
	}

	return strings.Join(lines, ",\n")
}

func buildFrontendPackageJSON(f Features) (string, error) {
	scripts := []orderedKV{
		{"dev", "vite dev --port 3000"},
		{"generate-routes", "tsr generate"},
		{"build", "vite build"},
		{"start", "bun .output/server/index.mjs"},
	}

	if f.Frontend.Vitest {
		scripts = append(scripts, orderedKV{"test", "vitest run"})
	}

	if f.Frontend.Playwright {
		scripts = append(scripts, orderedKV{"test:e2e", "playwright test"})
	}

	if f.Frontend.Biome {
		scripts = append(scripts,
			orderedKV{"lint", "biome lint ."},
			orderedKV{"format", "biome check --write ."},
			orderedKV{"check", "biome check ."},
		)
	}

	scripts = append(scripts, orderedKV{"typecheck", "tsc --noEmit"})

	deps := map[string]string{
		"@tanstack/react-router": "1.171.0",
		"@tanstack/react-start":  "1.170.1",
		"react":                  "^19.3.1",
		"react-dom":              "^19.3.1",
	}

	if f.Frontend.TanStack.Query {
		deps["@tanstack/react-query"] = "5.108.7"
		deps["@tanstack/react-router-ssr-query"] = "1.167.3"
	}

	if f.Frontend.TanStack.Form {
		deps["@tanstack/react-form"] = "^1.33.6"
	}

	if f.Frontend.TanStack.Table {
		deps["@tanstack/react-table"] = "^9.3.5"
	}

	if f.Frontend.TanStack.Store {
		deps["@tanstack/react-store"] = "^0.11.4"
	}

	if f.Frontend.Tailwind {
		deps["@tailwindcss/vite"] = "^4.3.5"
		deps["tailwindcss"] = "^4.3.5"
	}

	if f.Frontend.Shadcn {
		deps["@base-ui/react"] = "^1.9.0"
		deps["class-variance-authority"] = "^0.7.1"
		deps["cn"] = "^0.5.2"
		deps["tw-animate-css"] = "^1.3.6"
	}

	devDeps := map[string]string{
		"@tanstack/router-cli": "^1.168.2",
		"@types/node":          "26.6.6",
		"@types/react":         "^19.3.0",
		"@types/react-dom":     "^19.3.0",
		"@vitejs/plugin-react": "^6.3.1",
		"nitro":                "^3.0.261103-rc",
		"typescript":           "7.0.2",
		"vite":                 "^8.4.2",
	}

	if f.Frontend.TanStack.Devtools {
		devDeps["@tanstack/devtools-vite"] = "0.8.7"
		devDeps["@tanstack/react-devtools"] = "0.10.15"
		devDeps["@tanstack/react-router-devtools"] = "1.167.5"

		if f.Frontend.TanStack.Query {
			devDeps["@tanstack/react-query-devtools"] = "5.108.7"
		}
	}

	if f.Frontend.Biome {
		devDeps["@biomejs/biome"] = "2.6.7"
	}

	if f.Frontend.Vitest {
		devDeps["@testing-library/dom"] = "^10.4.2"
		devDeps["@testing-library/react"] = "^16.3.3"
		devDeps["jsdom"] = "31.0.1"
		devDeps["vitest"] = "5.1.2"
	}

	if f.Frontend.Playwright {
		devDeps["@playwright/test"] = "^1.65.1"
	}

	trusted := []string{`"esbuild"`}
	if f.Frontend.Tailwind {
		trusted = append(trusted, `"lightningcss"`)
	}

	trustedBlock := "    " + strings.Join(trusted, ",\n    ")

	return fmt.Sprintf(`{
  "name": "frontend",
  "private": true,
  "type": "module",
  "packageManager": "bun@1.4.5",
  "engines": {
    "node": "^26.13.1"
  },
  "imports": {
    "#/*": "./src/*"
  },
  "scripts": {
%s
  },
  "dependencies": {
%s
  },
  "devDependencies": {
%s
  },
  "trustedDependencies": [
%s
  ]
}
`, marshalOrderedKV(scripts), marshalStringMapSorted(deps), marshalStringMapSorted(devDeps), trustedBlock), nil
}

const viteConfigTmpl = `<%if .Features.Frontend.Tailwind -%>
import tailwindcss from '@tailwindcss/vite'
<%end -%>
<%if .Features.Frontend.TanStack.Devtools -%>
import { devtools } from '@tanstack/devtools-vite'
<%end -%>
import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import viteReact from '@vitejs/plugin-react'
import { nitro } from 'nitro/vite'
<%if .Features.Frontend.Vitest -%>
import { configDefaults, defineConfig } from 'vitest/config'
<%else -%>
import { defineConfig } from 'vite'
<%end -%>

export default defineConfig(({ command<%if .Features.Frontend.Vitest%>, mode<%end%> }) => ({
  resolve: { tsconfigPaths: true },
  server: {
    watch: {
      // Bind mounts can drop inotify events, so Docker development polls.
      usePolling: process.env.VITE_USE_POLLING === 'true',
      interval: 300,
    },
  },
  plugins:
<%- if .Features.Frontend.Vitest%>
    mode === 'test'
      ? [viteReact()]
      : [
<%- if .Features.Frontend.TanStack.Devtools%>
          devtools(),
<%- end%>
<%- if .Features.Frontend.Tailwind%>
          tailwindcss(),
<%- end%>
          tanstackStart(),
          ...(command === 'build' ? [nitro()] : []),
          viteReact(),
        ],
  test: {
    environment: 'jsdom',
<%- if .Features.Frontend.Playwright%>
    exclude: [...configDefaults.exclude, 'e2e/**'],
<%- else%>
    exclude: [...configDefaults.exclude],
<%- end%>
  },
<%- else%>
    [
<%- if .Features.Frontend.TanStack.Devtools%>
      devtools(),
<%- end%>
<%- if .Features.Frontend.Tailwind%>
      tailwindcss(),
<%- end%>
      tanstackStart(),
      ...(command === 'build' ? [nitro()] : []),
      viteReact(),
    ],
<%- end%>
}))
`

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

const routerTSXTmpl = `import { createRouter } from '@tanstack/react-router'
<%- if .Features.Frontend.TanStack.Query%>
import { setupRouterSsrQueryIntegration } from '@tanstack/react-router-ssr-query'

import { getContext } from '#/integrations/tanstack-query/root-provider'
<%- end%>
import { routeTree } from './routeTree.gen'

export function getRouter() {
<%- if .Features.Frontend.TanStack.Query%>
  const context = getContext()

  const router = createRouter({
    routeTree,
    context,
    scrollRestoration: true,
    defaultPreload: 'intent',
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFound,
  })

  setupRouterSsrQueryIntegration({ router, queryClient: context.queryClient })

  return router
<%- else%>
  return createRouter({
    routeTree,
    scrollRestoration: true,
    defaultPreload: 'intent',
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFound,
  })
<%- end%>
}

function NotFound() {
  return (
<%- if .Features.Frontend.Tailwind%>
    <main className="mx-auto max-w-5xl px-6 py-16">
      <h1 className="text-2xl font-semibold">Page not found</h1>
    </main>
<%- else%>
    <main className="page-main">
      <h1 className="page-title">Page not found</h1>
    </main>
<%- end%>
  )
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
`

const rootTSXTmpl = `<%if .Features.Frontend.TanStack.Devtools -%>
import { TanStackDevtools } from '@tanstack/react-devtools'
<%end -%>
<%if .Features.Frontend.TanStack.Query -%>
import type { QueryClient } from '@tanstack/react-query'
<%end -%>
import {
  <%if .Features.Frontend.TanStack.Query%>createRootRouteWithContext<%else%>createRootRoute<%end%>,
  HeadContent,
  Scripts,
} from '@tanstack/react-router'
<%if .Features.Frontend.TanStack.Devtools -%>
import { TanStackRouterDevtoolsPanel } from '@tanstack/react-router-devtools'
<%end -%>
import type { ReactNode } from 'react'

import { SiteHeader } from '#/components/site-header'
<%- if and .Features.Frontend.TanStack.Devtools .Features.Frontend.TanStack.Query%>
import TanStackQueryDevtools from '#/integrations/tanstack-query/devtools'
<%- end%>
import { APP_NAME } from '#/lib/app'
import appCss from '../styles.css?url'
<%- if .Features.Frontend.TanStack.Query%>

interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
<%- else%>

export const Route = createRootRoute({
<%- end%>
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      { title: APP_NAME },
    ],
    links: [
      { rel: 'stylesheet', href: appCss },
      { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
    ],
  }),
  shellComponent: RootDocument,
})

function RootDocument({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <head>
        <HeadContent />
      </head>
      <body>
        <SiteHeader />
        {children}
<%- if .Features.Frontend.TanStack.Devtools%>
        {import.meta.env.DEV ? (
          <TanStackDevtools
            config={{ position: 'bottom-right' }}
            plugins={[
              {
                name: 'TanStack Router',
                render: <TanStackRouterDevtoolsPanel />,
              },
<%- if .Features.Frontend.TanStack.Query%>
              TanStackQueryDevtools,
<%- end%>
            ]}
          />
        ) : null}
<%- end%>
        <Scripts />
      </body>
    </html>
  )
}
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
<%- if .Features.Frontend.TanStack.Form%>
  {
    path: 'frontend/src/integrations/tanstack-form/index.ts',
    description: 'TanStack Form hook setup.',
  },
<%- end%>
<%- if .Features.Frontend.TanStack.Table%>
  {
    path: 'frontend/src/integrations/tanstack-table/index.ts',
    description: 'TanStack Table helpers.',
  },
<%- end%>
<%- if .Features.Frontend.TanStack.Store%>
  {
    path: 'frontend/src/integrations/tanstack-store/index.ts',
    description: 'TanStack Store setup.',
  },
<%- end%>
  {
    path: 'backend/internal/adapter/http/router/router.go',
    description: 'Every HTTP route the API serves.',
  },
]

function HomePage() {
  return (
<%- if .Features.Frontend.Tailwind%>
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
    <main className="page-main">
      <h1 className="page-title">{APP_NAME}</h1>
      <p className="page-lead">
        TanStack Start in front, a Clean Architecture Go API behind. Ready for
        your routes and domain packages.
      </p>
      <h2 className="section-title">Where to start</h2>
      <ul className="start-list">
        {startingPoints.map(({ path, description }) => (
          <li key={path} className="start-item">
            <code className="start-path">{path}</code>
            <span className="start-desc">{description}</span>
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
<%- if .Features.Frontend.Tailwind%>
    <header className="border-b">
      <nav className="mx-auto flex h-14 max-w-5xl items-center gap-2 px-6">
        <Link to="/" className="mr-auto font-semibold">
          {APP_NAME}
        </Link>
      </nav>
    </header>
<%- else%>
    <header className="site-header">
      <nav className="site-nav">
        <Link to="/" className="brand">
          {APP_NAME}
        </Link>
      </nav>
    </header>
<%- end%>
  )
}
`

const minimalRouteTreeGen = `/* eslint-disable */

// @ts-nocheck

// noinspection JSUnusedGlobalSymbols

// This file was automatically generated by TanStack Router.
// You should NOT make any changes in this file as it will be overwritten.
// Additionally, you should also exclude this file from your linter and/or formatter to prevent it from being checked or modified.

import { Route as rootRouteImport } from './routes/__root'
import { Route as IndexRouteImport } from './routes/index'

const IndexRoute = IndexRouteImport.update({
  id: '/',
  path: '/',
  getParentRoute: () => rootRouteImport,
} as any)

export interface FileRoutesByFullPath {
  '/': typeof IndexRoute
}
export interface FileRoutesByTo {
  '/': typeof IndexRoute
}
export interface FileRoutesById {
  __root__: typeof rootRouteImport
  '/': typeof IndexRoute
}
export interface FileRouteTypes {
  fileRoutesByFullPath: FileRoutesByFullPath
  fullPaths: '/'
  fileRoutesByTo: FileRoutesByTo
  to: '/'
  id: '__root__' | '/'
  fileRoutesById: FileRoutesById
}
export interface RootRouteChildren {
  IndexRoute: typeof IndexRoute
}

declare module '@tanstack/react-router' {
  interface FileRoutesByPath {
    '/': {
      id: '/'
      path: '/'
      fullPath: '/'
      preLoaderRoute: typeof IndexRouteImport
      parentRoute: typeof rootRouteImport
    }
  }
}

const rootRouteChildren: RootRouteChildren = {
  IndexRoute: IndexRoute,
}
export const routeTree = rootRouteImport
  ._addFileChildren(rootRouteChildren)
  ._addFileTypes<FileRouteTypes>()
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

const tailwindOnlyStylesCSS = `@import 'tailwindcss';

:root {
  color-scheme: light dark;
  --muted-foreground: oklch(0.5 0 0);
}

@media (prefers-color-scheme: dark) {
  :root {
    --muted-foreground: oklch(0.708 0 0);
  }
}

@theme inline {
  --color-muted-foreground: var(--muted-foreground);
}

@layer base {
  body {
    @apply antialiased;
  }
}
`

const plainStylesCSS = `:root {
  color-scheme: light dark;
  --bg: #ffffff;
  --fg: #111827;
  --muted: #6b7280;
  --border: #e5e7eb;
}

@media (prefers-color-scheme: dark) {
  :root {
    --bg: #0f172a;
    --fg: #f8fafc;
    --muted: #94a3b8;
    --border: rgba(255, 255, 255, 0.12);
  }
}

* {
  box-sizing: border-box;
}

body {
  margin: 0;
  font-family: system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI',
    sans-serif;
  background: var(--bg);
  color: var(--fg);
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
}

.site-header {
  border-bottom: 1px solid var(--border);
}

.site-nav {
  max-width: 64rem;
  height: 3.5rem;
  margin: 0 auto;
  padding: 0 1.5rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.brand {
  color: inherit;
  font-weight: 600;
  text-decoration: none;
}

.page-main {
  max-width: 64rem;
  margin: 0 auto;
  padding: 4rem 1.5rem;
}

.page-title {
  margin: 0;
  font-size: 1.875rem;
  font-weight: 600;
  letter-spacing: -0.025em;
}

.page-lead {
  margin: 0.75rem 0 0;
  max-width: 65ch;
  color: var(--muted);
}

.section-title {
  margin: 3rem 0 0;
  font-size: 0.875rem;
  font-weight: 500;
}

.start-list {
  margin: 0.75rem 0 0;
  padding: 0;
  list-style: none;
  border-top: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
}

.start-item {
  display: grid;
  gap: 0.25rem;
  padding: 1rem 0;
  border-bottom: 1px solid var(--border);
}

.start-item:last-child {
  border-bottom: none;
}

@media (min-width: 768px) {
  .start-item {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.start-path {
  font-size: 0.875rem;
  word-break: break-all;
}

.start-desc {
  font-size: 0.875rem;
  color: var(--muted);
}
`

const tanstackFormIntegrationTS = `import { createFormHook, createFormHookContexts } from '@tanstack/react-form'

export const { fieldContext, formContext, useFieldContext, useFormContext } =
  createFormHookContexts()

export const { useAppForm } = createFormHook({
  fieldComponents: {},
  formComponents: {},
  fieldContext,
  formContext,
})
`

const tanstackTableIntegrationTS = `export {
  type ColumnDef,
  createCoreRowModel,
  flexRender,
  type TableOptions,
  useTable,
} from '@tanstack/react-table'
`

const tanstackStoreIntegrationTS = `import { Store } from '@tanstack/react-store'

export function createAppStore<T>(initialState: T): Store<T> {
  return new Store<T>(initialState)
}
`

const frontendAgentsTmpl = `# Frontend guidelines

TanStack Start (React, Vite, Nitro) with TanStack Router<%if .Features.Frontend.TanStack.Query%> and Query<%end%><%if .Features.Frontend.Tailwind%>, Tailwind CSS<%end%><%if .Features.Frontend.Shadcn%>, and shadcn/ui on Base UI<%end%>. The [root guide](../AGENTS.md) also applies here.

## Structure

- ` + "`src/routes/`" + `: file-based routes.<%if .Features.Backend.Auth%> Pages under ` + "`_authed`" + ` require a session.<%end%>
<%- if .Features.Backend.Auth%>
- ` + "`src/features/<feature>/`" + `: API calls, queries, and components of one feature.
<%- end%>
- ` + "`src/components/`" + `: shared components.<%if .Features.Frontend.Shadcn%> ` + "`ui/`" + ` holds shadcn/ui primitives.<%end%>
- ` + "`src/lib/api.ts`" + `: the only way to call the Go API.

` + "`src/routeTree.gen.ts`" + ` is generated. Do not edit it.

## Commands

- ` + "`bun run dev`" + `: start Vite on port 3000.
<%- if .Features.Frontend.Biome%>
- ` + "`bun run check`" + `: check formatting and lint rules. ` + "`bun run format`" + ` fixes them.
<%- end%>
- ` + "`bun run typecheck`" + `: run the TypeScript compiler.
<%- if .Features.Frontend.Vitest%>
- ` + "`bun run test`" + `: run the Vitest unit tests.
<%- end%>
<%- if .Features.Frontend.Playwright%>
- ` + "`bun run test:e2e`" + `: run Playwright against the running Compose stack.
<%- end%>

## Conventions

- Use kebab-case filenames and the ` + "`#/*`" + ` alias for ` + "`src/`" + `.
<%- if .Features.Frontend.Shadcn%>
- Add components with ` + "`bunx shadcn@latest add <name>`" + `. Compose links and triggers
  with the Base UI ` + "`render`" + ` prop.
- Use the color tokens in ` + "`src/styles.css`" + ` instead of fixed colors.
<%- end%>
<%- if .Features.Frontend.TanStack.Query%>
- Load data in the browser with TanStack Query.
<%- end%>
<%- if .Features.Frontend.Vitest%>
- Place ` + "`*.test.ts`" + ` files beside the code they cover.
<%- end%>
`
