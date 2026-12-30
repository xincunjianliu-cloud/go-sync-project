package main

import (
	"fmt"
	"image"
	_ "image/png"
)

// loadAssetBytesCached はpathのバイト列を返す。取得はassetStore経由で行い、
// まだ届いていなければ最優先に繰り上げて待つ。先読み済み(prefetch/request)
// なら手元のバイト列をそのまま返す。
func loadAssetBytesCached(path string) ([]byte, error) {
	return assetStore.get(path)
}

// prefetchAssetBytes はpathsをまとめて最優先で取得し、全部届くまで待つ。
// Web版は1件ずつ順番に取得するとネットワーク往復がファイル数だけ積み重なる
// ため、同時に走らせて待ち時間を重ね合わせる。実際のデコード・エラー処理は
// 呼び出し元に任せる。
func prefetchAssetBytes(paths []string) {
	for _, p := range paths {
		assetStore.request(p, prioUrgent)
	}
	assetStore.wait(paths)
}

// decodeAssetImage は画像を取得してデコードする。ebiten.Imageはメインゴルーチンで
// しか作れないので、裏で動かせるようにデコードまでで止める。元のPNGのバイト列は、
// もう使わないので手放す。
func decodeAssetImage(path string) (image.Image, error) {
	data, err := loadAssetBytesCached(path)
	if err != nil {
		return nil, err
	}
	img, err := decodeImageData(data)
	assetStore.release(path)
	if err != nil {
		return nil, fmt.Errorf("画像デコード失敗 %s: %w", path, err)
	}
	return img, nil
}

// decodeRuntimeImage は、ゲームが保存した画像(セーブ枠の画像)のdecodeAssetImage。
func decodeRuntimeImage(path string) (image.Image, error) {
	data, err := readRuntimeFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodeImageData(data)
	if err != nil {
		return nil, fmt.Errorf("画像デコード失敗 %s: %w", path, err)
	}
	return img, nil
}
