---
version: alpha
name: Tocadiscos
description: "Contraculto fanzine design system applied to the tocadiscos desktop player: rosa paper and midnight dark, Anton, Space Grotesk and Space Mono, square corners, ink rules."
---

# Tocadiscos

## Overview

Tocadiscos is a Linux desktop player for local MP3 and FLAC collections: Go and
Fyne, its own SQLite catalog database and a built-in Go audio engine.
The interface uses the Contraculto fanzine design system.

Light is rosa: pink `#e3125f` on warm paper `#f4edec`. Dark is midnight: acid
green `#d4ff3f` on `#121110`. The desktop theme supplies the starting mode and
the Settings page selects and persists Rosa or Midnight. Tokens are
generated into `internal/ui/tokens_gen.go` by `designstudio`; `internal/ui/theme.go`
maps them onto Fyne theme names.

## Colors

Rosa is a warm paper sheet with near-black ink and a pink accent. Midnight
swaps the paper for a warm near-black, the ink for bone and the accent for acid
green. Paper and on-accent share a value inside each mode.

- **Rosa (light):** paper `#f4edec`; ink `#1d1316`; accent `#e3125f`; on-accent `#f4edec`; line `rgba(29, 19, 22, .14)`.
- **Midnight (dark):** paper `#121110`; ink `#ece5d3`; accent `#d4ff3f`; on-accent `#121110`; line `rgba(236, 229, 211, .16)`.

Accent carries interaction: hovered rows and tiles, active nav underline,
focus, selection and the now-playing progress line. Line draws hairline row
rules; 2px rules use ink directly. The scrollbar uses ink at 10px idle and 16px
on hover with a faint ink track.

```yaml
colors:
  light:
    paper: "#f4edec"
    ink: "#1d1316"
    accent: "#e3125f"
    on-accent: "#f4edec"
    line: "rgba(29, 19, 22, .14)"
  dark:
    paper: "#121110"
    ink: "#ece5d3"
    accent: "#d4ff3f"
    on-accent: "#121110"
    line: "rgba(236, 229, 211, .16)"
```

## Typography

Three faces, each with one job. Anton sets the wordmark, section titles, album,
artist and track display titles, monogram initials and primary button labels,
always uppercase. Space Grotesk sets track titles, body text and inputs.
Space Mono sets navigation, labels, counts, years, durations, track numbers
and time. Fonts are bundled from Google Fonts (OFL) under `internal/ui/fonts/`.

```yaml
typography:
  body:
    fontFamily: Space Grotesk
    fontSize: 1rem
    fontWeight: 400
  label:
    fontFamily: Space Mono
    fontSize: 0.8rem
    fontWeight: 400
```

## Layout

One column with a 24px gutter. The header holds the wordmark on the left, the
mono nav cluster centered and the SETTINGS button on the right. Lists use full
width rows with a mono index, square thumbnail, display title and mono metadata.
The grid lays 216x272 tiles (200px square cover) in as many columns as fit;
list and grid modes are both available and the choice persists. The
now-playing bar is docked along the bottom as an inverted band; the expanded
now-playing view uses the cover with a hard `6px 6px 0` accent offset shadow.

```yaml
spacing:
  gutter: 24px
  row: 12px
  tile: 16px
```

## Elevation & Depth

There are no soft shadows or floating cards. The cover in the expanded
now-playing view uses a hard accent offset shadow (`6px 6px 0`). Scroll
shadows are disabled. Focus is a 2px accent outline drawn inside interactive custom controls.
Hover fills accent with on-accent text (or ink label with accent underline on
header nav links). Error bands use ink background with paper text and an accent
left bar so text keeps high contrast in both themes.

## Shapes

Every corner is square: radius 0px on pages, buttons, inputs, tiles, covers
and scrollbars. Borders are 1px for list rules and 2px for section heads, button
borders, cover frames and now-playing top rules.

```yaml
rounded:
  none: 0px
```

## Motion & Micro-interaction

Motion is functional and immediate. Row, tile and button hover state changes
render immediately in Fyne; the now-playing progress line advances from the audio engine's
position ticker. Sliders show a muted ink track with an accent active stub
and use Fyne's circular thumb, the only round control in the interface.

```yaml
motion:
  fast:
    duration: 120ms
    delay: 0ms
    timingFunction: ease
  base:
    duration: 150ms
    delay: 0ms
    timingFunction: ease
```

## Voice & Content Strategy

UI labels are uppercase mono. Empty and error states name the collection path,
the skipped file path or the audio output setup that is needed. Labels are concise
and avoid em dashes and promotional filler. Bilingual labels are out of scope
for v1.

## Components

- **Header:** wordmark in Anton followed by a small accent vinyl disc mark, mono nav links with a 2px accent underline on active or hover, mono SETTINGS link in the nav style with an accent underline on hover or while the settings page is open.
- **List row:** mono index, square cover framed in 2px ink, Anton title, mono artist/year; hover fills accent with on-accent text.
- **Grid tile:** 200px square cover, Anton title and mono metadata underneath; hover fills accent with on-accent text.
- **Detail back header:** arrow icon button plus BACK text control; opening Settings from a detail or search view keeps a way back.
- **Album page:** back header, 2px ink top rule, large square cover, Anton title, mono metadata, bordered PLAY and SHUFFLE buttons that fill accent on hover, tracklist rows with a play cue on hover and the current track inverted to ink/paper.
- **Artist page:** back header, wrapped Anton artist name, deduplicated album count and album rows.
- **Search page:** QUERY label above the search field, grouped ALBUMS / ARTISTS / TRACKS results with `50+` counts when a group exceeds 50 items, artist and album context on track rows, and scroll reset to top on a new query.
- **Folder chooser:** in-app page with CHOOSE FOLDER heading, PATH entry and GO button, UP and HOME buttons, a folder count, focusable folder rows with an OPEN label, error text in ink with an accent bar, and bordered SELECT THIS FOLDER and CANCEL buttons. Escape closes it.
- **Settings page:** THEMES section with bordered ROSA and MIDNIGHT buttons whose active choice fills accent, a LIBRARY section with one path row and REMOVE button per folder, NOT FOUND tag on missing paths, inline confirmation before removing the last folder (explaining that audio files stay untouched), database path, deduplicated counts, scan status and SCAN LIBRARY / ADD FOLDER buttons, a LAST.FM section (CONNECT, CANCEL while waiting, SYNC NOW, DISCONNECT, selectable auth URL and COPY URL fallback, KEY=VALUE credential hint), a KEYBOARD shortcut reference and a version footer.
- **Empty shelf:** with no library folder it shows SET UP YOUR LIBRARY and CHOOSE MUSIC FOLDER (or CHOOSE ANOTHER FOLDER when roots exist); if roots are missing it lists each path with REMOVE. Valid roots can still be scanned when another folder is disconnected. While the first scan runs it shows ANALYZING LIBRARY, the folder path, an album count and a 4px accent progress bar. The first committed scan batch replaces the analyzing screen with albums, and later batches update the shelf in place.
- **Now-playing bar:** inverted ink band with 48px cover, Anton title, mono artist, icon transport buttons, 2px accent progress line and a NOW PLAYING button; clicking the cover, title or artist opens expanded now playing. Play icon follows actual loaded playing state; after queue end it shows Play and replays.
- **Expanded now playing:** 320px cover with hard accent shadow, Anton title fitted to available width, mono metadata, visible-track seek and volume sliders (seek disabled when nothing is loaded), icon transport buttons, repeat button, inline error strip on playback error and queue rows with artist metadata that scroll to the current track on open.
- **Scrollbar:** ink thumb 10px idle and 16px on hover over a faint ink track.

```yaml
components:
  page-light:
    backgroundColor: "{colors.light.paper}"
    textColor: "{colors.light.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.none}"
  page-dark:
    backgroundColor: "{colors.dark.paper}"
    textColor: "{colors.dark.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.none}"
  row-hover-light:
    backgroundColor: "{colors.light.accent}"
    textColor: "{colors.light.on-accent}"
    typography: "{typography.label}"
    rounded: "{rounded.none}"
  row-hover-dark:
    backgroundColor: "{colors.dark.accent}"
    textColor: "{colors.dark.on-accent}"
    typography: "{typography.label}"
    rounded: "{rounded.none}"
  rule-light:
    backgroundColor: "{colors.light.line}"
    rounded: "{rounded.none}"
    height: "1px"
  rule-dark:
    backgroundColor: "{colors.dark.line}"
    rounded: "{rounded.none}"
    height: "1px"
  selection-light:
    backgroundColor: "{colors.light.accent}"
    textColor: "{colors.light.on-accent}"
  selection-dark:
    backgroundColor: "{colors.dark.accent}"
    textColor: "{colors.dark.on-accent}"
```

## Do's and Don'ts

Do:

- Keep the token values in this file; run `./scripts/design.sh generate` after editing and keep `tokens_gen.go` committed.
- Run `./scripts/design.sh check` in the gate before committing.
- Pair color changes with hover and focus states in both modes.
- Keep square corners and ink rules.

Don't:

- Hand-edit `internal/ui/tokens_gen.go` or hardcode palette hexes in `theme.go`.
- Add rounded corners, soft shadows or gradients.
- Add a third theme or a second accent color.

```yaml
extensions:
  fonts:
    display: "'Anton', 'Arial Narrow', sans-serif"
    body: "'Space Grotesk', 'Helvetica Neue', sans-serif"
    mono: "'Space Mono', 'Courier New', monospace"
  targets:
    go:
      path: internal/ui/tokens_gen.go
      package: ui
      constants:
        ColorPaperLight: colors.light.paper
        ColorInkLight: colors.light.ink
        ColorAccentLight: colors.light.accent
        ColorOnAccentLight: colors.light.on-accent
        ColorPaperDark: colors.dark.paper
        ColorInkDark: colors.dark.ink
        ColorAccentDark: colors.dark.accent
        ColorOnAccentDark: colors.dark.on-accent
```
