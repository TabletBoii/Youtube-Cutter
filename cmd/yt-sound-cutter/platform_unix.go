//go:build !windows

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func setConsoleTitle(string) {}

func holdAppMutex() {}

func showFatal(message string) {
	const title = "Нарезка звуков"
	switch runtime.GOOS {
	case "darwin":
		text := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(message)
		exec.Command("osascript", "-e",
			`display dialog "`+text+`" with title "`+title+`" buttons {"OK"} default button "OK" with icon stop`).Run()
	case "linux":
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return
		}
		for _, args := range [][]string{
			{"zenity", "--error", "--title", title, "--no-markup", "--text", message},
			{"kdialog", "--title", title, "--error", message},
			{"notify-send", "--urgency=critical", title, message},
		} {
			if _, err := exec.LookPath(args[0]); err == nil {
				exec.Command(args[0], args[1:]...).Run()
				return
			}
		}
	}
}

func openBrowser(url string) {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func useFallbackDNS() {
	servers := []string{"8.8.8.8:53", "1.1.1.1:53", "77.88.8.8:53"}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			var err error
			for _, s := range servers {
				var c net.Conn
				if c, err = d.DialContext(ctx, network, s); err == nil {
					return c, nil
				}
			}
			return nil, err
		},
	}
}
