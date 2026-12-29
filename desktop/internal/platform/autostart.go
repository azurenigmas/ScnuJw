package platform

import "github.com/egoist/mygo"

// SetOpenAtLogin configures whether ScnuJw starts automatically when the user logs in.
// On Windows this writes a per-user Run registry entry without requiring elevation.
func SetOpenAtLogin(enabled bool) error {
	return mygo.App.SetOpenAtLogin(enabled)
}

// OpenAtLogin reports whether ScnuJw is configured to launch at user login.
func OpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

// IsOpenAtLogin is an alias for OpenAtLogin.
func IsOpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

// WasOpenedAtLogin reports whether this process was launched automatically at login,
// allowing the app to start hidden in the system tray.
func WasOpenedAtLogin() bool {
	return mygo.App.WasOpenedAtLogin()
}

// RequestSingleInstanceLock acquires the single-instance lock for the GUI process.
// It returns true in the primary instance; secondary instances forward their args
// to the primary instance and receive false so they can exit immediately.
func RequestSingleInstanceLock() bool {
	return mygo.App.RequestSingleInstanceLock()
}

// OnSecondInstance registers a callback invoked in the primary instance when a
// secondary launch forwards its command-line arguments and working directory.
func OnSecondInstance(fn func(args []string, workingDir string)) (off func()) {
	return mygo.App.OnSecondInstance(fn)
}
