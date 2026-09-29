// Package assets holds files compiled into the TransferMatcher binary.
package assets

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed tm-logo.png
var logoPNG []byte

// Logo is the TransferMatcher mark, used as the window icon and in About.
var Logo = fyne.NewStaticResource("tm-logo.png", logoPNG)
