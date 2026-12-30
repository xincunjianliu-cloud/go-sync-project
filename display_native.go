//go:build !js

package main

const isWebBuild = false

func fullscreenSupported() bool {
	return true
}

func runningAsInstalledApp() bool {
	return false
}
