//go:build !release

package main

import _ "embed"

// debugModeEnabled はチートキー(Shift+E など)を使えるようにするか。
// 配信用ファイルを作る道具(tools/release)は -tags release を付けてビルド
// するので、遊ぶ人に渡すものでは自動で切れる(debug_mode_off.go)。
const debugModeEnabled = true

// scenarioSheetConfig は、シナリオのお試しモードが読むシートの場所。シートには、まだ公開
// していない話もあるので、遊ぶ人に渡すものには入れない(お試しモードも開かなくなる)。
//
//go:embed tools/dialoguegen/config.json
var scenarioSheetConfig []byte
