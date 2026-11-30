package main // all files belong to one program

import ( // tools used in this file
	"crypto/rand"   // for the secret key
	_ "embed"       // to pack the screen file into the program
	"encoding/hex"  // to write the key as text
	"encoding/json" // to exchange data with the screen
	"errors"        // to check error kinds
	"fmt"           // to build text
	"net"           // to open a local port
	"net/http"      // to serve the screen
	"os"            // to find folders and quit
	"os/exec"       // to open the window
	"runtime"       // to know the operating system
	"strings"       // to adjust text
	"sync"          // to do one thing at a time
	"time"          // for delays
) // end of imports

//go:embed ui.html
var screen []byte // the user interface, stored inside the program

//go:embed logo.svg
var logo []byte // the logo, stored inside the program

// app holds everything the program remembers while running.
type app struct { // start of the description
	lock     sync.Mutex  // lets one Bluetooth action run at a time
	phones   *headset    // current connection, empty when disconnected
	name     string      // name of the connected device
	version  string      // firmware version
	windows  int         // number of open windows
	changed  int         // counts window openings and closings
	countLoc sync.Mutex  // protects the two counters
	choices  preferences // saved choices, protected by countLoc
	page     string      // address of the app window
	snap     snapshot    // state for the tray menu, protected by countLoc
	last     []byte      // latest status bytes, protected by lock
	paused   bool        // true after the user pressed Disconnect
	nextTry  time.Time   // earliest time for the next automatic connection
} // end of the description

// view is the information sent to the screen.
type view struct { // start of the description
	Connected   bool              `json:"connected"`   // true when connected
	Name        string            `json:"name"`        // device name
	Firmware    string            `json:"firmware"`    // firmware version
	Battery     int               `json:"battery"`     // percent, 0 means unknown
	Settings    map[string]string `json:"settings"`    // current values
	Error       string            `json:"error"`       // message for the user
	Raw         string            `json:"raw"`         // status bytes for diagnostics
	Background  bool              `json:"background"`  // background mode choice
	AutoConnect bool              `json:"autoconnect"` // automatic connection choice
	Startup     bool              `json:"startup"`     // start with Windows choice
} // end of the description

// makeView turns status data into information for the screen.
func (a *app) makeView(status []byte, problem error) view { // start of function
	var broken brokenLink            // used to test the error kind
	if errors.As(problem, &broken) { // the connection is unusable
		a.drop() // disconnect
	} // end of check
	if a.phones != nil && len(status) > 0 { // new status received
		a.last = status // remember it
	} // end of check
	if len(status) == 0 { // nothing new
		status = a.last // use what we know
	} // end of check
	a.publish()                                                                                                  // update the tray menu
	choices := a.current()                                                                                       // saved choices
	result := view{Connected: a.phones != nil, Name: a.name, Firmware: a.version, Settings: map[string]string{}} // basic facts
	result.Background = choices.Background                                                                       // background choice
	result.AutoConnect = choices.AutoConnect                                                                     // automatic connection choice
	result.Startup = startupEnabled()                                                                            // sign-in choice
	if problem != nil {                                                                                          // something went wrong
		result.Error = problem.Error() // include the message
	} // end of check
	if a.phones == nil || len(status) == 0 { // nothing to read
		return result // done
	} // end of check
	if status[0] >= 1 && status[0] <= 100 { // valid battery value
		result.Battery = int(status[0]) // store it
	} // end of check
	result.Raw = fmt.Sprintf("% X", status) // status bytes as text
	for key := range settings {             // every setting
		result.Settings[key] = readValue(key, status) // current value
	} // end of loop
	return result // give back the information
} // end of function

// drop closes the connection if there is one.
func (a *app) drop() { // start of function
	if a.phones != nil { // connected
		a.phones.connection.Close() // close it
		a.phones = nil              // forget it
	} // end of check
	a.last = nil // forget the old status
	a.publish()  // update the tray menu
} // end of function

// connect opens the connection and reads the status. It changes nothing.
func (a *app) connect(address string, name string, channel int) view { // start of function
	a.drop()                                      // close any old connection
	connection, err := openLink(address, channel) // connect
	if err != nil {                               // it failed
		return a.makeView(nil, fmt.Errorf("Could not connect: %v. Check that the headphones are on and paired, and close the UGREEN app on your phone", err)) // explain
	} // end of check
	a.phones = &headset{connection}  // remember the connection
	a.name = name                    // remember the name
	status, err := a.phones.status() // read the settings
	if err != nil {                  // no valid answer
		a.drop()                    // disconnect
		return a.makeView(nil, err) // explain
	} // end of check
	a.version, err = a.phones.firmware() // read the version
	if err != nil {                      // version not available
		a.version = "unknown"        // show unknown
		var broken brokenLink        // used to test the error kind
		if errors.As(err, &broken) { // connection unusable
			return a.makeView(nil, err) // explain
		} // end of check
	} // end of check
	a.paused = false                      // the user wants to be connected
	err = a.update(func(c *preferences) { // remember these headphones
		c.Address, c.Name, c.Channel = address, name, channel // device details
	}) // end of change
	return a.makeView(status, err) // success
} // end of function

// input is the data the screen sends with a request.
type input struct { // start of the description
	Address string `json:"address"` // device address
	Name    string `json:"name"`    // device name
	Channel int    `json:"channel"` // RFCOMM channel
	Key     string `json:"key"`     // setting name
	Value   string `json:"value"`   // new choice
	Enabled bool   `json:"enabled"` // switch position
} // end of the description

// send writes data to the screen.
func send(w http.ResponseWriter, data any) { // start of function
	w.Header().Set("Content-Type", "application/json") // say it is JSON
	json.NewEncoder(w).Encode(data)                    // write it
} // end of function

// watch stays open while the window is open.
func (a *app) watch(w http.ResponseWriter, r *http.Request) { // start of function
	a.countLoc.Lock()                                   // protect the counters
	a.windows++                                         // one more window
	a.changed++                                         // note the change
	a.countLoc.Unlock()                                 // release
	w.Header().Set("Content-Type", "text/event-stream") // keep the reply open
	fmt.Fprint(w, ": open\n\n")                         // send a first line
	if flusher, ok := w.(http.Flusher); ok {            // sending now is possible
		flusher.Flush() // send it
	} // end of check
	<-r.Context().Done()                            // wait until the window closes
	a.countLoc.Lock()                               // protect the counters
	a.windows--                                     // one window fewer
	a.changed++                                     // note the change
	mark := a.changed                               // remember this moment
	a.countLoc.Unlock()                             // release
	time.Sleep(6 * time.Second)                     // allow time for a page reload
	a.countLoc.Lock()                               // protect the counters
	closeNow := a.windows == 0 && a.changed == mark // nothing came back
	a.countLoc.Unlock()                             // release
	if closeNow && !a.current().Background {        // closed, and background mode is off
		a.quit() // end the program
	} // end of check
} // end of function

// show opens the app window, or brings the open one forward.
func (a *app) show() { // start of function
	a.countLoc.Lock()            // protect the counters
	isOpen := a.windows > 0      // is a window open?
	a.countLoc.Unlock()          // release
	if isOpen && focusWindow() { // bring it forward if possible
		return // done
	} // end of check
	err := openWindow(a.page) // open a new window
	if err != nil {           // it failed
		showError("Could not open the window: " + err.Error()) // tell the user
	} // end of check
} // end of function

// quit disconnects and ends the program.
func (a *app) quit() { // start of function
	a.lock.Lock() // wait for any Bluetooth action
	a.drop()      // disconnect
	removeTray()  // remove the tray icon
	os.Exit(0)    // end
} // end of function

// handler decides what to do with each request from the screen.
func (a *app) handler(host string, key string) http.Handler { // start of function
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // handle one request
		if r.Host != host { // wrong address name
			http.Error(w, "refused", http.StatusForbidden) // refuse
			return                                         // stop
		} // end of check
		if r.URL.Path == "/" { // the screen itself
			w.Header().Set("Content-Type", "text/html; charset=utf-8") // say it is a page
			w.Header().Set("Cache-Control", "no-store")                // do not keep a copy
			w.Write(screen)                                            // send the page
			return                                                     // stop
		} // end of check
		if r.URL.Path == "/logo.svg" { // the logo picture
			w.Header().Set("Content-Type", "image/svg+xml") // say it is a picture
			w.Write(logo)                                   // send it
			return                                          // stop
		} // end of check
		if r.URL.Path == "/alive" && r.URL.Query().Get("key") == key { // window watcher
			a.watch(w, r) // watch the window
			return        // stop
		} // end of check
		if r.Header.Get("X-Key") != key { // secret key missing
			http.Error(w, "refused", http.StatusForbidden) // refuse
			return                                         // stop
		} // end of check
		data := input{}                  // space for the request data
		if r.Method == http.MethodPost { // data was sent
			err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&data) // read it
			if err != nil {                                                            // unreadable
				http.Error(w, "bad request", http.StatusBadRequest) // refuse
				return                                              // stop
			} // end of check
		} else if r.URL.Path != "/api/devices" { // other actions need POST
			http.Error(w, "bad request", http.StatusMethodNotAllowed) // refuse
			return                                                    // stop
		} // end of check
		if r.URL.Path == "/api/quit" { // quit button
			send(w, view{}) // answer first
			go func() {     // then, separately
				time.Sleep(300 * time.Millisecond) // let the answer leave
				a.quit()                           // end the program
			}() // start it
			return // stop
		} // end of check
		a.lock.Lock()         // one Bluetooth action at a time
		defer a.lock.Unlock() // release when finished
		switch r.URL.Path {   // choose the action
		case "/api/state": // the window has just opened
			a.autoConnect()      // connect if wanted
			var status []byte    // current settings
			var problem error    // possible error
			if a.phones != nil { // connected
				status, problem = a.phones.status() // read the settings
			} // end of check
			send(w, a.makeView(status, problem)) // answer
		case "/api/peek": // regular screen update, no Bluetooth traffic
			send(w, a.makeView(nil, nil)) // answer
		case "/api/option": // an app switch was clicked
			err := a.setOption(data.Key, data.Enabled) // change it
			if err != nil {                            // it failed
				err = fmt.Errorf("Could not save this choice: %w", err) // explain
			} // end of check
			result := a.makeView(nil, nil) // current state
			if err != nil {                // there is an error
				result.Error = err.Error() // include it
			} // end of check
			send(w, result) // answer
		case "/api/devices": // list paired devices
			list, err := listDevices() // ask Windows
			message := ""              // no error yet
			if err != nil {            // it failed
				message = err.Error() // keep the message
			} // end of check
			send(w, map[string]any{"devices": list, "error": message}) // answer
		case "/api/connect": // connect button
			if data.Channel < 1 || data.Channel > 30 { // outside the allowed range
				data.Channel = 1 // use the normal channel
			} // end of check
			send(w, a.connect(strings.TrimSpace(data.Address), data.Name, data.Channel)) // connect and answer
		case "/api/disconnect": // disconnect button
			a.disconnect()                // close the connection
			send(w, a.makeView(nil, nil)) // answer
		case "/api/refresh": // refresh button
			if a.phones == nil { // not connected
				send(w, a.makeView(nil, errors.New("Not connected"))) // explain
				return                                                // stop
			} // end of check
			status, err := a.phones.status() // read the settings
			send(w, a.makeView(status, err)) // answer
		case "/api/set": // a setting was clicked
			send(w, a.changeSetting(data.Key, data.Value)) // apply and answer
		default: // anything else
			http.NotFound(w, r) // not found
		} // end of choice
	}) // end of request handling
} // end of function

// openWindow shows the screen in its own window.
func openWindow(address string) error { // start of function
	if runtime.GOOS != "windows" { // testing computer
		fmt.Println(address) // print the address
		return nil           // done
	} // end of check
	folders := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} // install folders
	browsers := []string{`\Microsoft\Edge\Application\msedge.exe`, `\Google\Chrome\Application\chrome.exe`}   // Edge first, then Chrome
	for _, browser := range browsers {                                                                        // each browser
		for _, folder := range folders { // each folder
			path := folder + browser        // full location
			_, err := os.Stat(path)         // does it exist?
			if folder == "" || err != nil { // no
				continue // try the next one
			} // end of check
			return exec.Command(path, "--app="+address, "--window-size=480,900").Start() // open an app window
		} // end of folder loop
	} // end of browser loop
	opener := os.Getenv("SystemRoot") + `\System32\rundll32.exe`                // Windows helper
	return exec.Command(opener, "url.dll,FileProtocolHandler", address).Start() // use the default browser
} // end of function

// main is where the program starts.
func main() { // start of function
	quiet := len(os.Args) > 1 && os.Args[1] == "--tray" // started by Windows at sign-in
	if alreadyRunning(quiet) {                          // another copy is open
		return // stop this copy
	} // end of check
	secret := make([]byte, 16)  // space for a random key
	_, err := rand.Read(secret) // fill it
	if err != nil {             // it failed
		showError(err.Error()) // tell the user
		return                 // stop
	} // end of check
	key := hex.EncodeToString(secret)                 // key as text
	listener, err := net.Listen("tcp", "127.0.0.1:0") // port reachable only from this PC
	if err != nil {                                   // it failed
		showError("Could not start: " + err.Error()) // tell the user
		return                                       // stop
	} // end of check
	host := listener.Addr().String()             // address with port number
	program := &app{choices: loadPreferences()}  // program state with saved choices
	program.page = "http://" + host + "/#" + key // address of the window
	startTray(program.show, program.menu)        // show the tray icon
	if startupEnabled() {                        // start with Windows is on
		setStartup(true) // keep the saved program location current
	} // end of check
	go program.keepWatch() // check the connection regularly
	if !quiet {            // normal start
		err = openWindow(program.page) // show the window
		if err != nil {                // it failed
			showError("Could not open the window: " + err.Error()) // tell the user
			return                                                 // stop
		} // end of check
		time.AfterFunc(2*time.Minute, func() { // safety timer
			program.countLoc.Lock()                 // protect the counters
			never := program.changed == 0           // no window ever appeared
			program.countLoc.Unlock()               // release
			if never && runtime.GOOS == "windows" { // nothing to show
				program.quit() // end the program
			} // end of check
		}) // end of timer
	} // end of check
	err = http.Serve(listener, program.handler(host, key)) // serve the screen until quit
	showError(err.Error())                                 // only reached on failure
} // end of function
