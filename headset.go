package main // all files belong to one program

import ( // tools used in this file
	"errors" // to create error messages
	"fmt"    // to build text
	"time"   // for time limits
) // end of imports

const replyTimeout = 4 * time.Second // longest wait for one answer

// link is an open connection that can carry bytes.
type link interface { // start of the description
	Send(data []byte, deadline time.Time) error             // send all bytes
	Receive(buffer []byte, deadline time.Time) (int, error) // wait for some bytes
	Close()                                                 // end the connection
} // end of the description

// device is one paired Bluetooth device shown in the list.
type device struct { // start of the description
	Name      string `json:"name"`      // name shown by Windows
	Address   string `json:"address"`   // Bluetooth address
	Connected bool   `json:"connected"` // true when Windows is connected to it
} // end of the description

// brokenLink marks errors after which the connection must be closed.
type brokenLink struct{ cause error } // wraps the original error

// Error returns the message of a broken connection.
func (b brokenLink) Error() string { return "Connection problem: " + b.cause.Error() } // readable text

// headset talks to one pair of headphones.
type headset struct { // start of the description
	connection link // the open connection
} // end of the description

// ask sends one command and waits for the matching answer.
func (h *headset) ask(command byte, value byte) (reply, error) { // start of function
	deadline := time.Now().Add(replyTimeout)                        // time limit
	err := h.connection.Send(makeRequest(command, value), deadline) // send the message
	if err != nil {                                                 // sending failed
		return reply{}, brokenLink{err} // report it
	} // end of check
	var pending []byte                // bytes not yet decoded
	chunk := make([]byte, 512)        // space for incoming bytes
	for time.Now().Before(deadline) { // keep reading until the limit
		count, err := h.connection.Receive(chunk, deadline) // read some bytes
		if err != nil {                                     // reading failed
			return reply{}, brokenLink{err} // report it
		} // end of check
		if count == 0 { // the other side closed
			return reply{}, brokenLink{errors.New("the headphones closed the connection")} // report it
		} // end of check
		pending = append(pending, chunk[:count]...) // keep the new bytes
		var replies []reply                         // answers decoded now
		replies, pending = takeReplies(pending)     // decode them
		for _, answer := range replies {            // check each answer
			if answer.command != command { // answers something else
				continue // ignore it
			} // end of check
			if !answer.success { // headphones refused
				return reply{}, errors.New("the headphones rejected the command") // report it
			} // end of check
			return answer, nil // this is the answer we wanted
		} // end of answer loop
	} // end of read loop
	return reply{}, brokenLink{errors.New("the headphones did not answer in time")} // gave up
} // end of function

// status reads all current settings. It changes nothing.
func (h *headset) status() ([]byte, error) { // start of function
	answer, err := h.ask(infoCommand, 0) // ask for the status
	if err != nil {                      // it failed
		return nil, err // pass the error on
	} // end of check
	if len(answer.data) < 8 { // too short to be valid
		return nil, brokenLink{errors.New("the status reply was too short; is this a Studio Pro?")} // report it
	} // end of check
	return answer.data, nil // give back the status
} // end of function

// firmware reads the firmware version. It changes nothing.
func (h *headset) firmware() (string, error) { // start of function
	answer, err := h.ask(firmwareCommand, 0) // ask for the version
	if err != nil {                          // it failed
		return "", err // pass the error on
	} // end of check
	return formatFirmware(answer.data), nil // give back readable text
} // end of function

// change sends one new value, then reads the status to confirm it.
func (h *headset) change(name string, choice string) ([]byte, error) { // start of function
	item, found := settings[name] // look up the setting
	if !found {                   // no such setting
		return nil, errors.New("unknown setting") // refuse
	} // end of check
	code, found := item.values[choice] // look up the choice
	if !found {                        // no such choice
		return nil, errors.New("unknown value") // refuse
	} // end of check
	before, err := h.status() // check the headphones answer first
	if err != nil {           // no valid status
		return nil, err // do not write anything
	} // end of check
	if item.offset >= len(before) { // this firmware does not report it
		return nil, errors.New("your firmware does not report this setting, so it was not changed") // refuse
	} // end of check
	if name == "spatial" { // this command sends no normal answer
		err = h.connection.Send(makeRequest(item.command, code), time.Now().Add(replyTimeout)) // just send it
		if err != nil {                                                                        // sending failed
			err = brokenLink{err} // mark the connection as broken
		} // end of check
	} else { // all other commands answer
		_, err = h.ask(item.command, code) // send and wait
	} // end of choice
	if err != nil { // the change failed
		return nil, fmt.Errorf("%w. It may still have been applied, so reconnect and check", err) // explain
	} // end of check
	var after []byte                           // status after the change
	for attempt := 0; attempt < 3; attempt++ { // allow a short delay
		time.Sleep(200 * time.Millisecond) // give the headphones a moment
		after, err = h.status()            // read the status again
		if err != nil {                    // reading failed
			return nil, err // report it
		} // end of check
		if readValue(name, after) == choice { // the new value is there
			return after, nil // success
		} // end of check
	} // end of loop
	return after, errors.New("the headphones did not apply that change") // report the mismatch
} // end of function
