<img src="logo.png" alt="Studio Pro Control logo" width="128">

# Studio Pro Control

**A Windows port of [ugreen-studio-cli](https://github.com/nglmercer/ugreen-studio-cli) by nglmercer**, rewritten in Go with a graphical interface. This is a separate project, not made or endorsed by the original author.

An unofficial Windows app for changing settings on **UGREEN Studio Pro** headphones.

> This project is not affiliated with or endorsed by UGREEN.

> I just wanted a program to control some of the features of my headphones because apparently, it's impossible to make a PC port of a certain program. This is completely AI-made. I'm not proud of it, but it really does the job. Wanted to share this slop, so here it is.

![Screenshot with a simulated headset](screenshot.png)

*Screenshot taken in a test version with a simulated headset.*

## Features

- Battery level and firmware version
- Noise cancelling (4 levels), off and ambient modes
- Wind noise reduction
- 8 equalizer presets
- Game mode, spatial audio and dual device connection
- Voice or beep prompts
- Volume button hold actions
- Optional background mode with a tray icon
- Tray quick controls: noise control, equalizer, game mode, connect and disconnect
- Optional automatic connection to the headphones you used last
- Optional start with Windows

Not included: custom equalizer, LDAC or codec selection, find headphones, reset and firmware updates.

## Requirements

- UGREEN Studio Pro headphones (do not use with other models)
- 64-bit Windows 10 or 11
- Microsoft Edge or Google Chrome

## Download and use

1. Open [**Releases**](https://github.com/evaaa-aa/studio-pro-control/releases) on this page and download the Windows zip file.
2. Extract the zip file.
3. Pair and connect the headphones in Windows Bluetooth settings.
4. Close the UGREEN app on your phone, or turn off the phone's Bluetooth.
5. Run `StudioProControl.exe`.
6. Choose your headphones and click **Connect**. Connecting only reads settings.
7. Change one setting at a time.

The program is not code-signed, so Windows may show a warning.

## Build from source

Install [Go](https://go.dev/dl/) 1.24 or newer, open a terminal in this folder and run:

```powershell
# Build the Windows program
go build -trimpath -ldflags "-H windowsgui" -o StudioProControl.exe .
```

## Credits

The Bluetooth message format is ported from [ugreen-studio-cli](https://github.com/nglmercer/ugreen-studio-cli), which builds on [ugreen-studio-controller-macos](https://github.com/sanild/ugreen-studio-controller-macos) and [ugreen-headphone-control](https://github.com/tzy3454u/ugreen-headphone-control).

This app was written with help from Claude, an AI assistant.

## License

[MIT](LICENSE). Notices for the work this project uses are in the [licenses](licenses) folder.
