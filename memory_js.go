//go:build js

package main

import "runtime/debug"

// webMemoryLimit はWeb版のGoのメモリ使用量の目安(ソフトリミット)。
// Goのガベージコレクタは通常、使用中のメモリの2倍程度まで回収を待つ。
// WebAssemblyは一度確保したメモリをブラウザに返さないので、GPUへ送る前の画像のような
// 大きな一時データが重なると、その山がそのままタブの使用メモリになってしまう。
// この値に近づいたら早めに回収させて山を抑える(超えても動作は止まらない)。
// ふだん使うのは40MBほど。音はGoのメモリには置かない(sound_js.go)。
const webMemoryLimit = 128 << 20

func init() {
	debug.SetMemoryLimit(webMemoryLimit)
}
