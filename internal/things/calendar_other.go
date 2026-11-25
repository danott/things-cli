//go:build !darwin

package things

import "time"

// FirstWeekday is Monday off macOS, where there is no user calendar to ask.
func FirstWeekday() time.Weekday { return time.Monday }
