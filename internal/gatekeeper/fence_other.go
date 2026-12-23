//go:build !darwin || !cgo

package gatekeeper

// fenced: there is a fence on a Mac alone.
func fenced(int) bool { return false }
