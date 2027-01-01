package app

import "slices"

// IconColours are the colours this PC's phone app can have for its icon
// (Preferences.IconColour), which tells it from another PC's on a home
// screen. How each looks is remote's (icons.go).
var IconColours = []string{"blue", "red", "green", "purple", "orange", "teal", "pink", "slate"}

// validIconColour: "" is one picked from the PC's name.
func validIconColour(c string) bool { return c == "" || slices.Contains(IconColours, c) }
