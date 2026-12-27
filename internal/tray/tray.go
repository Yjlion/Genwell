// Package tray shows Genwell's icon in the Windows system tray.
package tray

// Actions are what the icon and its menu do.
type Actions struct {
	Open, Folder, Quit func()
}
