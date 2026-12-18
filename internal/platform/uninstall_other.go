//go:build !windows

package platform

// RemoveLegacyShortcuts has no legacy Wails shortcuts to remove on other systems.
func RemoveLegacyShortcuts() error { return nil }

// RemoveLegacyAutostart has nothing to migrate on other systems.
func RemoveLegacyAutostart() error { return nil }
