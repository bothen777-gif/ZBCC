//go:build win7 || !windows

package main

import (
	"encoding/json"
	"fmt"
	"sync"
)

// Win7 版由外壳（win7/main.js）弹出网页：这里在标准输出写一行请求，外壳关窗后调用 pageclosed。
var shell struct {
	sync.Mutex
	n  int
	ch chan struct{}
}

func openPage(p pageOpen) (<-chan struct{}, func(), error) {
	shell.Lock()
	defer shell.Unlock()
	shell.n++
	n := shell.n
	shell.ch = make(chan struct{})
	b, _ := json.Marshal(map[string]any{"n": n, "id": p.Site, "name": p.Name, "url": p.URL, "cfg": p.cfg()})
	fmt.Println("OPENPAGE " + string(b))
	return shell.ch, func() { fmt.Printf("CLOSEPAGE %d\n", n) }, nil
}

func pageClosed(n int) {
	shell.Lock()
	defer shell.Unlock()
	if n == shell.n && shell.ch != nil {
		close(shell.ch)
		shell.ch = nil
	}
}

func browse() {}
