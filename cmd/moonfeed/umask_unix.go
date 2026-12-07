//go:build unix

package main

import "syscall"

func restrictFileCreation() {
	syscall.Umask(0o077)
}
