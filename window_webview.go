//go:build windows && !win7

package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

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
