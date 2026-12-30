//go:build js

package main

import (
	"errors"
	"fmt"
	"syscall/js"
	"time"
)

// web版はwasm本体にassetsを埋め込まず、index.htmlと同じ場所に置いた
// assetsフォルダをブラウザのfetchで都度取得する。こうすることで
// wasm本体のサイズが縮み、コードだけの変更時にassetsがブラウザキャッシュ
// から再利用され、再ダウンロードされなくなる。
// net/httpパッケージ経由だとcrypto/tls等の未使用コードまで含まれて
// バイナリが太るため、syscall/jsで直接fetch()を呼ぶ。

// assetManifest はデプロイ時にindex.htmlへ書き込まれる、素材の相対パス →
// 中身のハッシュの一覧(tools/genswmanifest)。ローカルの確認用サーバーでは
// 書き込まれておらず、オブジェクトにならない。
var assetManifest = js.Global().Get("assetManifest")

// assetURL はpathを取得するときのURLを返す。一覧があれば中身のハッシュを
// 付ける(path?v=ハッシュ)。Service Worker(web/sw.js)は、ハッシュが自分の
// 一覧と同じときだけ保存済みのものを返すので、デプロイ直後に古いService
// Workerが残っていても、古い中身の素材が新しいゲーム本体に渡ることはない。
// ブラウザのHTTPキャッシュも、中身が変わったファイルだけ取り直すようになる。
// 一覧に無いファイル(まだ描いていない表情差分シートなど)はok=false。取りに行っても
// 無いので、往復の時間を待たずに済ませる。
func assetURL(path string) (url string, ok bool) {
	if assetManifest.Type() != js.TypeObject {
		return path, true
	}
	v := assetManifest.Get(path)
	if v.Type() != js.TypeString {
		return "", false
	}
	return path + "?v=" + v.String(), true
}

// assetRetryWaits は、取得に失敗した素材をもう一度取りに行くまでの時間。
var assetRetryWaits = [...]time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// loadAssetBytes は素材を取得する。電波が少しの間切れただけで、先へ進めなく
// なったり、曲が出なくなったりするのを防ぐため、失敗したら何回かやり直す(ファイルが
// 無いなど、サーバーが断ったものはやり直さない)。
func loadAssetBytes(path string) ([]byte, error) {
	url, ok := assetURL(path)
	if !ok {
		return nil, fmt.Errorf("asset読み込み失敗 %s: 公開したファイルの一覧にありません", path)
	}
	data, err := fetchBytes(url, nil)
	for _, wait := range assetRetryWaits {
		if status := httpStatusError(0); err == nil || errors.As(err, &status) && status < 500 {
			break
		}
		time.Sleep(wait)
		data, err = fetchBytes(url, nil)
	}
	if err != nil {
		return nil, fmt.Errorf("asset読み込み失敗 %s: %w", path, err)
	}
	return data, nil
}

// httpStatusError はサーバーが返した、成功ではないステータスコード。
type httpStatusError int

func (e httpStatusError) Error() string { return fmt.Sprintf("status %d", int(e)) }

// fetchBytes はurlをブラウザのfetchで取得し、届くまで待つ。optsはfetchの
// 2番目の引数(無ければnil)。
func fetchBytes(url string, opts map[string]any) ([]byte, error) {
	done := make(chan struct{})
	var result []byte
	var fetchErr error

	onResponse := js.FuncOf(func(this js.Value, args []js.Value) any {
		resp := args[0]
		if !resp.Get("ok").Bool() {
			// 待ちの解除はonBodyで行う(ここで解除すると、続くonBodyが
			// 解放済みの関数を呼ぶことになる)。
			fetchErr = httpStatusError(resp.Get("status").Int())
			return nil
		}
		// 本文の受信が途中で失敗した場合も下のcatchに届くよう、Promiseを返す。
		return resp.Call("arrayBuffer")
	})
	defer onResponse.Release()

	onBody := js.FuncOf(func(this js.Value, args []js.Value) any {
		if fetchErr == nil {
			u8 := js.Global().Get("Uint8Array").New(args[0])
			data := make([]byte, u8.Get("length").Int())
			js.CopyBytesToGo(data, u8)
			result = data
		}
		close(done)
		return nil
	})
	defer onBody.Release()

	catch := js.FuncOf(func(this js.Value, args []js.Value) any {
		fetchErr = fmt.Errorf("%s", args[0].Call("toString").String())
		close(done)
		return nil
	})
	defer catch.Release()

	js.Global().Call("fetch", url, opts).Call("then", onResponse).Call("then", onBody).Call("catch", catch)
	<-done

	if fetchErr != nil {
		return nil, fetchErr
	}
	return result, nil
}
