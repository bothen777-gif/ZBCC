//go:build win7

package main

import (
	"fmt"
	"io"
	"os"
)

// Win7 版的窗口由外壳（win7/main.js）显示，这里只提供数据。外壳退出时标准输入会关闭，随之退出。
func firstInstance() bool { return true }
func runWindow(u, dir string) {
	fmt.Println(u)
	io.Copy(io.Discard, os.Stdin)
}
