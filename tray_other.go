//go:build !windows

// Empty or pretend versions used only for testing on non-Windows computers.

package main // all files belong to one program

var pretendStartup bool // remembers the pretend sign-in entry

func alreadyRunning(quiet bool) bool                 { return false }          // no second-copy check
func focusWindow() bool                              { return false }          // no window to focus
func startTray(open func(), items func() []menuItem) {}                        // no tray icon
func removeTray()                                    {}                        // nothing to remove
func startupEnabled() bool                           { return pretendStartup } // pretend state
func setStartup(enabled bool) error { // pretend to change it
	pretendStartup = enabled // remember it
	return nil               // success
} // end of function
