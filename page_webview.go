//go:build windows && !win7

package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jchv/go-webview2"
)

//go:embed ui/page.js
var pageJS string

func pageClosed(int) {}

// openPage 另起一个本程序的进程显示官网，和主窗口互不影响。
func openPage(p pageOpen) (<-chan struct{}, func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	b, _ := json.Marshal(p)
	cmd := exec.Command(exe, "--browse")
	cmd.Env = append(os.Environ(), "ZBCJ_PAGE="+string(b))
	if err := cmd.Start(); err != nil {
		return nil, nil, errors.New("网页窗口打不开：" + err.Error())
	}
	ch := make(chan struct{})
	go func() { cmd.Wait(); close(ch) }()
	return ch, func() { cmd.Process.Kill() }, nil
}

func browse() {
	var p pageOpen
	if json.Unmarshal([]byte(os.Getenv("ZBCJ_PAGE")), &p) != nil || p.URL == "" {
		return
	}
	os.Unsetenv("ZBCJ_PAGE")
	log.SetOutput(logBox{filepath.Join(p.Dir, "error.log")})
	ww, wh := windowSize()
	w := webview2.NewWithOptions(webview2.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(p.Dir, "webview-page"),
		WindowOptions: webview2.WindowOptions{Title: p.Name + " - 请在网页上操作", Width: ww * 9 / 10, Height: wh * 9 / 10, IconId: 1, Center: true}})
	if w == nil {
		fatal("网页窗口打不开，请安装或更新 Microsoft Edge WebView2 运行时。")
	}
	defer w.Destroy()
	hc := &http.Client{Timeout: 30 * time.Second}
	w.Bind("__zbGrab", func(at, h string) string {
		b, _ := json.Marshal(map[string]string{"id": p.Site, "url": at, "html": h})
		q, _ := http.NewRequest("POST", p.API+"/api/grab", bytes.NewReader(b))
		q.Header.Set("X-Token", p.Token)
		r, err := hc.Do(q)
		if err != nil {
			return `{"error":"软件主窗口已经关闭"}`
		}
		defer r.Body.Close()
		out, _ := io.ReadAll(r.Body)
		return string(out)
	})
	w.Bind("__zbDone", func() { w.Terminate() })
	n, _ := json.Marshal(p.Name)
	w.Init(strings.Replace(pageJS, "__NAME__", string(n), 1))
	w.Navigate(p.URL)
	w.Run()
}
