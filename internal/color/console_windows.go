package color

import (
	"os"
	"syscall"
	"unsafe"
)

func init() {
	if os.Stdout == nil {
		return
	}

	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode := kernel32.NewProc("GetConsoleMode")
	setConsoleMode := kernel32.NewProc("SetConsoleMode")
	handle := syscall.Handle(os.Stdout.Fd())

	var mode uint32
	if result, _, _ := getConsoleMode.Call(uintptr(handle), uintptr(unsafe.Pointer(&mode))); result == 0 {
		return
	}
	mode |= 0x0001 | 0x0004 // ENABLE_PROCESSED_OUTPUT | ENABLE_VIRTUAL_TERMINAL_PROCESSING
	_, _, _ = setConsoleMode.Call(uintptr(handle), uintptr(mode))
}
