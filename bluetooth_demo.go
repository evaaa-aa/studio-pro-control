//go:build !windows

// This file is only used for testing on non-Windows computers.
// It is NOT part of the Windows program. It imitates a headset.

package main // all files belong to one program

import ( // tools used in this file
	"fmt"  // to print messages
	"time" // for time limits
) // end of imports

// fakeLink pretends to be a connected headset.
type fakeLink struct { // start of the description
	state   []byte // pretend status data
	waiting []byte // bytes ready to be received
} // end of the description

// fakeReply builds an answer the way the headset does.
func fakeReply(command byte, data []byte) []byte { // start of function
	frame := append([]byte{0xDD, 0xEE, 0xFF, command, 1, byte(len(data))}, data...) // header and content
	crc := crcCcitt(frame[3:])                                                      // checksum
	return append(frame, byte(crc), byte(crc>>8))                                   // finished answer
} // end of function

// newFake creates the pretend headset using a real captured status.
func newFake() *fakeLink { // start of function
	state := []byte{0x50, 0xFF, 0xFF, 0xA0, 0, 1, 0, 0, 8, 0x0B, 0, 7, 0, 0, 0, 0, 2, 0, 0, 9, 0, 0, 4, 5, 0, 0, 0, 12, 13, 14} // sample data
	return &fakeLink{state: state}                                                                                              // give back the fake
} // end of function

// Send reads a request and prepares the answer.
func (f *fakeLink) Send(data []byte, deadline time.Time) error { // start of function
	command, value := data[3], data[5] // what was asked
	if command == infoCommand {        // status request
		f.waiting = append(f.waiting, fakeReply(command, f.state)...) // answer with the status
		return nil                                                    // done
	} // end of check
	if command == firmwareCommand { // version request
		f.waiting = append(f.waiting, fakeReply(command, []byte{0, 2, 5})...) // answer 0.2.5
		return nil                                                            // done
	} // end of check
	for _, item := range settings { // find the setting
		if item.command == command { // found it
			f.state[item.offset] = value // store the new value
		} // end of check
	} // end of loop
	if command != 0x12 { // spatial audio has no normal answer
		f.waiting = append(f.waiting, fakeReply(command, []byte{value})...) // acknowledge
	} // end of check
	return nil // done
} // end of function

// Receive hands over the prepared answer.
func (f *fakeLink) Receive(buffer []byte, deadline time.Time) (int, error) { // start of function
	count := copy(buffer, f.waiting) // copy what fits
	f.waiting = f.waiting[count:]    // remove it
	return count, nil                // number of bytes
} // end of function

// Close does nothing for the fake.
func (f *fakeLink) Close() {} // nothing to close

// listDevices returns one pretend device.
func listDevices() ([]device, error) { // start of function
	return []device{{"UGREEN Studio Pro (demo)", "AA:BB:CC:DD:EE:FF", true}}, nil // sample list
} // end of function

// openLink returns the pretend headset.
func openLink(address string, channel int) (link, error) { return newFake(), nil } // always works

// showError prints the message.
func showError(message string) { fmt.Println(message) } // print it
