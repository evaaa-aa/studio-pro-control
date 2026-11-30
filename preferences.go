package main // all files belong to one program

import ( // tools used in this file
	"encoding/json" // to read and write the settings file
	"os"            // to work with files
	"path/filepath" // to join folder names
) // end of imports

// preferences holds the choices that are remembered between starts.
type preferences struct { // start of the description
	Background  bool   `json:"background"`  // keep running after the window closes
	AutoConnect bool   `json:"autoconnect"` // connect to the saved headphones
	Address     string `json:"address"`     // address of the last headphones
	Name        string `json:"name"`        // name of the last headphones
	Channel     int    `json:"channel"`     // Bluetooth channel last used
} // end of the description

// preferencesPath returns where the settings file is stored.
func preferencesPath() (string, error) { // start of function
	folder, err := os.UserConfigDir() // the user's AppData folder on Windows
	if err != nil {                   // folder not found
		return "", err // report it
	} // end of check
	return filepath.Join(folder, "StudioProControl", "settings.json"), nil // full file location
} // end of function

// loadPreferences reads the saved choices. Missing files give the defaults.
func loadPreferences() preferences { // start of function
	saved := preferences{}         // default: background mode off
	path, err := preferencesPath() // find the file
	if err != nil {                // not possible
		return saved // use the defaults
	} // end of check
	data, err := os.ReadFile(path) // read the file
	if err != nil {                // no file yet
		return saved // use the defaults
	} // end of check
	err = json.Unmarshal(data, &saved) // understand its content
	if err != nil {                    // damaged file
		return preferences{} // use the defaults
	} // end of check
	return saved // give back the choices
} // end of function

// savePreferences writes the choices to the settings file.
func savePreferences(choices preferences) error { // start of function
	path, err := preferencesPath() // find the file
	if err != nil {                // not possible
		return err // report it
	} // end of check
	err = os.MkdirAll(filepath.Dir(path), 0o700) // create the folder if needed
	if err != nil {                              // it failed
		return err // report it
	} // end of check
	data, err := json.Marshal(choices) // convert the choices to text
	if err != nil {                    // it failed
		return err // report it
	} // end of check
	return os.WriteFile(path, data, 0o600) // save the file
} // end of function
