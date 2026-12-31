package ui

import (
	_ "embed"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

//go:embed fonts/Anton-Regular.ttf
var antonTTF []byte

//go:embed fonts/SpaceGrotesk-Regular.ttf
var groteskRegularTTF []byte

//go:embed fonts/SpaceGrotesk-Bold.ttf
var groteskBoldTTF []byte

//go:embed fonts/SpaceMono-Regular.ttf
var monoRegularTTF []byte

//go:embed fonts/SpaceMono-Bold.ttf
var monoBoldTTF []byte

var (
	antonRes       = fyne.NewStaticResource("Anton-Regular.ttf", antonTTF)
	groteskRegular = fyne.NewStaticResource("SpaceGrotesk-Regular.ttf", groteskRegularTTF)
	groteskBold    = fyne.NewStaticResource("SpaceGrotesk-Bold.ttf", groteskBoldTTF)
	monoRegular    = fyne.NewStaticResource("SpaceMono-Regular.ttf", monoRegularTTF)
	monoBold       = fyne.NewStaticResource("SpaceMono-Bold.ttf", monoBoldTTF)
)

// displayText renders Anton uppercase text.
func displayText(text string, size float32, col color.Color) *canvas.Text {
	t := canvas.NewText(strings.ToUpper(text), col)
	t.FontSource = antonRes
	t.TextSize = size
	return t
}

// bodyText renders Space Grotesk text through the app theme.
func bodyText(text string, size float32, col color.Color) *canvas.Text {
	t := canvas.NewText(text, col)
	t.TextSize = size
	return t
}

// monoText renders Space Mono text through the app theme.
func monoText(text string, size float32, col color.Color) *canvas.Text {
	t := canvas.NewText(strings.ToUpper(text), col)
	t.TextSize = size
	t.TextStyle = fyne.TextStyle{Monospace: true}
	return t
}

// monoPath renders monospace text without changing case, for filesystem paths.
func monoPath(text string, size float32, col color.Color) *canvas.Text {
	t := canvas.NewText(text, col)
	t.TextSize = size
	t.TextStyle = fyne.TextStyle{Monospace: true}
	return t
}

// setMonoBold switches a mono text object between regular and bold theme faces.
func setMonoBold(t *canvas.Text, bold bool) {
	t.TextStyle = fyne.TextStyle{Monospace: true, Bold: bold}
}
