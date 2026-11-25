//go:build darwin

package things

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>

static int thingsFirstWeekday(void) {
	CFCalendarRef cal = CFCalendarCopyCurrent();
	CFIndex day = CFCalendarGetFirstWeekday(cal);
	CFRelease(cal);
	return (int)day;
}
*/
import "C"

import "time"

// FirstWeekday is the day the user's calendar starts the week on: the
// AppleFirstWeekday setting when set, otherwise the locale's default.
func FirstWeekday() time.Weekday {
	// CoreFoundation numbers weekdays from 1 (Sunday).
	return time.Weekday(int(C.thingsFirstWeekday()) - 1)
}
