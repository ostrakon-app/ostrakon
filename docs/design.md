# Design System — Ostrakon

**Vibe: Austere Indigo.** Dense information density, quiet confidence, zero noise. No decorative flourishes, no drop shadows — borders define depth. Live events use green exclusively.

## Tokens

All design tokens are CSS custom properties prefixed `--bc-*`, defined in `web/src/index.css`. Tailwind v4 maps them via `@theme`.

| Token | Dark | Light | Role |
|-------|------|-------|------|
| `--bc-background` | `#0f1117` | `#ffffff` | Page background |
| `--bc-surface` | `#161b27` | `#f8fafc` | Cards, sidebar, panels |
| `--bc-surface-elevated` | `#1c2333` | `#f1f5f9` | Modals, dropdowns, popovers |
| `--bc-surface-hover` | `#1e2535` | `#e2e8f0` | Hover state on surfaces |
| `--bc-border` | `#2a3347` | `#e2e8f0` | Default borders |
| `--bc-border-strong` | `#3d4f6b` | `#cbd5e1` | Interactive borders |
| `--bc-border-hover` | `#4a5f7a` | `#94a3b8` | Border on hover |
| `--bc-primary` | `#6366f1` | `#4f46e5` | CTAs, links, focus rings |
| `--bc-primary-hover` | `#818cf8` | `#4338ca` | Primary hover state |
| `--bc-primary-fg` | `#ffffff` | `#ffffff` | Text on primary bg |
| `--bc-accent-live` | `#4ade80` | `#16a34a` | Live/real-time indicator |
| `--bc-brand` | `#e07a4f` | `#b14d24` | Ostrakon brand mark only (`text-brand`), not a UI accent |
| `--bc-text-primary` | `#f1f5f9` | `#0f172a` | Body text, headings |
| `--bc-text-secondary` | `#94a3b8` | `#475569` | Descriptions, labels |
| `--bc-text-muted` | `#475569` | `#94a3b8` | Disabled, placeholder |
| `--bc-error` | `#f87171` | `#dc2626` | Errors, destructive actions |
| `--bc-warning` | `#fb923c` | `#d97706` | Warnings |
| `--bc-success` | `#4ade80` | `#16a34a` | Success states (same as live) |
| `--bc-info` | `#60a5fa` | `#2563eb` | Info accents |

**shadcn compat:** `--color-foreground`, `--color-card`, `--color-ring` etc. are aliased to `--bc-*` tokens — shadcn components render correctly without modification.

## Typography

| Role | Font | Weight | Tailwind |
|------|------|--------|----------|
| Everything | Geist Variable | 400–700 | `font-sans` |
| Code, slugs, API keys, timestamps | Geist Mono | 400 | `font-mono` |

Headings use `font-bold` (700). Labels use `text-xs uppercase tracking-widest text-text-muted`. Counter values use `text-3xl font-bold tracking-tight`. No Inter fallback needed — Geist covers both display and body.

**Scale:** `text-xs` (labels), `text-sm` (body, nav), `text-base` (card titles), `text-lg` (brand), `text-xl` (section), `text-3xl` (counters), `text-5xl` (hero).

## Spacing & Layout

| Token | Value | Usage |
|-------|-------|-------|
| `--sidebar-width` | 240px | Authenticated sidebar |
| `--header-height` | 56px | Top bar (auth) + sidebar |
| `--radius-sm` | 0.5rem (8px) | Inputs, badges |
| `--radius-md` | 0.75rem | Buttons |
| `--radius-lg` | 1rem | Cards, modals |
| `--radius-xl` | 1.25rem | Large cards |
| `--radius-full` | 9999px | Pills, badges, avatars |

**Layout rules:**
- Card padding: `p-4` (16px)
- Section gaps: `p-6` (24px)
- Content max-width: 1200px centered
- Grid: 3-column cards (dashboard), 2-column (detail pages)

## Components

### Buttons

5 variants via `Button` component (`web/src/presentation/components/ui/Button.tsx`):

| Variant | Classes |
|---------|---------|
| `primary` | `bg-primary text-text-primary hover:bg-primary-hover` |
| `secondary` | `bg-surface-hover text-text-primary hover:bg-surface-hover/80` |
| `danger` | `bg-error/20 text-error hover:bg-error/30` |
| `ghost` | `bg-transparent text-text-secondary hover:bg-surface-hover` |
| `outline` | `border border-border bg-surface text-text-primary hover:bg-surface-hover` |

Base: `rounded-lg py-2.5 px-4 text-base font-semibold shadow-sm transition-all active:scale-95`.

### Cards

```css
/* Default card */
bg-surface border border-border rounded-xl p-4
/* Hover */
hover:border-border-hover hover:bg-surface-hover transition-colors

/* Elevated (modals, dropdowns) */
bg-surface-elevated border border-border rounded-xl
```

No drop shadows. Borders define depth.

### Inputs

```css
bg-background border border-border rounded-lg text-text-primary
placeholder:text-text-muted
focus:border-primary focus:ring-1 focus:ring-primary/20
/* Mono variant (API keys, slugs) */
font-mono
```

### Badges & Tags

```css
/* Live indicator */
flex items-center gap-1 text-xs font-medium px-2 py-0.5 rounded-full bg-primary/10 text-primary

/* Live dot */
w-1.5 h-1.5 rounded-full bg-primary animate-pulse

/* Neutral tag */
px-2 py-0.5 bg-surface-hover text-text-secondary text-xs rounded-full

/* Error badge */
bg-error/20 text-error rounded-full text-xs

/* Success */
bg-success/15 text-success rounded-full text-xs
```

### Live pulse animation

Defined in `index.css`:
```css
@keyframes live-pulse {
  0%, 100% { opacity: 1; transform: scale(1); }
  50%       { opacity: 0.6; transform: scale(1.4); }
}
.animate-live-pulse { animation: live-pulse 1.5s ease-in-out infinite; }
```

### Code blocks

```css
bg-background border border-border rounded-lg font-mono text-sm text-text-secondary
p-4 overflow-x-auto
```

### Tab toggles

```css
/* Container */
bg-background rounded-lg p-1
/* Active */
bg-primary text-text-primary rounded-md px-4 py-2
/* Inactive */
text-text-secondary hover:text-text-primary
```

## Layout Shells

### AppShell (authenticated)

```
┌──────────┬──────────────────────────────────────┐
│ Sidebar  │ Header (56px)                        │
│ (240px)  ├──────────────────────────────────────┤
│ bg=surface│ Main content                         │
│ border-r │ bg=background p-6                    │
│          │                                      │
└──────────┴──────────────────────────────────────┘
```

- Sidebar: `w-60 bg-surface border-r border-border`
- Header: `h-14 border-b border-border bg-surface`
- Brand: the `Logo` component (shard and engraving, docs/brand) in `text-brand`; no gradient

### MarketingShell (landing, auth, docs)

- Fixed nav: `h-16 bg-background/80 backdrop-blur-md border-b border-border/50`
- Content: `pt-16`

## Theming

Dark is default. Light triggered by `data-theme="light"` on `<html>`. Zustand store persists preference in `localStorage` key `bc-theme`.

**Theme store:** `web/src/presentation/stores/themeStore.ts`
**Hook:** `web/src/presentation/hooks/useTheme.ts`
**Settings UI:** `web/src/presentation/pages/settings/AppearancePage.tsx`

Adding a new theme:
1. Define colors in `web/src/shared/themes/themes/<name>.ts` (implements `Theme` interface)
2. Register in `web/src/shared/themes/index.ts`

## File Map

| File | Role |
|------|------|
| `web/src/index.css` | Design tokens (`--bc-*`), Tailwind v4 `@theme`, base styles, animations |
| `web/src/shared/themes/types.ts` | `ThemeColors` + `Theme` TypeScript interfaces |
| `web/src/shared/themes/themes/default-dark.ts` | Dark theme color values |
| `web/src/shared/themes/themes/default-light.ts` | Light theme color values |
| `web/src/shared/themes/index.ts` | Barrel exports, `getThemeById()`, `DEFAULT_THEME_ID` |
| `web/src/shared/themes/utils.ts` | `applyTheme()` — sets `data-theme` on `<html>` |
| `web/src/presentation/stores/themeStore.ts` | Zustand store + `localStorage` persistence |
| `web/src/presentation/hooks/useTheme.ts` | Hook wrapping theme store |
| `web/src/presentation/components/ui/Button.tsx` | Button component (5 variants) |
| `web/src/presentation/components/layout/AppShell.tsx` | Authenticated layout shell |
| `web/src/presentation/components/layout/MarketingShell.tsx` | Public layout shell |
