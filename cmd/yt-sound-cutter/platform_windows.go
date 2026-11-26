package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procSetConsoleTitleW    = kernel32.NewProc("SetConsoleTitleW")
	procGetConsoleProcesses = kernel32.NewProc("GetConsoleProcessList")
)

var appMutex windows.Handle

func holdAppMutex() {
	if name, err := windows.UTF16PtrFromString("YTSoundCutter"); err == nil {
		appMutex, _ = windows.CreateMutex(nil, false, name)
	}
}

func setConsoleTitle(title string) {
	if p, err := windows.UTF16PtrFromString(title); err == nil {
		procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(p)))
	}
}

func ownConsole() bool {
	var pids [4]uint32
	n, _, _ := procGetConsoleProcesses.Call(uintptr(unsafe.Pointer(&pids[0])), 4)
	return n == 1
}

func showFatal(message string) {
	if ownConsole() {
		fmt.Println()
		fmt.Println("Нажмите Enter, чтобы закрыть окно.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

func openBrowser(url string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func useFallbackDNS() {}
