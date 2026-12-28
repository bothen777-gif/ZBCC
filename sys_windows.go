package main

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

func listenAddr() string { return "127.0.0.1:0" }

func dataDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "ZhaobiaoCaiji")
}

func downloads() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		return p
	}
	h, _ := os.UserHomeDir()
	return h
}

func firstInstance() bool {
	n, _ := windows.UTF16PtrFromString("ZhaobiaoCaiji.SingleInstance")
	_, err := windows.CreateMutex(nil, false, n)
	if err != windows.ERROR_ALREADY_EXISTS {
		return true
	}
	t, _ := windows.UTF16PtrFromString(appName)
	if h, _, _ := user32.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(t))); h != 0 {
		user32.NewProc("ShowWindow").Call(h, 9)
		user32.NewProc("SetForegroundWindow").Call(h)
	}
	return false
}

func openURL(u string) error {
	v, _ := windows.UTF16PtrFromString("open")
	p, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, v, p, nil, nil, windows.SW_SHOWNORMAL)
}

func reveal(p string) {
	c := exec.Command("explorer.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
	c.Start()
}

func fatal(s string) {
	t, _ := windows.UTF16PtrFromString(s)
	c, _ := windows.UTF16PtrFromString(appName)
	windows.MessageBox(0, t, c, windows.MB_ICONERROR)
	os.Exit(1)
}

// sysProxy 跟随 Windows 系统代理设置。
func sysProxy(r *http.Request) (*url.URL, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return nil, nil
	}
	defer k.Close()
	if on, _, err := k.GetIntegerValue("ProxyEnable"); err != nil || on == 0 {
		return nil, nil
	}
	s, _, _ := k.GetStringValue("ProxyServer")
	by, _, _ := k.GetStringValue("ProxyOverride")
	host := r.URL.Hostname()
	for _, p := range strings.Split(by, ";") {
		if p = strings.TrimSpace(p); p != "" {
			if m, _ := filepath.Match(strings.ToLower(p), strings.ToLower(host)); m {
				return nil, nil
			}
		}
	}
	if strings.Contains(s, "=") {
		m := map[string]string{}
		for _, x := range strings.Split(s, ";") {
			if a, b, ok := strings.Cut(x, "="); ok {
				m[strings.TrimSpace(a)] = strings.TrimSpace(b)
			}
		}
		s = m[r.URL.Scheme]
	}
	if s == "" {
		return nil, nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, nil
	}
	return u, nil
}

// windowSize 按系统缩放放大，并保证不超出屏幕。
func windowSize() (uint, uint) {
	dpi := uintptr(96)
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		dpi, _, _ = p.Call()
	}
	gm := user32.NewProc("GetSystemMetrics")
	sw, _, _ := gm.Call(0)
	sh, _, _ := gm.Call(1)
	return uint(min(1360*dpi/96, sw*95/100)), uint(min(860*dpi/96, sh*90/100))
}

// logBox 把窗口组件的致命错误写入日志并提示，避免程序无声退出。
type logBox struct{ path string }

func (l logBox) Write(b []byte) (int, error) {
	if f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		f.Write(b)
		f.Close()
	}
	if strings.Contains(string(b), "failed") {
		t, _ := windows.UTF16PtrFromString("窗口组件启动失败，请安装或更新 Microsoft Edge WebView2 运行时。\n\n" + string(b))
		c, _ := windows.UTF16PtrFromString(appName)
		windows.MessageBox(0, t, c, windows.MB_ICONERROR)
	}
	return len(b), nil
}

func runWindow(u, dir string) {
	log.SetOutput(logBox{filepath.Join(dir, "error.log")})
	ww, wh := windowSize()
	var w webview2.WebView
	if v, err := webviewloader.GetInstalledVersion(); err == nil && v != "" {
		w = webview2.NewWithOptions(webview2.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(dir, "webview"),
			WindowOptions: webview2.WindowOptions{Title: appName, Width: ww, Height: wh, IconId: 1, Center: true}})
	}
	if w != nil {
		defer w.Destroy()
		w.SetSize(960, 600, webview2.HintMin)
		w.Navigate(u)
		w.Run()
		return
	}
	// 没有 WebView2 时改用浏览器显示；页面关闭几分钟后自动退出
	if err := openURL(u); err != nil {
		fatal("缺少 Microsoft Edge WebView2 运行时，请安装后重试。")
	}
	lastPoll.Store(time.Now().Unix())
	for time.Now().Unix()-lastPoll.Load() < 180 {
		time.Sleep(5 * time.Second)
	}
}

// machineID 用 Windows 安装时生成的编号；重装系统会变，换用户、升级软件不变。
func machineID() string {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("MachineGuid"); err == nil && v != "" {
			return strings.ToLower(v)
		}
	}
	h, _ := os.Hostname()
	return h + "|" + os.Getenv("PROCESSOR_IDENTIFIER")
}

func trialFiles(dir string) []string {
	f := []string{filepath.Join(dir, "state.dat")}
	if d, err := os.UserConfigDir(); err == nil {
		f = append(f, filepath.Join(d, "ZhaobiaoCaiji", "state.dat"))
	}
	return f
}
