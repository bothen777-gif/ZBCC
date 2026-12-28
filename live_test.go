//go:build !windows

package main

import (
	"errors"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// 抽一些真官网试采，看自动找栏目的效果。平时不跑：LIVE=150 go test -run TestLive -v
func TestLive(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("LIVE"))
	if n == 0 {
		t.Skip()
	}
	dir := t.TempDir()
	st, _ := openStore(dir + "/r")
	c := newCrawler(st, dir)
	var ps []Site
	for _, s := range c.all {
		if s.Kind == "auto" {
			ps = append(ps, s)
		}
	}
	rand.New(rand.NewSource(7)).Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
	p := Params{From: addDays(today(), -60), To: today(), Delay: 2, Groups: []string{"T", "C", "R", "I", "K"}}
	ch, stop := make(chan Site), make(chan struct{})
	var mu sync.Mutex
	var wg sync.WaitGroup
	cnt := map[string]int{}
	t0 := time.Now()
	for i := 0; i < 15; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range ch {
				b := time.Now()
				seen, _, err := c.runSite(stop, s, p)
				mu.Lock()
				var se *statusErr
				r := "没有栏目"
				c.mu.Lock()
				cols := c.cols[s.ID].URLs
				c.mu.Unlock()
				if seen > 0 {
					r = "采到"
				} else if errors.As(err, &se) {
					r = "HTTP" + strconv.Itoa(se.code)
				} else if err != nil {
					r = "打不开"
				} else if len(cols) > 0 {
					r = "有栏目，近两月无招标"
				}
				if r == "没有栏目" {
					if h, e := c.fetchPage(s.URL); e == nil {
						a, b, m := h.links()
						r += " 首页" + strconv.Itoa(len(h.raw)) + "字 " + strconv.Itoa(len(a)) + "/" + strconv.Itoa(len(b)) + "/" + strconv.Itoa(len(m))
						if len(h.raw) < 2500 {
							r += " " + strings.Join(strings.Fields(string(h.raw)), " ")
						} else {
							r += " " + strings.Join(append(a, m...), " ")
						}
					}
				} else if r == "打不开" {
					r += err.Error()
				}
				cnt[strings.Fields(r)[0]]++
				t.Logf("%s | %d 条 | %s | %s | %v | %.0fs", r, seen, s.Name, s.URL, cols, time.Since(b).Seconds())
				mu.Unlock()
			}
		}()
	}
	for _, s := range ps[:n] {
		ch <- s
	}
	close(ch)
	wg.Wait()
	t.Logf("合计 %v，用时 %.0fs", cnt, time.Since(t0).Seconds())
	for _, r := range st.List(Filter{Limit: 80}).Items {
		t.Logf("例 %s %s/%s %s %s | %s", r.Date, r.Prov, r.City, r.Group, r.Title, r.URL)
	}
}
