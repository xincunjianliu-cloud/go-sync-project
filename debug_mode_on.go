//go:build !release

package main

// debugModeEnabled はチートキー(Shift+E など)を使えるようにするか。
// 配信用ファイルを作る道具(tools/release)は -tags release を付けてビルド
// するので、遊ぶ人に渡すものでは自動で切れる(debug_mode_off.go)。
const debugModeEnabled = true
