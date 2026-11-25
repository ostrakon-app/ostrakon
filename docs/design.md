# Design System — Ostrakon

**Figures rouges.** Terracotta primary, warm neutrals, dark by default. Dense information density, quiet confidence, zero noise. Palette and brand: [brand files](./brand/README.md). The design source is the "Figures rouges" board; this page lists the values the app uses.

## Rules

- No drop shadows: borders define depth.
- Green is reserved for live: `--os-accent-live` (and `--os-success`, which shares its value). No chart series, badge or decoration uses it.
- `--os-primary-fg` is dark (`#15110e`) in dark mode and white in light mode: white on the dark-mode terracotta does not reach 4.5:1.
- Spaced capitals (Geist 600, uppercase, `0.2em` tracking) are reserved for the wordmark and brand titles. Other labels keep `text-xs uppercase tracking-widest text-text-secondary`.
- No colour scale (50 to 900): hover and badge backgrounds are derived with `color-mix` (Tailwind opacity modifiers such as `bg-primary/10`).
- Dark and light parity: every token has a value in both themes. AA (4.5:1) is checked by `web/src/shared/themes/__tests__/contrast.test.ts` for the pairs listed below.

## Tokens

All design tokens are CSS custom properties prefixed `--os-*`, defined in `web/src/index.css`. Tailwind v4 maps them via `@theme` (`--color-*`).

| Token | Dark | Light | Role |
|-------|------|-------|------|
| `--os-background` | `#15110e` | `#fbf7f2` | Page background |
| `--os-surface` | `#1d1814` | `#f4ede4` | Cards, sidebar, panels |
| `--os-surface-elevated` | `#251f1a` | `#ede4d8` | Modals, dropdowns, popovers |
| `--os-surface-hover` | `#2a231d` | `#e6dbcc` | Hover state on surfaces |
| `--os-border` | `#3a3029` | `#e3d6c6` | Default borders |
| `--os-border-strong` | `#54463b` | `#cdbba6` | Interactive borders |
| `--os-border-hover` | `#6a5949` | `#a8937c` | Border on hover |
| `--os-primary` | `#e07a4f` | `#b14d24` | CTAs, focus rings, the logo (there is no separate brand token) |
| `--os-primary-hover` | `#ec9470` | `#933d1a` | Primary hover state |
| `--os-primary-fg` | `#15110e` | `#ffffff` | Text on primary bg |
| `--os-primary-text` | `#e07a4f` | `#933d1a` | Terracotta text and links (`text-primary-text`) |
| `--os-accent-live` | `#5fd38a` | `#17773f` | Live/real-time indicator |
| `--os-text-primary` | `#f3e9dd` | `#231a14` | Body text, headings |
| `--os-text-secondary` | `#b9a898` | `#5e4c3e` | Descriptions, labels |
| `--os-text-muted` | `#807062` | `#8f7d6d` | Disabled states and disabled placeholders only (below AA, never for content) |
| `--os-error` | `#f0606a` | `#c62f3c` | Errors, destructive actions |
| `--os-error-fg` | `#15110e` | `#ffffff` | Text on error bg |
| `--os-warning` | `#f2b44c` | `#9a5d00` | Warnings |
| `--os-warning-fg` | `#15110e` | `#ffffff` | Text on warning bg |
| `--os-success` | `#5fd38a` | `#17773f` | Success states (same as live) |
| `--os-info` | `#7fb3e6` | `#2d6aa8` | Info accents |

### Chart palette

Series colours, same order in both themes. They are not required to reach AA; keep them legible on `--os-background`. The teal is the series closest to the live green: never use it for a connection indicator.

| Token | Dark | Light |
|-------|------|-------|
| `--os-chart-1` | `#e07a4f` | `#b14d24` |
| `--os-chart-2` | `#dfab45` | `#b07c08` |
| `--os-chart-3` | `#7a9bd4` | `#3d6bb0` |
| `--os-chart-4` | `#a65696` | `#6e2a6b` |
| `--os-chart-5` | `#ecdcbc` | `#7a6a52` |
| `--os-chart-6` | `#5cc3c4` | `#1d7f86` |

#### Chart text variants

`--os-chart-N-text` (`text-chart-N-text`) is the series colour for text and badges. It starts from `--os-chart-N`, lightened in dark and darkened in light until it reaches 4.5:1 on `--os-background`, `--os-surface` and `--os-surface-elevated` (checked by `contrast.test.ts`, which reads `index.css`). Bars, dots, strokes and fills keep `--os-chart-N` (series, no AA requirement).

| Token | Dark | Light | Min ratio dark | Min ratio light |
|-------|------|-------|----------------|-----------------|
| `--os-chart-1-text` | `#e07a4f` | `#9c4420` | 5.48 | 5.12 |
| `--os-chart-2-text` | `#dfab45` | `#7f5906` | 7.79 | 5.01 |
| `--os-chart-3-text` | `#7a9bd4` | `#365e9b` | 5.79 | 5.17 |
| `--os-chart-4-text` | `#ba7aad` | `#6e2a6b` | 5.02 | 7.56 |
| `--os-chart-5-text` | `#ecdcbc` | `#6b5d48` | 12.04 | 5.08 |
| `--os-chart-6-text` | `#5cc3c4` | `#18696f` | 7.80 | 5.07 |

Tinted badges use `bg-chart-N/10` (`ChartColor.bgClass`) under `text-chart-N-text`: at 20 % the labels fell under 4.5:1 on `--os-surface-elevated`. `contrast.test.ts` checks every label on its tint over the three surfaces.

#### Chart tile text

`--os-chart-N-fg` (`text-chart-N-fg`, `ChartColor.tileTextClass`) is the text and icon colour on a solid `bg-chart-N` tile (group, workspace, organization avatars). White is not readable on every light fill (chart-2 gives 3.66:1) and dark text is not on every dark fill (chart-4 gives 3.93:1), so each token carries its own value, checked at 4.5:1 by `contrast.test.ts`.

| Token | Dark | Light |
|-------|------|-------|
| `--os-chart-1-fg` | `#15110e` | `#ffffff` |
| `--os-chart-2-fg` | `#15110e` | `#231a14` |
| `--os-chart-3-fg` | `#15110e` | `#ffffff` |
| `--os-chart-4-fg` | `#ffffff` | `#ffffff` |
| `--os-chart-5-fg` | `#15110e` | `#ffffff` |
| `--os-chart-6-fg` | `#15110e` | `#ffffff` |

### Code block syntax

Code blocks (`CodeBlock`, used by the API reference, the docs guides, the trigger Integrate tab and the public trigger page) sit on `--os-background` with a `--os-surface` header, as in the OsCode board. The tokenizer is `prism-react-renderer`; its colours are not a stock theme but `codeTheme.ts`, which maps Prism token types to `--os-*` variables, so both themes follow the page with no per-theme branch. Plain text is `--os-text-primary`, comments and punctuation `--os-text-secondary`, errors `--os-error`. The rest are the `--os-code-*` tokens, values from the Expressive Code theme of the site (BEC-354):

| Token | Dark | Light | Used for | Ratio dark | Ratio light |
|-------|------|-------|----------|------------|-------------|
| `--os-code-keyword` | `#e07a4f` | `#933d1a` | keywords, selectors | 6.32 | 6.74 |
| `--os-code-string` | `#dfab45` | `#9a5d00` | strings, URLs | 8.98 | 5.00 |
| `--os-code-function` | `#7fb3e6` | `#2d6aa8` | commands, functions | 8.49 | 5.27 |
| `--os-code-number` | `#5cc3c4` | `#6e2a6b` | numbers, booleans | 8.99 | 8.92 |
| `--os-code-property` | `#7a9bd4` | `#3d6bb0` | JSON keys, tags | 6.68 | 5.01 |
| `--os-code-flag` | `#ec9470` | `#b14d24` | CLI flags, attributes | 8.08 | 4.98 |
| `--os-code-variable` | `#ecdcbc` | `#7a6a52` | variables | 13.89 | 4.91 |

Ratios are on `--os-background` (the block fill); `contrast.test.ts` also checks `--os-surface` and fails under 4.5:1. The light number colour is the chart-4 purple because the chart-6 teal is 4.44:1 there.

### Stored colours

Triggers, groups and workspaces store a hex (user data, no migration). The app never draws that hex: `resolveChartColor` (`web/src/shared/utils/chartColor.ts`) remaps it at display time to one `--os-chart-N` token, and every surface (picker swatch, dot, tile, ring, chart, badge) goes through it. Known hex map exactly: `#ef4444` to chart-1, `#f59e0b` to chart-2, `#3b82f6` to chart-3, `#a855f7` to chart-4, `#22c55e` to chart-6. Any other hex maps to the nearest token (RGB distance to the dark palette), a null or malformed value to chart-3. The colour picker shows the tokens and saves the historic hex of the chosen token, because the API only accepts `#rrggbb`.

### Muted text

`text-text-muted` is reserved for disabled states (`disabled:` variants, disabled placeholders, inactive items). Any label, caption, hint or secondary figure that carries information uses `text-text-secondary`.

**shadcn compat:** `--color-foreground`, `--color-card`, `--color-ring` etc. are aliased to `--os-*` tokens, so shadcn components render correctly without modification.

## Typography

| Role | Font | Weight | Tailwind |
|------|------|--------|----------|
| Everything | Geist Variable | 400–700 | `font-sans` |
| Code, slugs, API keys, timestamps | Geist Mono | 400 | `font-mono` |

Headings use `font-bold` (700). Labels use `text-xs uppercase tracking-widest text-text-secondary`. Counter values use `text-3xl font-bold tracking-tight`. No Inter fallback needed — Geist covers both display and body.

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
bg-background border border-border rounded-md font-mono text-sm text-text-primary
p-4 overflow-x-auto
/* syntax colours: --os-code-* via codeTheme.ts */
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
- Brand: the `Logo` component (shard and engraving, [brand files](./brand/README.md)) in `text-primary`; no gradient

### MarketingShell (guest shell of the public explore and docs pages)

- Fixed nav: `h-16 bg-background/80 backdrop-blur-md border-b border-border/50`
- Content: `pt-16`

## Theming

Dark is default. Light triggered by `data-theme="light"` on `<html>`. Zustand store persists preference in `localStorage` key `os-theme` (the legacy `bc-theme` key is read once, copied, then removed). Every persisted store follows the same scheme through `migrateLegacyStorageKey`: `os-auth`, `os-language`, `os-date-format`, `os-workspace`, `os-notification-preferences`.

**Theme store:** `web/src/presentation/stores/themeStore.ts`
**Hook:** `web/src/presentation/hooks/useTheme.ts`
**Settings UI:** `web/src/presentation/pages/settings/AppearancePage.tsx`

Adding a new theme:
1. Define colors in `web/src/shared/themes/themes/<name>.ts` (implements `Theme` interface)
2. Register in `web/src/shared/themes/index.ts`

Only `default-dark` and `default-light` exist today (no catppuccin, dracula or nord). Any theme added later is not covered by the contrast test and its AA contrast is not guaranteed.

## File Map

| File | Role |
|------|------|
| `web/src/index.css` | Design tokens (`--os-*`), Tailwind v4 `@theme`, base styles, animations |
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
