package main // all files belong to one program

import "fmt" // used to build text messages

// This file holds the message format of the UGREEN Studio Pro (HP206).
// It is ported from the MIT-licensed ugreen-studio-cli project.

const infoCommand byte = 0x04     // command that asks for all current settings
const firmwareCommand byte = 0x01 // command that asks for the firmware version

// setting describes one thing that can be changed on the headphones.
type setting struct { // start of the description
	command byte            // command number that changes it
	offset  int             // position of its value in the status reply
	values  map[string]byte // allowed choices and the byte for each one
} // end of the description

var onOff = map[string]byte{"off": 0x00, "on": 0x01} // choices for simple switches

var buttonActions = map[string]byte{"none": 0x00, "next": 0x04, "previous": 0x05} // choices for button holds

// settings lists every change this program is able to send.
var settings = map[string]setting{ // start of the list
	"anc":                {0x09, 3, map[string]byte{"off": 0xA0, "ultra": 0xA1, "general": 0xB1, "gentle": 0xC1, "adaptive": 0xD1, "ambient": 0xA2}},        // noise control
	"eq":                 {0x05, 4, map[string]byte{"classic": 0, "jazz": 1, "electronic": 2, "pop": 3, "classical": 4, "rock": 5, "bass": 6, "treble": 7}}, // sound preset
	"dual":               {0x06, 5, onOff},                                                                                                                  // connect two devices
	"game":               {0x08, 6, onOff},                                                                                                                  // low delay game mode
	"prompts":            {0x0C, 16, map[string]byte{"voice": 0, "beeps": 2}},                                                                               // voice or beep prompts
	"spatial":            {0x12, 20, onOff},                                                                                                                 // spatial audio
	"volume-up-action":   {0x14, 22, buttonActions},                                                                                                         // hold volume up
	"volume-down-action": {0x15, 23, buttonActions},                                                                                                         // hold volume down
	"wind":               {0x17, 25, onOff},                                                                                                                 // wind noise reduction
} // end of the list

// crcModbus makes the checksum for messages sent to the headphones.
func crcModbus(data []byte) uint16 { // start of function
	crc := uint16(0xFFFF)        // required starting value
	for _, value := range data { // visit each byte
		crc = crc ^ uint16(value)      // mix the byte in
		for bit := 0; bit < 8; bit++ { // process its 8 bits
			if crc&1 != 0 { // lowest bit is set
				crc = (crc >> 1) ^ 0xA001 // shift and apply the pattern
			} else { // lowest bit is clear
				crc = crc >> 1 // only shift
			} // end of bit check
		} // end of bit loop
	} // end of byte loop
	return crc // give back the checksum
} // end of function

// crcCcitt makes the checksum for messages received from the headphones.
func crcCcitt(data []byte) uint16 { // start of function
	crc := uint16(0xFFFF)        // required starting value
	for _, value := range data { // visit each byte
		crc = crc ^ (uint16(value) << 8) // mix the byte into the top half
		for bit := 0; bit < 8; bit++ {   // process its 8 bits
			if crc&0x8000 != 0 { // highest bit is set
				crc = (crc << 1) ^ 0x1021 // shift and apply the pattern
			} else { // highest bit is clear
				crc = crc << 1 // only shift
			} // end of bit check
		} // end of bit loop
	} // end of byte loop
	return crc // give back the checksum
} // end of function

// makeRequest builds one complete message carrying a single value byte.
func makeRequest(command byte, value byte) []byte { // start of function
	frame := []byte{0xAA, 0xBB, 0xCC, command, 1, value} // header, command, length, value
	crc := crcModbus(frame[3:])                          // checksum skips the header
	frame = append(frame, byte(crc), byte(crc>>8))       // add checksum, low byte first
	return frame                                         // give back the message
} // end of function

// reply is one verified answer from the headphones.
type reply struct { // start of the description
	command byte   // command being answered
	success bool   // true when the headphones accepted it
	data    []byte // content of the answer
} // end of the description

// takeReplies pulls complete answers out of the received bytes.
// It returns the answers and the bytes that are still incomplete.
func takeReplies(buffer []byte) ([]reply, []byte) { // start of function
	var replies []reply    // answers found so far
	for len(buffer) >= 3 { // need at least a header
		if buffer[0] != 0xDD || buffer[1] != 0xEE || buffer[2] != 0xFF { // not a reply header
			buffer = buffer[1:] // skip one byte
			continue            // try again
		} // end of header check
		if len(buffer) < 6 { // length byte not here yet
			break // wait for more bytes
		} // end of check
		total := int(buffer[5]) + 8 // full size of this answer
		if len(buffer) < total {    // answer not complete yet
			break // wait for more bytes
		} // end of check
		received := uint16(buffer[total-2]) | uint16(buffer[total-1])<<8 // checksum that arrived
		if crcCcitt(buffer[3:total-2]) != received {                     // checksum is wrong
			buffer = buffer[1:] // skip one byte
			continue            // look for the next header
		} // end of checksum check
		data := append([]byte{}, buffer[6:total-2]...)                    // copy the content
		replies = append(replies, reply{buffer[3], buffer[4] != 0, data}) // save the answer
		buffer = buffer[total:]                                           // remove it from the buffer
	} // end of loop
	return replies, buffer // answers and leftovers
} // end of function

// readValue finds the name of a setting's current value in the status data.
func readValue(name string, status []byte) string { // start of function
	item := settings[name]          // look up the setting
	if item.offset >= len(status) { // headphones did not send it
		return "" // unknown
	} // end of check
	raw := status[item.offset]          // the current byte
	if name == "anc" && raw&0x0F == 0 { // low digit 0 means off
		return "off" // noise control is off
	} // end of check
	if name == "anc" && raw&0x0F == 2 { // low digit 2 means ambient
		return "ambient" // ambient sound is on
	} // end of check
	for choice, code := range item.values { // compare with every choice
		if code == raw { // found it
			return choice // give back its name
		} // end of check
	} // end of loop
	return "" // unrecognised value
} // end of function

// formatFirmware turns the firmware answer into text such as 0.2.5.
func formatFirmware(data []byte) string { // start of function
	if len(data) < 3 { // too short to read
		return "unknown" // cannot tell
	} // end of check
	if data[0] == 0 && data[1] == 0 && data[2] == 0 && len(data) >= 6 { // first group is empty
		data = data[3:] // use the second group
	} // end of check
	return fmt.Sprintf("%d.%d.%d", data[0], data[1], data[2]) // join with dots
} // end of function
