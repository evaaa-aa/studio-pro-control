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
