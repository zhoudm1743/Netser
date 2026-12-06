package desktop

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

//go:embed styles/light.css
var lightCSS []byte

//go:embed styles/dark.css
var darkCSS []byte

const (
	defaultWindowHeight = 760
	// menuBarHeight + root padding + fixed header/toolbars/composer/gaps.
	// The spacer below the log absorbs any small rounding difference.
	layoutChrome = 430
	minLogHeight = 160
)

// prepareStyles writes the embedded theme plus the computed log height to a
// runtime stylesheet, because meltemi's LoadStyles is path based.
func (a *App) prepareStyles() error {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "Netser", "styles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	a.runtimeStylePath = filepath.Join(dir, "runtime.css")
	a.layoutHeight = layoutHeightFor(defaultWindowHeight)
	a.applyTheme(a.darkMode)
	return nil
}

func layoutHeightFor(windowHeight int) int {
	height := windowHeight - layoutChrome
	if height < minLogHeight {
		height = minLogHeight
	}
	return height
}

// onWindowResize recomputes the message log height. meltemi has no flex
// layout, so the log height is written into the runtime stylesheet and the
// column spacer keeps the composer pinned to the bottom.
func (a *App) onWindowResize(width, height int) {
	if a.layoutTimer != nil {
		a.layoutTimer.Stop()
	}
	a.layoutTimer = time.AfterFunc(80*time.Millisecond, func() {
		a.post(func() {
			a.applyLayoutHeight(height)
			a.settings.WindowWidth = width
			a.settings.WindowHeight = height
			saveConfig(a.settings)
		})
	})
}

func (a *App) applyLayoutHeight(windowHeight int) {
	height := layoutHeightFor(windowHeight)
	if height == a.layoutHeight {
		return
	}
	a.layoutHeight = height
	a.applyTheme(a.darkMode)
}

func (a *App) applyTheme(dark bool) {
	if a.runtimeStylePath == "" {
		return
	}
	theme := lightCSS
	if dark {
		theme = darkCSS
	}
	css := fmt.Sprintf("%s\n#messageTable {\n    height: %dpx;\n}\n", theme, a.layoutHeight)
	if err := os.WriteFile(a.runtimeStylePath, []byte(css), 0o644); err != nil {
		log.Printf("写入布局样式失败: %v", err)
		return
	}
	if err := a.uiApp.LoadStyles(a.runtimeStylePath); err != nil {
		log.Printf("加载主题失败: %v", err)
		return
	}
	if dark {
		a.uiApp.SetWindowBackground(0.067, 0.094, 0.153, 1)
	} else {
		a.uiApp.SetWindowBackground(0.957, 0.961, 0.973, 1)
	}
}

func (a *App) setDarkMode(dark bool) {
	a.darkMode = dark
	a.applyTheme(dark)
	if a.darkCheck != nil {
		a.darkCheck.SetValue(dark)
	}
	if a.menuDark != nil {
		a.menuDark.SetChecked(dark)
	}
	a.settings.DarkMode = dark
	saveConfig(a.settings)
}
