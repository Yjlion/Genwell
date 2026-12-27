//go:build !windows

package tray

import "errors"

// Start does nothing here: many Linux desktops do not show tray icons, and
// Genwell would then keep running unseen.
func Start([]byte, string, Actions) (stop func(), err error) {
	return nil, errors.New("no tray on this system")
}
