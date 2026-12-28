//go:build !windows && !win7

package main

import "fmt"

func firstInstance() bool     { return true }
func runWindow(u, dir string) { fmt.Println(u); select {} }
