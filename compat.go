//go:build !go1.21

package main

// Win7 版用 Go 1.20 编译（更高版本不支持 Win7），补上它没有的 min、max。
type ordered interface {
	~int | ~int64 | ~uint | ~uintptr | ~string
}

func min[T ordered](a, b T) T {
	if a < b {
		return a
	}
	return b
}

func max[T ordered](a, b T) T {
	if a > b {
		return a
	}
	return b
}
