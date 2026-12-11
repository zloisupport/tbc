package single

import (
	"golang.org/x/sys/windows"
)

var allowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

func acquire(key string) (bool, <-chan struct{}) {
	mutexName, _ := windows.UTF16PtrFromString(`Local\` + key)
	eventName, _ := windows.UTF16PtrFromString(`Local\` + key + "-show")

	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if err == windows.ERROR_ALREADY_EXISTS {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		if ev, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, eventName); err == nil {
			// Let the first copy bring its window to the front.
			allowSetForegroundWindow.Call(uintptr(^uint32(0)))
			windows.SetEvent(ev)
			windows.CloseHandle(ev)
		}
		return false, nil
	}
	if err != nil {
		return true, nil // no lock possible: just run
	}
	// The mutex handle stays open until the process exits.
	event, err := windows.CreateEvent(nil, 0, 0, eventName)
	if err != nil {
		return true, nil
	}
	show := make(chan struct{}, 1)
	go func() {
		for {
			if r, _ := windows.WaitForSingleObject(event, windows.INFINITE); r != windows.WAIT_OBJECT_0 {
				return
			}
			select {
			case show <- struct{}{}:
			default:
			}
		}
	}()
	return true, show
}
