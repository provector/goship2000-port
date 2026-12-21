//go:build !headless && !linux

package menus

import (
	"gunship2000-assets/game/configuration"
	"log/slog"
)

func requestAdapter(g configuration.GraphicsDevice) {
	slog.Info("graphics preference advisory only. Select the game executable in Windows Settings > Display > Graphics", "adapter", g.Adapter)
}
