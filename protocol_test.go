package main // tests for the program

import ( // tools used in this file
	"bytes"   // to compare byte lists
	"testing" // Go test tools
) // end of imports

// TestRequests compares messages with ones documented by the original project.
func TestRequests(t *testing.T) { // start of test
	if !bytes.Equal(makeRequest(4, 0), []byte{0xAA, 0xBB, 0xCC, 4, 1, 0, 0x31, 0x91}) { // known message
		t.Fatal("status request differs") // fail
	} // end of check
	if crcModbus([]byte("123456789")) != 0x4B37 || crcCcitt([]byte("123456789")) != 0x29B1 { // standard checks
		t.Fatal("checksum wrong") // fail
	} // end of check
} // end of test

// TestCapture decodes a real captured reply, split at every position.
func TestCapture(t *testing.T) { // start of test
	capture := []byte{0xDD, 0xEE, 0xFF, 4, 1, 0x1E, 0x14, 0xFF, 0xFF, 0xA0, 0, 1, 0, 0, 8, 0x0B, 0, 7, 0, 0, 0, 0, 2, 0, 0, 9, 0, 0, 4, 5, 0, 0, 0, 0x0C, 0x0D, 0x0E, 0xD0, 0xE3} // captured bytes
	for cut := 0; cut <= len(capture); cut++ {                                                                                                                                    // every split position
		first, rest := takeReplies(append([]byte{0x85, 0x86, 0x87, 2, 5, 0}, capture[:cut]...)) // noise plus first part
		second, rest := takeReplies(append(rest, capture[cut:]...))                             // second part
		all := append(first, second...)                                                         // join the answers
		if len(all) != 1 || len(rest) != 0 {                                                    // exactly one expected
			t.Fatal("decode failed at", cut) // fail
		} // end of check
		want := map[string]string{"anc": "off", "eq": "classic", "dual": "on", "game": "off", "prompts": "beeps", "spatial": "off", "volume-up-action": "next", "volume-down-action": "previous", "wind": "off"} // documented meaning
		for name, value := range want {                                                                                                                                                                          // each setting
			if readValue(name, all[0].data) != value { // compare
				t.Fatal(name, readValue(name, all[0].data)) // fail
			} // end of check
		} // end of loop
	} // end of loop
} // end of test
