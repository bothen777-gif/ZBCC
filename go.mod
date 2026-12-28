module biaoxun

go 1.26.0

require (
	github.com/jchv/go-webview2 v0.0.0
	golang.org/x/net v0.0.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace (
	github.com/jchv/go-webview2 => ../vend/go-webview2
	github.com/jchv/go-winloader => ../vend/go-winloader
	golang.org/x/net => ../vend/net
	golang.org/x/sys => ../vend/sys
	golang.org/x/text => ../vend/text
)
