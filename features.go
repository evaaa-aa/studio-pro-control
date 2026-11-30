package main // all files belong to one program

import ( // tools used in this file
	"errors"  // to check error kinds
	"strconv" // to turn numbers into text
	"time"    // for delays
) // end of imports

const checkEvery = 15 * time.Second // how often the connection is checked
const retryAfter = time.Minute      // wait after a failed automatic connection

// menuItem describes one line of the tray menu.
type menuItem struct { // start of the description
	label     string     // text shown
	checked   bool       // shows a check mark
	disabled  bool       // cannot be clicked
	separator bool       // draws a dividing line
	children  []menuItem // lines of a submenu
	action    func()     // what clicking does
} // end of the description

// snapshot is a copy of the headphone state that the menu can read without waiting.
type snapshot struct { // start of the description
	connected bool   // true when connected
	name      string // device name
	status    []byte // latest status bytes
} // end of the description

// current returns the saved choices.
func (a *app) current() preferences { // start of function
	a.countLoc.Lock()         // protect the choices
	defer a.countLoc.Unlock() // release when finished
	return a.choices          // give back a copy
} // end of function

// update changes the saved choices and writes them to disk.
func (a *app) update(edit func(choices *preferences)) error { // start of function
	a.countLoc.Lock()              // protect the choices
	defer a.countLoc.Unlock()      // release when finished
	wanted := a.choices            // copy the choices
	edit(&wanted)                  // change the copy
	err := savePreferences(wanted) // save it
	if err != nil {                // saving failed
		return err // keep the old choices
	} // end of check
	a.choices = wanted // use the new choices
	return nil         // success
} // end of function

// publish copies the state for the tray menu. The caller holds a.lock.
func (a *app) publish() { // start of function
	copied := snapshot{a.phones != nil, a.name, append([]byte{}, a.last...)} // make the copy
	a.countLoc.Lock()                                                        // protect it
	a.snap = copied                                                          // store it
	a.countLoc.Unlock()                                                      // release
} // end of function

// setOption turns one app switch on or off.
func (a *app) setOption(name string, enabled bool) error { // start of function
	if name == "background" { // keep running after closing
		return a.update(func(c *preferences) { c.Background = enabled }) // save it
	} // end of check
	if name == "autoconnect" { // connect automatically
		a.paused = false                                                  // allow automatic connections again
		a.nextTry = time.Time{}                                           // try without waiting
		return a.update(func(c *preferences) { c.AutoConnect = enabled }) // save it
	} // end of check
	if name == "startup" { // start with Windows
		return setStartup(enabled) // tell Windows
	} // end of check
	return errors.New("unknown option") // refuse anything else
} // end of function

// autoConnect connects to the saved headphones when that is wanted and possible.
// The caller holds a.lock.
func (a *app) autoConnect() { // start of function
	choices := a.current()                                   // saved choices
	if !choices.AutoConnect || a.paused || a.phones != nil { // not wanted now
		return // do nothing
	} // end of check
	if choices.Address == "" || time.Now().Before(a.nextTry) { // nothing saved, or waiting
		return // do nothing
	} // end of check
	list, err := listDevices() // ask Windows for paired devices
	if err != nil {            // not available
		return // try again later
	} // end of check
	for _, item := range list { // look at each device
		if item.Address == choices.Address && item.Connected { // our headphones are on
			a.connect(choices.Address, choices.Name, choices.Channel) // connect
			if a.phones == nil {                                      // it failed
				a.nextTry = time.Now().Add(retryAfter) // wait before trying again
			} // end of check
			return // done
		} // end of check
	} // end of loop
} // end of function

// tick checks an open connection, or tries to open one. The caller holds a.lock.
func (a *app) tick() { // start of function
	if a.phones == nil { // not connected
		a.autoConnect() // connect if wanted
		return          // done
	} // end of check
	status, err := a.phones.status() // reading changes nothing
	a.makeView(status, err)          // remember the result, or disconnect
} // end of function

// keepWatch runs tick again and again.
func (a *app) keepWatch() { // start of function
	for { // until the program ends
		a.lock.Lock()          // one Bluetooth action at a time
		a.tick()               // check the connection
		a.lock.Unlock()        // release
		time.Sleep(checkEvery) // wait
	} // end of loop
} // end of function

// changeSetting sends one new value. The caller holds a.lock.
func (a *app) changeSetting(name string, value string) view { // start of function
	if a.phones == nil { // not connected
		return a.makeView(nil, errors.New("Not connected")) // explain
	} // end of check
	status, err := a.phones.change(name, value) // apply the change
	if err != nil && len(status) == 0 {         // failed without new status
		var broken brokenLink         // used to test the error kind
		if !errors.As(err, &broken) { // connection still fine
			status, _ = a.phones.status() // show the real values
		} // end of check
	} // end of check
	return a.makeView(status, err) // result for the screen
} // end of function

// trayChange applies a setting chosen in the tray menu.
func (a *app) trayChange(name string, value string) { // start of function
	a.lock.Lock()                          // one Bluetooth action at a time
	result := a.changeSetting(name, value) // apply it
	a.lock.Unlock()                        // release
	if result.Error != "" {                // it failed
		showError(result.Error) // tell the user
	} // end of check
} // end of function

// trayConnect connects to the saved headphones from the tray menu.
func (a *app) trayConnect() { // start of function
	choices := a.current()                                              // saved choices
	a.lock.Lock()                                                       // one Bluetooth action at a time
	result := a.connect(choices.Address, choices.Name, choices.Channel) // connect
	a.lock.Unlock()                                                     // release
	if result.Error != "" {                                             // it failed
		showError(result.Error) // tell the user
	} // end of check
} // end of function

// disconnect closes the connection and pauses automatic connecting. The caller holds a.lock.
func (a *app) disconnect() { // start of function
	a.paused = true // the user wants it disconnected
	a.drop()        // close the connection
} // end of function

// trayDisconnect disconnects from the tray menu.
func (a *app) trayDisconnect() { // start of function
	a.lock.Lock()         // one Bluetooth action at a time
	defer a.lock.Unlock() // release when finished
	a.disconnect()        // close the connection
} // end of function

// menu builds the tray menu from the latest known state.
func (a *app) menu() []menuItem { // start of function
	a.countLoc.Lock()    // protect the shared values
	now := a.snap        // latest headphone state
	choices := a.choices // saved choices
	a.countLoc.Unlock()  // release

	// choice builds one clickable setting line.
	choice := func(label string, name string, value string) menuItem { // start of helper
		selected := now.connected && readValue(name, now.status) == value                         // is it the current value?
		click := func() { a.trayChange(name, value) }                                             // what clicking does
		return menuItem{label: label, checked: selected, disabled: !now.connected, action: click} // the line
	} // end of helper

	title := "Not connected" // first line of the menu
	if now.connected {       // connected
		title = "Connected: " + now.name                                       // show the device
		if len(now.status) > 0 && now.status[0] >= 1 && now.status[0] <= 100 { // battery known
			title = title + " (" + strconv.Itoa(int(now.status[0])) + "%)" // add the battery
		} // end of check
	} // end of check

	noise := []menuItem{ // noise control choices
		choice("Adaptive noise cancelling", "anc", "adaptive"), // adaptive
		choice("Gentle noise cancelling", "anc", "gentle"),     // gentle
		choice("General noise cancelling", "anc", "general"),   // general
		choice("Ultra noise cancelling", "anc", "ultra"),       // ultra
		choice("Off", "anc", "off"),                            // off
		choice("Ambient", "anc", "ambient"),                    // ambient
	} // end of noise choices
	sound := []menuItem{ // equalizer choices
		choice("Classic", "eq", "classic"),       // preset
		choice("Jazz", "eq", "jazz"),             // preset
		choice("Electronic", "eq", "electronic"), // preset
		choice("Pop", "eq", "pop"),               // preset
		choice("Classical", "eq", "classical"),   // preset
		choice("Rock", "eq", "rock"),             // preset
		choice("Bass", "eq", "bass"),             // preset
		choice("Treble", "eq", "treble"),         // preset
	} // end of equalizer choices
	next := "on"                                                     // value the game line will send
	gameOn := now.connected && readValue("game", now.status) == "on" // is game mode on?
	if gameOn {                                                      // already on
		next = "off" // clicking turns it off
	} // end of check
	game := choice("Game mode", "game", next) // game mode line
	game.checked = gameOn                     // check mark shows the current state

	link := menuItem{label: "Connect", disabled: choices.Address == "", action: a.trayConnect} // connect line
	if now.connected {                                                                         // connected
		link = menuItem{label: "Disconnect", action: a.trayDisconnect} // disconnect line
	} // end of check

	return []menuItem{ // the whole menu
		{label: title, disabled: true}, // state line
		{separator: true},              // divider
		{label: "Noise control", disabled: !now.connected, children: noise}, // noise submenu
		{label: "Equalizer", disabled: !now.connected, children: sound},     // sound submenu
		game,              // game mode
		{separator: true}, // divider
		link,              // connect or disconnect
		{label: "Open Studio Pro Control", action: a.show}, // open the window
		{label: "Quit", action: a.quit},                    // end the program
	} // end of menu
} // end of function
