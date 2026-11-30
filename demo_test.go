//go:build !windows

package main // tests that need the pretend headset

import "testing" // Go test tools

// TestEveryChange applies every choice to the pretend headset.
func TestEveryChange(t *testing.T) { // start of test
	connection, _ := openLink("", 1)   // pretend headset
	phones := &headset{connection}     // client
	for name, item := range settings { // every setting
		for choice := range item.values { // every choice
			if _, err := phones.change(name, choice); err != nil { // apply it
				t.Fatal(name, choice, err) // fail
			} // end of check
		} // end of choices
	} // end of settings
	if _, err := phones.change("eq", "loud"); err == nil { // invalid choice
		t.Fatal("invalid value accepted") // fail
	} // end of check
} // end of test

// find returns the menu line with the given label.
func find(t *testing.T, items []menuItem, label string) menuItem { // start of helper
	for _, item := range items { // each line
		if item.label == label { // found it
			return item // give it back
		} // end of check
	} // end of loop
	t.Fatal("menu line missing: ", label) // fail
	return menuItem{}                     // never reached
} // end of helper

// TestAutoConnectAndMenu checks automatic connecting and the tray menu.
func TestAutoConnectAndMenu(t *testing.T) { // start of test
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // temporary settings folder
	first := &app{}                          // new program
	first.tick()                             // nothing saved yet
	if first.phones != nil {                 // must not connect
		t.Fatal("connected without permission") // fail
	} // end of check
	first.connect("AA:BB:CC:DD:EE:FF", "Demo", 1)                // manual connection saves the device
	if err := first.setOption("autoconnect", true); err != nil { // turn the switch on
		t.Fatal(err) // fail
	} // end of check
	program := &app{choices: loadPreferences()} // restart the program
	program.tick()                              // should connect by itself
	if program.phones == nil {                  // not connected
		t.Fatal("did not connect automatically") // fail
	} // end of check
	find(t, find(t, program.menu(), "Equalizer").children, "Rock").action()      // click Rock
	if !find(t, find(t, program.menu(), "Equalizer").children, "Rock").checked { // check mark
		t.Fatal("Rock not applied") // fail
	} // end of check
	noise := find(t, program.menu(), "Noise control").children                          // noise submenu
	find(t, noise, "Ambient").action()                                                  // click Ambient
	if !find(t, find(t, program.menu(), "Noise control").children, "Ambient").checked { // check mark
		t.Fatal("Ambient not applied") // fail
	} // end of check
	for _, want := range []bool{true, false} { // switch game mode on and off
		find(t, program.menu(), "Game mode").action()             // click it
		if find(t, program.menu(), "Game mode").checked != want { // check mark
			t.Fatal("game mode wrong") // fail
		} // end of check
	} // end of loop
	find(t, program.menu(), "Disconnect").action() // click Disconnect
	program.tick()                                 // regular check
	if program.phones != nil {                     // must stay disconnected
		t.Fatal("reconnected after Disconnect") // fail
	} // end of check
	if !find(t, program.menu(), "Noise control").disabled { // controls greyed out
		t.Fatal("menu still enabled") // fail
	} // end of check
	find(t, program.menu(), "Connect").action() // click Connect
	if program.phones == nil {                  // should connect
		t.Fatal("Connect failed") // fail
	} // end of check
} // end of test
