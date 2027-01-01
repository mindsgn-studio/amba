package app

import "github.com/egoist/mygo/ui"

// notFoundView is shown when a page's address does not name anything.
func (a *App) notFoundView(c *ui.Context) {
	theme := c.Theme()
	ui.Column(c).Fill().Background(theme.Background).Center().Gap(12).Padding(32).Children(func() {
		ui.Text(c, "Page not found").FontSize(22).Bold()
		if ui.PrimaryButton(c, "Back to library").Clicked() {
			a.goLibrary()
		}
	})
}
