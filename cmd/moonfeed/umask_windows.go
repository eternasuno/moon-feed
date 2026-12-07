//go:build windows

package main

// restrictFileCreation is a no-op because Windows is development-only.
func restrictFileCreation() {}
