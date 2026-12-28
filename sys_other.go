//go:build !windows

package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

func init() {
	if n, _ := strconv.Atoi(os.Getenv("BX_DAYS")); n > 0 {
		nowFn = func() time.Time { return time.Now().AddDate(0, 0, n) }
	}
	if v := os.Getenv("BX_BASE"); v != "" {
		baseURL = v
	}
}
func listenAddr() string                         { return os.Getenv("BX_ADDR") }
func firstInstance() bool                        { return true }
func dataDir() string                            { return os.Getenv("BX_DIR") }
func downloads() string                          { return os.TempDir() }
func openURL(u string) error                     { fmt.Println("OPEN", u); return nil }
func reveal(string)                              {}
func fatal(s string)                             { fmt.Println(s); os.Exit(1) }
func sysProxy(r *http.Request) (*url.URL, error) { return nil, nil }
func runWindow(u, dir string)                    { fmt.Println(u); select {} }

func machineID() string              { return "test" }
func trialFiles(dir string) []string { return []string{dir + "/state.dat", dir + "/b/state.dat"} }
