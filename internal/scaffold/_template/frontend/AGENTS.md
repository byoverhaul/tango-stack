# Frontend guidelines

TanStack Start (React, Vite, Nitro) with TanStack Router and Query, Tailwind CSS,
and shadcn/ui on Base UI. The [root guide](../AGENTS.md) also applies here.

## Structure

- `src/routes/`: file-based routes. Pages under `_authed` require a session.
- `src/features/<feature>/`: API calls, queries, and components of one feature.
- `src/components/`: shared components. `ui/` holds shadcn/ui primitives.
- `src/lib/api.ts`: the only way to call the Go API. It sends the session
  cookies, adds the CSRF header, and refreshes an expired session once.

`src/routeTree.gen.ts` is generated. Do not edit it.

## Commands

- `bun run dev`: start Vite on port 3000.
- `bun run check`: check formatting and lint rules. `bun run format` fixes them.
- `bun run typecheck`: run the TypeScript compiler.
- `bun run test`: run the Vitest unit tests.
- `bun run test:e2e`: run Playwright against the running Compose stack.

## Conventions

- Use kebab-case filenames and the `#/*` alias for `src/`.
- Add components with `bunx shadcn@latest add <name>`. Compose links and triggers
  with the Base UI `render` prop.
- Use the color tokens in `src/styles.css` instead of fixed colors.
- Load data in the browser with TanStack Query. The server render has no session,
  so signed-in routes set `ssr: false`.
- Place `*.test.ts` files beside the code they cover.
