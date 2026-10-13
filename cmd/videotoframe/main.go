// Video To Frame — aplikasi desktop Windows.
//
// Menjalankan server lokal (127.0.0.1) lalu membuka UI di jendela aplikasi
// (Edge/Chrome mode --app). Ikon di system tray untuk membuka ulang / keluar.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/systray"

	"videotoframe/internal/core"
	"videotoframe/web"
)

//go:embed icon.ico
var iconICO []byte

var version = "dev"

func main() {
	dataDir := flag.String("data", core.DefaultDataDir(), "folder data (project disimpan di <data>/projects)")
	host := flag.String("host", "127.0.0.1", "alamat listen (0.0.0.0 supaya bisa diakses dari jaringan)")
	port := flag.Int("port", 5757, "port server")
	noBrowser := flag.Bool("no-browser", false, "jangan buka jendela saat start")
	noTray := flag.Bool("no-tray", false, "tanpa ikon tray (mode server/console)")
	flag.Parse()

	if err := core.SetDataDir(*dataDir); err != nil {
		fatal("Folder data tidak bisa dibuat:\n" + err.Error())
	}
	setupLog(filepath.Dir(core.ProjectsDir))

	ln, url, err := listen(*host, *port)
	if errors.Is(err, errAlreadyRunning) {
		if !*noBrowser {
			openWindow(url) // instance lain sudah jalan — cukup buka jendelanya
		}
		return
	}
	if err != nil {
		fatal("Server gagal dijalankan:\n" + err.Error())
	}

	srv := &http.Server{Handler: web.Handler(), ReadHeaderTimeout: 30 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
		}
	}()
	log.Printf("Video To Frame %s | data: %s | url: %s", version, core.ProjectsDir, url)
	fmt.Printf("Video To Frame %s\n  Projects : %s\n  URL      : %s\n", version, core.ProjectsDir, url)

	if !*noBrowser {
		openWindow(url)
	}

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}

	if *noTray {
		select {} // jalan terus sampai proses dihentikan (Ctrl+C)
	}
	systray.Run(func() { onTrayReady(url) }, shutdown)
}

func onTrayReady(url string) {
	systray.SetIcon(iconICO)
	systray.SetTitle("Video To Frame")
	systray.SetTooltip("Video To Frame — " + url)
	systray.SetOnTapped(func() { openWindow(url) })

	mOpen := systray.AddMenuItem("Buka Video To Frame", "Buka jendela aplikasi")
	mBrowser := systray.AddMenuItem("Buka di browser", "Buka di browser default")
	mFolder := systray.AddMenuItem("Buka folder data", core.ProjectsDir)
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Keluar", "Hentikan aplikasi")

	go func() {
		for {
			select {
			case <-mOpen.ClickedCh:
				openWindow(url)
			case <-mBrowser.ClickedCh:
				openDefault(url)
			case <-mFolder.ClickedCh:
				start("explorer.exe", core.ProjectsDir)
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

var errAlreadyRunning = errors.New("already running")

// listen memakai port tetap supaya bookmark tetap jalan. Kalau port dipakai
// instance Video To Frame lain, kembalikan errAlreadyRunning; kalau dipakai
// program lain, pakai port acak.
func listen(host string, port int) (net.Listener, string, error) {
	urlHost := host
	if host == "0.0.0.0" || host == "" {
		urlHost = "127.0.0.1"
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	url := fmt.Sprintf("http://%s:%d/", urlHost, port)
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, url, nil
	}
	if isOurApp(url) {
		return nil, url, errAlreadyRunning
	}
	ln, err = net.Listen("tcp", host+":0")
	if err != nil {
		return nil, "", err
	}
	return ln, fmt.Sprintf("http://%s:%d/", urlHost, ln.Addr().(*net.TCPAddr).Port), nil
}

func isOurApp(url string) bool {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url + "api/ping")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v struct{ App string }
	_ = json.NewDecoder(resp.Body).Decode(&v)
	return v.App == web.AppID
}

// openWindow membuka UI sebagai jendela aplikasi (tanpa address bar) memakai
// Edge — selalu ada di Windows 10/11 — atau Chrome; fallback ke browser default.
func openWindow(url string) {
	for _, p := range browserCandidates() {
		if _, err := os.Stat(p); err == nil {
			if start(p, "--app="+url) == nil {
				return
			}
		}
	}
	openDefault(url)
}

func browserCandidates() []string {
	var out []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		out = append(out, filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`))
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		out = append(out, filepath.Join(base, `Google\Chrome\Application\chrome.exe`))
	}
	return out
}

func openDefault(url string) {
	_ = start("rundll32.exe", "url.dll,FileProtocolHandler", url)
}

func start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func setupLog(dir string) {
	f, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

func fatal(msg string) {
	log.Print(msg)
	messageBox("Video To Frame", msg)
	os.Exit(1)
}

func messageBox(title, text string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
