package ui

import (
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// palette holds the Contraculto fanzine roles for one theme mode.
type palette struct {
	dark     bool
	paper    color.Color
	ink      color.Color
	accent   color.Color
	onAccent color.Color
	line     color.Color
}

func hexColor(s string) color.NRGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.NRGBA{}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

func rosaPalette() palette {
	ink := hexColor(ColorInkLight)
	return palette{
		dark:     false,
		paper:    hexColor(ColorPaperLight),
		ink:      ink,
		accent:   hexColor(ColorAccentLight),
		onAccent: hexColor(ColorOnAccentLight),
		line:     withAlpha(ink, 0x24), // .14
	}
}

func midnightPalette() palette {
	ink := hexColor(ColorInkDark)
	return palette{
		dark:     true,
		paper:    hexColor(ColorPaperDark),
		ink:      ink,
		accent:   hexColor(ColorAccentDark),
		onAccent: hexColor(ColorOnAccentDark),
		line:     withAlpha(ink, 0x29), // .16
	}
}

func paletteFor(variant fyne.ThemeVariant) palette {
	if variant == theme.VariantDark {
		return midnightPalette()
	}
	return rosaPalette()
}

// ccTheme maps the Contraculto palette and type faces onto Fyne theme names.
type ccTheme struct {
	base    fyne.Theme
	variant fyne.ThemeVariant
	pal     palette
}

func newCCTheme(variant fyne.ThemeVariant) *ccTheme {
	return &ccTheme{
		base:    theme.DefaultTheme(),
		variant: variant,
		pal:     paletteFor(variant),
	}
}

func (t *ccTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	p := t.pal
	switch name {
	case theme.ColorNameBackground:
		return p.paper
	case theme.ColorNameForeground:
		return p.ink
	case theme.ColorNamePlaceHolder:
		return withAlpha(p.ink, 0xb0)
	case theme.ColorNamePrimary, theme.ColorNameFocus:
		return p.accent
	case theme.ColorNameForegroundOnPrimary:
		return p.onAccent
	case theme.ColorNameInputBackground:
		return p.paper
	case theme.ColorNameInputBorder:
		return p.ink
	case theme.ColorNameSeparator:
		return p.line
	case theme.ColorNameButton:
		return p.ink
	case theme.ColorNameDisabledButton:
		return withAlpha(p.ink, 0x99)
	case theme.ColorNameForegroundOnError, theme.ColorNameForegroundOnSuccess, theme.ColorNameForegroundOnWarning:
		return p.paper
	case theme.ColorNameMenuBackground, theme.ColorNameHeaderBackground:
		return p.paper
	case theme.ColorNameHover:
		return p.accent
	case theme.ColorNamePressed:
		return p.accent
	case theme.ColorNameSelection:
		return p.accent
	case theme.ColorNameDisabled:
		return withAlpha(p.ink, 0x99)
	case theme.ColorNameScrollBar:
		return p.ink
	case theme.ColorNameScrollBarBackground:
		return withAlpha(p.ink, 0x22)
	case theme.ColorNameShadow:
		return color.Transparent
	case theme.ColorNameError:
		return p.accent
	}
	return t.base.Color(name, t.variant)
}

func (t *ccTheme) Font(style fyne.TextStyle) fyne.Resource {
	if style.Symbol {
		return t.base.Font(style)
	}
	if style.Monospace {
		if style.Bold {
			return monoBold
		}
		return monoRegular
	}
	if style.Bold {
		return groteskBold
	}
	return groteskRegular
}

func (t *ccTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *ccTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 15
	case theme.SizeNameCaptionText:
		return 11.5
	case theme.SizeNameSubHeadingText:
		return 20
	case theme.SizeNameHeadingText:
		return 28
	case theme.SizeNamePadding:
		return 8
	case theme.SizeNameInnerPadding:
		return 10
	case theme.SizeNameLineSpacing:
		return 5
	case theme.SizeNameSeparatorThickness:
		return 1
	case theme.SizeNameButtonRadius, theme.SizeNameInputRadius, theme.SizeNameScrollBarRadius:
		return 0
	case theme.SizeNameScrollBar:
		return 16
	case theme.SizeNameScrollBarSmall:
		return 10
	}
	return t.base.Size(name)
}

// sliderTrackTheme gives stock Fyne sliders a visible track line and accent
// thumb, since ccTheme maps InputBackground to paper and the stock slider draws
// its track and thumb with InputBackground and Foreground.
type sliderTrackTheme struct {
	base fyne.Theme
	pal  palette
}

func (t *sliderTrackTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameInputBackground:
		return withAlpha(t.pal.ink, 0x55)
	case theme.ColorNameForeground:
		return t.pal.accent
	case theme.ColorNameDisabled:
		return withAlpha(t.pal.ink, 0x99)
	}
	return t.base.Color(name, v)
}

func (t *sliderTrackTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *sliderTrackTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *sliderTrackTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}

func newSliderTheme(pal palette) fyne.Theme {
	return &sliderTrackTheme{base: newCCTheme(paletteVariant(pal)), pal: pal}
}

func paletteVariant(p palette) fyne.ThemeVariant {
	if p.dark {
		return theme.VariantDark
	}
	return theme.VariantLight
}
