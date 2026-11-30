//go:build windows

// This file adds the icon next to the Windows clock (the system tray).

package main // all files belong to one program

import ( // tools used in this file
	"runtime" // to keep the icon on one thread
	"syscall" // to call Windows functions
	"time"    // for short delays
	"unsafe"  // to pass memory addresses to Windows
) // end of imports

var user32 = syscall.NewLazyDLL(system32 + "user32.dll")     // windows and menus
var shell32 = syscall.NewLazyDLL(system32 + "shell32.dll")   // tray icons
var kernel32 = syscall.NewLazyDLL(system32 + "kernel32.dll") // basic system functions

var procRegisterClass = user32.NewProc("RegisterClassExW")           // describes a window type
var procCreateWindow = user32.NewProc("CreateWindowExW")             // creates a window
var procDefault = user32.NewProc("DefWindowProcW")                   // default window behaviour
var procGetMessage = user32.NewProc("GetMessageW")                   // waits for an event
var procTranslate = user32.NewProc("TranslateMessage")               // prepares an event
var procDispatch = user32.NewProc("DispatchMessageW")                // delivers an event
var procRegisterMessage = user32.NewProc("RegisterWindowMessageW")   // gets a shared message number
var procPost = user32.NewProc("PostMessageW")                        // sends an event to a window
var procFind = user32.NewProc("FindWindowW")                         // finds a window
var procShow = user32.NewProc("ShowWindow")                          // shows or restores a window
var procIsMinimized = user32.NewProc("IsIconic")                     // checks if a window is minimized
var procForeground = user32.NewProc("SetForegroundWindow")           // brings a window forward
var procAllowForeground = user32.NewProc("AllowSetForegroundWindow") // lets another program come forward
var procLoadIcon = user32.NewProc("LoadIconW")                       // loads the program icon
var procCreateMenu = user32.NewProc("CreatePopupMenu")               // creates a menu
var procAppendMenu = user32.NewProc("AppendMenuW")                   // adds a menu line
var procTrackMenu = user32.NewProc("TrackPopupMenu")                 // shows a menu
var procDestroyMenu = user32.NewProc("DestroyMenu")                  // removes a menu
var procCursor = user32.NewProc("GetCursorPos")                      // finds the mouse
var procNotify = shell32.NewProc("Shell_NotifyIconW")                // manages the tray icon
var procModule = kernel32.NewProc("GetModuleHandleW")                // identifies this program
var procMutex = kernel32.NewProc("CreateMutexW")                     // marks the program as running

const trayClass = "StudioProControlTray" // name of our hidden window
const trayMessage = 0x8001               // event from the tray icon
const showMessage = 0x8002               // event from a second start of the program

// windowClass matches the Windows WNDCLASSEXW layout.
type windowClass struct { // start of layout
	size       uint32  // size of this structure
	style      uint32  // window style
	procedure  uintptr // function that handles events
	classExtra int32   // unused
	extra      int32   // unused
	instance   uintptr // this program
	icon       uintptr // large icon
	cursor     uintptr // mouse pointer
	background uintptr // background colour
	menuName   *uint16 // unused
	className  *uint16 // name of the window type
	smallIcon  uintptr // small icon
} // end of layout

// iconData matches the Windows NOTIFYICONDATAW layout.
type iconData struct { // start of layout
	size        uint32      // size of this structure
	window      uintptr     // window that receives events
	id          uint32      // number of the icon
	flags       uint32      // which parts are filled in
	message     uint32      // event number to send
	icon        uintptr     // picture
	tip         [128]uint16 // text shown on hover
	state       uint32      // unused
	stateMask   uint32      // unused
	info        [256]uint16 // unused
	version     uint32      // unused
	infoTitle   [64]uint16  // unused
	infoFlags   uint32      // unused
	guid        [16]byte    // unused
	balloonIcon uintptr     // unused
} // end of layout

// eventMessage matches the Windows MSG layout.
type eventMessage struct { // start of layout
	window  uintptr // target window
	number  uint32  // event number
	wParam  uintptr // first detail
	lParam  uintptr // second detail
	time    uint32  // when it happened
	x       int32   // mouse position across
	y       int32   // mouse position down
	private uint32  // used by Windows
} // end of layout

// These lines stop the build if the layouts have the wrong size.
var _ [80]byte = [unsafe.Sizeof(windowClass{})]byte{}  // must be 80 bytes
var _ [976]byte = [unsafe.Sizeof(iconData{})]byte{}    // must be 976 bytes
var _ [48]byte = [unsafe.Sizeof(eventMessage{})]byte{} // must be 48 bytes

var tray iconData        // the icon we show
var instanceMark uintptr // kept while the program runs

// text converts Go text to Windows text.
func text(value string) *uint16 { // start of function
	converted, _ := syscall.UTF16PtrFromString(value) // convert it
	return converted                                  // give it back
} // end of function

// alreadyRunning reports whether another copy is open. Unless quiet, it asks that copy to show itself.
func alreadyRunning(quiet bool) bool { // start of function
	mark, _, callError := procMutex.Call(0, 0, uintptr(unsafe.Pointer(text(`Local\StudioProControl`)))) // create the mark
	instanceMark = mark                                                                                 // keep it
	if callError != syscall.Errno(183) {                                                                // 183 means it already existed
		return false // we are the first copy
	} // end of check
	if quiet { // started by Windows
		return true // do not open a window
	} // end of check
	for attempt := 0; attempt < 20; attempt++ { // the other copy may still be starting
		window, _, _ := procFind.Call(uintptr(unsafe.Pointer(text(trayClass))), 0) // find its hidden window
		if window != 0 {                                                           // found it
			procAllowForeground.Call(^uintptr(0))    // let it come forward
			procPost.Call(window, showMessage, 0, 0) // ask it to show
			break                                    // done
		} // end of check
		time.Sleep(100 * time.Millisecond) // wait a moment
	} // end of loop
	return true // this copy should stop
} // end of function

// focusWindow brings an open app window to the front.
func focusWindow() bool { // start of function
	window, _, _ := procFind.Call(uintptr(unsafe.Pointer(text("Chrome_WidgetWin_1"))), uintptr(unsafe.Pointer(text("Studio Pro Control")))) // find the app window
	if window == 0 {                                                                                                                        // not found
		return false // tell the caller
	} // end of check
	minimized, _, _ := procIsMinimized.Call(window) // is it minimized?
	if minimized != 0 {                             // yes
		procShow.Call(window, 9) // restore it
	} // end of check
	procForeground.Call(window) // bring it forward
	return true                 // success
} // end of function

// buildMenu creates a Windows menu and records what each line does.
func buildMenu(items []menuItem, actions *[]func()) uintptr { // start of function
	menu, _, _ := procCreateMenu.Call() // new menu
	for _, item := range items {        // each line
		if item.separator { // dividing line
			procAppendMenu.Call(menu, 0x0800, 0, 0) // add it
			continue                                // next line
		} // end of check
		var flags, id uintptr // appearance and number
		if item.disabled {    // cannot be clicked
			flags = flags | 0x0001 // grey it out
		} // end of check
		if item.checked { // current choice
			flags = flags | 0x0008 // add a check mark
		} // end of check
		if len(item.children) > 0 { // has a submenu
			flags = flags | 0x0010                 // mark it as a submenu
			id = buildMenu(item.children, actions) // build the submenu
		} else { // normal line
			*actions = append(*actions, item.action) // remember its action
			id = uintptr(len(*actions))              // its number, starting at 1
		} // end of choice
		procAppendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(text(item.label)))) // add the line
	} // end of loop
	return menu // give back the menu
} // end of function

// showMenu displays the right-click menu of the tray icon.
func showMenu(window uintptr, items []menuItem) { // start of function
	var actions []func()                                                                                 // what each line does
	menu := buildMenu(items, &actions)                                                                   // create the menu
	var point [2]int32                                                                                   // mouse position
	procCursor.Call(uintptr(unsafe.Pointer(&point)))                                                     // read it
	procForeground.Call(window)                                                                          // lets the menu close properly
	choice, _, _ := procTrackMenu.Call(menu, 0x0102, uintptr(point[0]), uintptr(point[1]), 0, window, 0) // show and wait
	procDestroyMenu.Call(menu)                                                                           // remove the menu and its submenus
	number := int(choice)                                                                                // chosen line, 0 means none
	if number >= 1 && number <= len(actions) && actions[number-1] != nil {                               // a real choice
		go actions[number-1]() // run it
	} // end of check
} // end of function

// startTray shows the tray icon and handles its clicks.
func startTray(open func(), items func() []menuItem) { // start of function
	go func() { // runs alongside the rest of the program
		runtime.LockOSThread()                                                                       // Windows needs one fixed thread
		instance, _, _ := procModule.Call(0)                                                         // this program
		icon, _, _ := procLoadIcon.Call(instance, 1)                                                 // our logo, resource number 1
		restarted, _, _ := procRegisterMessage.Call(uintptr(unsafe.Pointer(text("TaskbarCreated")))) // sent if the taskbar restarts
		handle := func(window uintptr, number uintptr, wParam uintptr, lParam uintptr) uintptr {     // event handler
			kind := uint32(number)   // event number
			if kind == trayMessage { // the tray icon was used
				mouse := uint32(lParam) & 0xFFFF // which mouse action
				if mouse == 0x0202 {             // left click
					go open() // show the window
				} // end of check
				if mouse == 0x0205 { // right click
					showMenu(window, items()) // show the menu
				} // end of check
				return 0 // handled
			} // end of check
			if kind == showMessage { // the program was started again
				go open() // show the window
				return 0  // handled
			} // end of check
			if kind == uint32(restarted) { // taskbar came back
				procNotify.Call(0, uintptr(unsafe.Pointer(&tray))) // add the icon again
			} // end of check
			result, _, _ := procDefault.Call(window, number, wParam, lParam) // normal handling
			return result                                                    // give back the result
		} // end of event handler
		class := windowClass{instance: instance, procedure: syscall.NewCallback(handle), className: text(trayClass)}                                                                   // describe the window
		class.size = uint32(unsafe.Sizeof(class))                                                                                                                                      // tell Windows the size
		procRegisterClass.Call(uintptr(unsafe.Pointer(&class)))                                                                                                                        // register it
		window, _, _ := procCreateWindow.Call(0, uintptr(unsafe.Pointer(class.className)), uintptr(unsafe.Pointer(text("Studio Pro Control tray"))), 0, 0, 0, 0, 0, 0, 0, instance, 0) // hidden window
		if window == 0 {                                                                                                                                                               // creation failed
			return // continue without an icon
		} // end of check
		tray = iconData{window: window, id: 1, flags: 7, message: trayMessage, icon: icon} // icon, event and tip
		tray.size = uint32(unsafe.Sizeof(tray))                                            // tell Windows the size
		copy(tray.tip[:], syscall.StringToUTF16("Studio Pro Control"))                     // hover text
		for attempt := 0; attempt < 30; attempt++ {                                        // the taskbar may not be ready at sign-in
			added, _, _ := procNotify.Call(0, uintptr(unsafe.Pointer(&tray))) // add the icon
			if added != 0 {                                                   // it worked
				break // stop trying
			} // end of check
			time.Sleep(time.Second) // wait a moment
		} // end of loop
		var event eventMessage // space for one event
		for {                  // handle events until the program ends
			result, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0) // wait
			if int32(result) <= 0 {                                                       // finished or failed
				return // stop
			} // end of check
			procTranslate.Call(uintptr(unsafe.Pointer(&event))) // prepare
			procDispatch.Call(uintptr(unsafe.Pointer(&event)))  // deliver
		} // end of loop
	}() // start it
} // end of function

// removeTray takes the icon away before the program ends.
func removeTray() { // start of function
	if tray.window != 0 { // an icon was added
		procNotify.Call(2, uintptr(unsafe.Pointer(&tray))) // delete it
	} // end of check
} // end of function
