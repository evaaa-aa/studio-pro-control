//go:build windows

// This file controls whether the app starts when the user signs in to Windows.

package main // all files belong to one program

import ( // tools used in this file
	"fmt"     // to build text
	"os"      // to find this program's location
	"syscall" // to call Windows functions
	"unsafe"  // to pass memory addresses to Windows
) // end of imports

var advapi32 = syscall.NewLazyDLL(system32 + "advapi32.dll") // registry functions
var procGetValue = advapi32.NewProc("RegGetValueW")          // reads a registry value
var procSetValue = advapi32.NewProc("RegSetKeyValueW")       // writes a registry value
var procDeleteValue = advapi32.NewProc("RegDeleteKeyValueW") // removes a registry value

const currentUser = uintptr(0x80000001)                        // HKEY_CURRENT_USER
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run` // programs started at sign-in
const runName = "StudioProControl"                             // our entry's name

// startupEnabled reports whether our sign-in entry exists.
func startupEnabled() bool { // start of function
	result, _, _ := procGetValue.Call(currentUser, uintptr(unsafe.Pointer(text(runKey))), uintptr(unsafe.Pointer(text(runName))), 2, 0, 0, 0) // look for a text value
	return result == 0                                                                                                                        // 0 means found
} // end of function

// setStartup adds or removes our sign-in entry.
func setStartup(enabled bool) error { // start of function
	if !enabled { // remove the entry
		result, _, _ := procDeleteValue.Call(currentUser, uintptr(unsafe.Pointer(text(runKey))), uintptr(unsafe.Pointer(text(runName)))) // delete it
		if result != 0 && result != 2 {                                                                                                  // 2 means it was already gone
			return fmt.Errorf("Windows error %d", result) // report it
		} // end of check
		return nil // done
	} // end of check
	path, err := os.Executable() // where this program is
	if err != nil {              // unknown
		return err // report it
	} // end of check
	command, err := syscall.UTF16FromString(`"` + path + `" --tray`) // start quietly in the tray
	if err != nil {                                                  // conversion failed
		return err // report it
	} // end of check
	size := uintptr(len(command) * 2)                                                                                                                                            // size in bytes
	result, _, _ := procSetValue.Call(currentUser, uintptr(unsafe.Pointer(text(runKey))), uintptr(unsafe.Pointer(text(runName))), 1, uintptr(unsafe.Pointer(&command[0])), size) // save text value
	if result != 0 {                                                                                                                                                             // it failed
		return fmt.Errorf("Windows error %d", result) // report it
	} // end of check
	return nil // success
} // end of function
