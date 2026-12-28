package main

import (
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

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
