//go:build windows

package main // all files belong to one program

import ( // tools used in this file
	"errors"  // to create error messages
	"fmt"     // to build text
	"net"     // to read the Bluetooth address
	"os"      // to find the Windows folder
	"syscall" // to call Windows functions
	"time"    // for time limits
	"unsafe"  // to pass memory addresses to Windows
) // end of imports

var system32 = os.Getenv("SystemRoot") + `\System32\`         // folder of Windows libraries
var winsock = syscall.NewLazyDLL(system32 + "ws2_32.dll")     // network library
var bluetooth = syscall.NewLazyDLL(system32 + "bthprops.cpl") // Bluetooth library
var procSocket = winsock.NewProc("socket")                    // creates a socket
var procIoctl = winsock.NewProc("ioctlsocket")                // changes socket mode
var procConnect = winsock.NewProc("connect")                  // connects a socket
var procOption = winsock.NewProc("getsockopt")                // reads a socket error
var procSelect = winsock.NewProc("select")                    // waits for a socket
var procReceive = winsock.NewProc("recv")                     // receives bytes
var procSend = winsock.NewProc("send")                        // sends bytes
var procFirst = bluetooth.NewProc("BluetoothFindFirstDevice") // starts the device list
var procNext = bluetooth.NewProc("BluetoothFindNextDevice")   // reads the next device
var procClose = bluetooth.NewProc("BluetoothFindDeviceClose") // ends the device list

const wouldBlock = syscall.Errno(10035) // Windows code for "not finished yet"

// deviceInfo matches the Windows BLUETOOTH_DEVICE_INFO layout.
type deviceInfo struct { // start of layout
	size          uint32      // size of this structure
	padding       uint32      // gap required by Windows
	address       uint64      // Bluetooth address
	class         uint32      // kind of device
	connected     int32       // not zero when connected
	remembered    int32       // not zero when remembered
	authenticated int32       // not zero when paired
	lastSeen      [8]uint16   // time last seen
	lastUsed      [8]uint16   // time last used
	name          [248]uint16 // device name
} // end of layout

// searchOptions matches the Windows BLUETOOTH_DEVICE_SEARCH_PARAMS layout.
type searchOptions struct { // start of layout
	size          uint32  // size of this structure
	authenticated uint32  // include paired devices
	remembered    uint32  // include remembered devices
	unknown       uint32  // include unknown devices
	connected     uint32  // include connected devices
	inquiry       uint32  // search the air for devices
	timeout       uint8   // search time
	radio         uintptr // which adapter, 0 means all
} // end of layout

// These two lines stop the build if the layouts have the wrong size.
var _ [560]byte = [unsafe.Sizeof(deviceInfo{})]byte{}   // must be 560 bytes
var _ [40]byte = [unsafe.Sizeof(searchOptions{})]byte{} // must be 40 bytes

// listDevices returns the devices already paired with Windows.
func listDevices() ([]device, error) { // start of function
	err := procFirst.Find() // check the Bluetooth function exists
	if err != nil {         // it is missing
		return nil, err // report it
	} // end of check
	options := searchOptions{authenticated: 1}                                                                // only paired devices, no scanning
	options.size = uint32(unsafe.Sizeof(options))                                                             // tell Windows the size
	info := deviceInfo{}                                                                                      // space for one result
	info.size = uint32(unsafe.Sizeof(info))                                                                   // tell Windows the size
	handle, _, callError := procFirst.Call(uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&info))) // get the first device
	if handle == 0 {                                                                                          // nothing came back
		if callError == syscall.Errno(259) { // 259 means no more items
			return []device{}, nil // empty list
		} // end of check
		return nil, fmt.Errorf("could not list Bluetooth devices (is Bluetooth on?): %v", callError) // report it
	} // end of check
	defer procClose.Call(handle) // close the list when done
	found := []device{}          // devices collected
	for {                        // repeat for every device
		a := info.address                                                                                                                // short name for the address
		address := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", byte(a>>40), byte(a>>32), byte(a>>24), byte(a>>16), byte(a>>8), byte(a)) // readable address
		name := syscall.UTF16ToString(info.name[:])                                                                                      // readable name
		found = append(found, device{name, address, info.connected != 0})                                                                // add to the list
		more, _, _ := procNext.Call(handle, uintptr(unsafe.Pointer(&info)))                                                              // get the next device
		if more == 0 {                                                                                                                   // no more devices
			break // leave the loop
		} // end of check
	} // end of loop
	return found, nil // give back the list
} // end of function

// socketSet matches the Windows fd_set layout.
type socketSet struct { // start of layout
	count   uint32      // number of sockets in the set
	sockets [64]uintptr // the sockets
} // end of layout

// waitTime matches the Windows timeval layout.
type waitTime struct { // start of layout
	seconds      int32 // whole seconds
	microseconds int32 // remaining millionths
} // end of layout

// bluetoothLink is an open Bluetooth serial (RFCOMM) connection.
type bluetoothLink struct{ socket uintptr } // holds the Windows socket

// wait pauses until the socket can be read or written.
func (b *bluetoothLink) wait(reading bool, deadline time.Time) error { // start of function
	left := time.Until(deadline) // time remaining
	if left <= 0 {               // none left
		return errors.New("timed out") // report it
	} // end of check
	limit := waitTime{int32(left / time.Second), int32((left % time.Second) / time.Microsecond)} // convert the time
	ready := socketSet{count: 1}                                                                 // socket we wait for
	ready.sockets[0] = b.socket                                                                  // put it in the set
	failed := ready                                                                              // second set for failures
	var result uintptr                                                                           // answer from Windows
	var callError error                                                                          // error from Windows
	if reading {                                                                                 // wait for incoming bytes
		result, _, callError = procSelect.Call(0, uintptr(unsafe.Pointer(&ready)), 0, uintptr(unsafe.Pointer(&failed)), uintptr(unsafe.Pointer(&limit))) // call select
	} else { // wait until sending is possible
		result, _, callError = procSelect.Call(0, 0, uintptr(unsafe.Pointer(&ready)), uintptr(unsafe.Pointer(&failed)), uintptr(unsafe.Pointer(&limit))) // call select
	} // end of choice
	if int32(result) < 0 { // select itself failed
		return callError // report it
	} // end of check
	if result == 0 { // nothing happened in time
		return errors.New("timed out") // report it
	} // end of check
	if failed.count != 0 { // the socket reported a failure
		var code int32                                                                                            // error number
		size := int32(4)                                                                                          // size of the number
		procOption.Call(b.socket, 0xFFFF, 0x1007, uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&size))) // read it
		return fmt.Errorf("Bluetooth error %d: %v", code, syscall.Errno(code))                                    // report it
	} // end of check
	return nil // the socket is ready
} // end of function

// openLink connects to the headphones on the given channel.
func openLink(address string, channel int) (link, error) { // start of function
	var data syscall.WSAData                 // details filled in by Windows
	err := syscall.WSAStartup(0x0202, &data) // start the network library
	if err != nil {                          // it failed
		return nil, err // report it
	} // end of check
	parts, err := net.ParseMAC(address) // split the address into six bytes
	if err != nil || len(parts) != 6 {  // wrong format
		return nil, errors.New("the Bluetooth address is not valid") // report it
	} // end of check
	socket, _, callError := procSocket.Call(32, 1, 3) // Bluetooth, stream, RFCOMM
	if socket == ^uintptr(0) {                        // creation failed
		return nil, fmt.Errorf("could not use Bluetooth: %v", callError) // report it
	} // end of check
	connection := &bluetoothLink{socket}                                                       // wrap the socket
	mode := uint32(1)                                                                          // 1 means do not block
	result, _, callError := procIoctl.Call(socket, 0x8004667E, uintptr(unsafe.Pointer(&mode))) // set the mode
	if int32(result) != 0 {                                                                    // it failed
		connection.Close()    // tidy up
		return nil, callError // report it
	} // end of check
	var target [30]byte                  // Windows SOCKADDR_BTH, 30 bytes
	target[0] = 32                       // address family: Bluetooth
	for index := 0; index < 6; index++ { // copy the address
		target[2+index] = parts[5-index] // lowest byte goes first
	} // end of loop
	target[26] = byte(channel)                                                               // RFCOMM channel number
	result, _, callError = procConnect.Call(socket, uintptr(unsafe.Pointer(&target[0])), 30) // start connecting
	if int32(result) != 0 {                                                                  // not connected yet
		if callError != wouldBlock { // a real failure
			connection.Close()    // tidy up
			return nil, callError // report it
		} // end of check
		err = connection.wait(false, time.Now().Add(15*time.Second)) // wait for the connection
		if err != nil {                                              // it failed
			connection.Close() // tidy up
			return nil, err    // report it
		} // end of check
	} // end of check
	return connection, nil // connected
} // end of function

// Send writes every byte to the headphones.
func (b *bluetoothLink) Send(data []byte, deadline time.Time) error { // start of function
	for len(data) > 0 { // until everything is sent
		result, _, callError := procSend.Call(b.socket, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0) // send
		count := int(int32(result))                                                                               // bytes accepted
		if count > 0 {                                                                                            // some were sent
			data = data[count:] // remove them
			continue            // send the rest
		} // end of check
		if count < 0 && callError != wouldBlock { // a real failure
			return callError // report it
		} // end of check
		err := b.wait(false, deadline) // wait until ready
		if err != nil {                // it failed
			return err // report it
		} // end of check
	} // end of loop
	return nil // all sent
} // end of function

// Receive waits for bytes from the headphones.
func (b *bluetoothLink) Receive(buffer []byte, deadline time.Time) (int, error) { // start of function
	for { // repeat until something happens
		result, _, callError := procReceive.Call(b.socket, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0) // read
		count := int(int32(result))                                                                                      // bytes read
		if count >= 0 {                                                                                                  // data, or 0 when closed
			return count, nil // give back the count
		} // end of check
		if callError != wouldBlock { // a real failure
			return 0, callError // report it
		} // end of check
		err := b.wait(true, deadline) // wait for data
		if err != nil {               // it failed
			return 0, err // report it
		} // end of check
	} // end of loop
} // end of function

// Close ends the connection.
func (b *bluetoothLink) Close() { syscall.Closesocket(syscall.Handle(b.socket)) } // close the socket

// showError displays a Windows message box.
func showError(message string) { // start of function
	box := syscall.NewLazyDLL(system32 + "user32.dll").NewProc("MessageBoxW")        // find the function
	text, _ := syscall.UTF16PtrFromString(message)                                   // convert the message
	title, _ := syscall.UTF16PtrFromString("Studio Pro Control")                     // convert the title
	box.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10) // show it with an error icon
} // end of function
