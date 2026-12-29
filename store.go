package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
)

// Rec 是一条公告。
type Rec struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Date   string `json:"date"`
	Biz    string `json:"biz"`
	Work   string `json:"work,omitempty"` // 工程类型，按标题判断
	Group  string `json:"group"`
	Info   string `json:"info"`
	Prov   string `json:"prov"`
	City   string `json:"city,omitempty"`
	Plat   string `json:"plat"`
	Src    string `json:"src"`
	Sector string `json:"sector"`
	Owner  string `json:"owner"`
	Read   bool   `json:"read,omitempty"`
	Star   bool   `json:"star,omitempty"`
}

// Store：内存列表 + 只追加的 JSONL 文件，每采一页立即落盘。
type Store struct {
	mu   sync.RWMutex
	path string
	m    map[string]*Rec
	l    []*Rec            // 日期从新到旧
	keys map[string][]*Rec // 标题比对，跨网站去重
	f    *os.File

	quota func() int // 还能收多少条；空表示不限
	used  func(int)
}

var errFull = errors.New("能采的条数已经用完")

func openStore(path string) (*Store, error) {
	s := &Store{path: path, m: map[string]*Rec{}}
	lines := 0
	if f, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			var r Rec
			if json.Unmarshal(sc.Bytes(), &r) == nil && r.ID != "" {
				lines++
				s.m[r.ID] = &r
			}
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	s.keys = map[string][]*Rec{}
	for _, r := range s.m {
		if r.Owner == "" { // 旧版数据没有这一项
			r.Owner = ownerOf(map[string]string{"央企招投标": "2", "国资委": "5"}[r.Src], r.Title)
		}
		fillRegion(r)
		r.Work = workOf(r.Title, r.Biz == "工程建设")
		s.l = append(s.l, r)
		s.index(r)
	}
	s.sortL()
	if lines > len(s.l)+2000 {
		if err := s.rewrite(); err != nil {
			return nil, err
		}
		return s, nil
	}
	return s, s.reopen()
}

func (s *Store) reopen() (err error) {
	s.f, err = os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	// 上次异常退出可能留下半行，补一个换行避免粘连
	if st, e := s.f.Stat(); e == nil && st.Size() > 0 {
		b := make([]byte, 1)
		if _, e := s.f.ReadAt(b, st.Size()-1); e == nil && b[0] != '\n' {
			_, err = s.f.Write([]byte("\n"))
		}
	}
	return err
}

func (s *Store) sortL() {
	sort.SliceStable(s.l, func(i, j int) bool {
		if s.l[i].Date != s.l[j].Date {
			return s.l[i].Date > s.l[j].Date
		}
		return s.l[i].ID < s.l[j].ID
	})
}

func (s *Store) rewrite() error {
	if s.f != nil {
		s.f.Close()
		s.f = nil
	}
	tmp := s.path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	e := json.NewEncoder(w)
	for _, r := range s.l {
		if err = e.Encode(r); err != nil {
			break
		}
	}
	if err == nil {
		err = w.Flush()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, s.path)
	}
	if e := s.reopen(); err == nil {
		err = e
	}
	return err
}

func (s *Store) write(rs ...*Rec) error {
	var b strings.Builder
	for _, r := range rs {
		j, _ := json.Marshal(r)
		b.Write(j)
		b.WriteByte('\n')
	}
	_, err := s.f.WriteString(b.String())
	return err
}

func (s *Store) index(r *Rec) {
	if k := titleKey(r.Title); k != "" {
		s.keys[k] = append(s.keys[k], r)
	}
}

// dup 判断别的网站是否已有同一条：标题相同、信息类型相同、日期相差不超过 10 天。
func (s *Store) dup(r *Rec) bool {
	for _, o := range s.keys[titleKey(r.Title)] {
		if d := daysBetween(o.Date, r.Date); o.Src != r.Src && o.Group == r.Group && d <= 10 && d >= -10 {
			return true
		}
	}
	return false
}

// Add 去重写入，返回新增条数。
func (s *Store) Add(rs []Rec) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var add []*Rec
	left := forever
	if s.quota != nil {
		left = s.quota()
	}
	for i := range rs {
		r := rs[i]
		if r.ID == "" || s.m[r.ID] != nil || s.dup(&r) {
			continue
		}
		if len(add) >= left {
			break
		}
		fillRegion(&r)
		r.Work = workOf(r.Title, r.Biz == "工程建设")
		s.m[r.ID] = &r
		add = append(add, &r)
	}
	if len(add) == 0 {
		if left == 0 {
			return 0, errFull
		}
		return 0, nil
	}
	if err := s.write(add...); err != nil {
		for _, r := range add {
			delete(s.m, r.ID)
		}
		return 0, err
	}
	s.l = append(s.l, add...)
	for _, r := range add {
		s.index(r)
	}
	s.sortL()
	if s.used != nil {
		s.used(len(add))
	}
	if len(add) >= left {
		return len(add), errFull
	}
	return len(add), nil
}

func (s *Store) Get(id string) (Rec, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r := s.m[id]; r != nil {
		return *r, true
	}
	return Rec{}, false
}

func (s *Store) Flag(id string, read, star *bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.m[id]
	if r == nil {
		return nil
	}
	old := *r
	if read != nil {
		r.Read = *read
	}
	if star != nil {
		r.Star = *star
	}
	if *r == old {
		return nil
	}
	return s.write(r)
}

// Clear 清空，保留收藏。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keep []*Rec
	for _, r := range s.l {
		if r.Star {
			keep = append(keep, r)
		} else {
			delete(s.m, r.ID)
		}
	}
	s.l, s.keys = keep, map[string][]*Rec{}
	for _, r := range keep {
		s.index(r)
	}
	return s.rewrite()
}

func (s *Store) Len() int { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.l) }

type Filter struct {
	Owner  []string `json:"owner"`
	Biz    []string `json:"biz"`
	Group  []string `json:"group"`
	Sector []string `json:"sector"`
	Prov   []string `json:"prov"`
	City   []string `json:"city"` // “省/市”，和 Prov 是“或”的关系
	Q      string   `json:"q"`
	Star   bool     `json:"star"`
	Unread bool     `json:"unread"`
	From   string   `json:"from"`
	To     string   `json:"to"`
	Offset int      `json:"offset"`
	Limit  int      `json:"limit"`
}

type ListResult struct {
	Total  int                       `json:"total"`
	Items  []Rec                     `json:"items"`
	Facets map[string]map[string]int `json:"facets"`
	Days   map[string]int            `json:"days"`
}

func set(a []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	return m
}

func (s *Store) List(f Filter) ListResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := [5]string{"biz", "group", "sector", "prov", "owner"}
	sel := [5]map[string]bool{set(f.Biz), set(f.Group), set(f.Sector), set(f.Prov), set(f.Owner)}
	res := ListResult{Items: []Rec{}, Facets: map[string]map[string]int{}, Days: map[string]int{}}
	for _, n := range names {
		res.Facets[n] = map[string]int{}
	}
	res.Facets["city"] = map[string]int{}
	city := set(f.City)
	words := strings.Fields(strings.ToLower(f.Q))
next:
	for _, r := range s.l {
		if f.Star && !r.Star || f.Unread && r.Read || f.From != "" && r.Date < f.From || f.To != "" && r.Date > f.To {
			continue
		}
		if len(words) > 0 {
			t := strings.ToLower(r.Title + " " + r.Plat)
			for _, w := range words {
				if !strings.Contains(t, w) {
					continue next
				}
			}
		}
		b1, b2 := r.cats()
		v := [5]string{b1, r.Group, r.Sector, r.Prov, r.Owner}
		miss, at := 0, 0
		for i := range v {
			bad := len(sel[i]) > 0 && !sel[i][v[i]]
			if i == 0 && bad {
				bad = b2 == "" || !sel[0][b2]
			}
			if i == 3 && len(city) > 0 { // 省和市可以混着选，符合一个就行
				bad = !sel[i][v[i]] && !city[r.Prov+"/"+r.City]
			}
			if bad {
				miss++
				at = i
			}
		}
		if miss == 0 {
			for i := range v {
				res.Facets[names[i]][v[i]]++
			}
			if b2 != "" {
				res.Facets["biz"][b2]++
			}
			if r.City != "" {
				res.Facets["city"][r.Prov+"/"+r.City]++
			}
			res.Days[r.Date]++
			if res.Total >= f.Offset && (f.Limit <= 0 || len(res.Items) < f.Limit) {
				res.Items = append(res.Items, *r)
			}
			res.Total++
		} else if miss == 1 {
			res.Facets[names[at]][v[at]]++
			if at == 0 && b2 != "" {
				res.Facets["biz"][b2]++
			}
			if at == 3 && r.City != "" {
				res.Facets["city"][r.Prov+"/"+r.City]++
			}
		}
	}
	return res
}
