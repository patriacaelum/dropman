//go:build !windows

package main

func maximizeNative(any) bool {
	return false
}
