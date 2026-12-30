package main

import (
	"image"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// imageCache は読み込んだ画像を、ファイルの場所(path)で引けるように置いておく所。
// タイルセット・立ち絵・背景・敵のように、必要になったものだけを読む画像に使う
// (いつも使う画像は、Gameの決まったフィールドに入れる。deferredAssets)。
// メインゴルーチンからだけ使う。
type imageCache struct {
	images  map[string]*ebiten.Image
	failed  map[string]bool // 読めなかったもの。毎フレーム読み直さないため
	pending map[string]bool // 裏でデコード中のもの
	done    chan decodedImage
}

// decodedImage は裏でデコードした画像を、メインゴルーチンのpumpへ渡すためのもの。
type decodedImage struct {
	img    image.Image
	err    error
	settle func(*ebiten.Image) // 読めなければnilで呼ぶ
}

var gameImages = newImageCache()

func newImageCache() *imageCache {
	return &imageCache{
		images:  map[string]*ebiten.Image{},
		failed:  map[string]bool{},
		pending: map[string]bool{},
		done:    make(chan decodedImage, 16),
	}
}

// get は読み込み済みの画像を返す。まだ無ければnil。
func (c *imageCache) get(path string) *ebiten.Image { return c.images[path] }

// put は画像を置く。もうあれば、使っている所があるので入れ替えない。
func (c *imageCache) put(path string, img image.Image) {
	if c.images[path] == nil {
		c.images[path] = ebiten.NewImageFromImage(img)
	}
}

// load は画像を返す。まだ無ければ、その場で読む(前に読めなかったものも読み直す)。
func (c *imageCache) load(path string) (*ebiten.Image, error) {
	if c.images[path] == nil {
		img, err := decodeAssetImage(path)
		if err != nil {
			c.failed[path] = true
			return nil, err
		}
		c.put(path, img)
	}
	return c.images[path], nil
}

// prepare は、pathsのうちまだの画像を優先度prioで裏で読み始め、全部終わって(成功・
// 失敗どちらでも)いるかを返す。読んでいる途中のものを、より高い優先度で頼み直すと
// 取得の順番が繰り上がる。
func (c *imageCache) prepare(prio int, paths ...string) bool {
	ready := true
	for _, p := range paths {
		ready = c.prepareOr(p, prio, nil) && ready
	}
	return ready
}

// prepareOr は画像1枚のprepare(pathが空なら何も要らない)。読めなければonFailを呼ぶ
// (もう読めないと分かっているときも)。
func (c *imageCache) prepareOr(path string, prio int, onFail func()) bool {
	if path == "" || c.images[path] != nil {
		return true
	}
	if c.failed[path] {
		if onFail != nil {
			onFail()
		}
		return true
	}
	assetStore.request(path, prio)
	if c.pending[path] {
		return false
	}
	c.pending[path] = true
	c.decode(func() (image.Image, error) { return decodeAssetImage(path) }, func(img *ebiten.Image) {
		delete(c.pending, path)
		switch {
		case img == nil:
			c.failed[path] = true
			if onFail != nil {
				onFail()
			}
		case c.images[path] == nil:
			c.images[path] = img
		}
	})
	return false
}

// show は、今すぐ描きたい画像を返す。まだ無ければ、ネイティブ版はその場で読み、
// Web版は画面を止めないように裏で読み始めて、そろうまでnilを返す。settledは、
// もう待っても変わらないか。
func (c *imageCache) show(path string) (img *ebiten.Image, settled bool) {
	if isWebBuild {
		settled = c.prepare(prioSoon, path)
	} else {
		if !c.failed[path] {
			c.load(path)
		}
		settled = true
	}
	return c.images[path], settled
}

// decode は、裏でdecodeを実行し、終わったらメインゴルーチンでsettleを呼ぶ。
func (c *imageCache) decode(decode func() (image.Image, error), settle func(*ebiten.Image)) {
	go func() {
		img, err := decode()
		c.done <- decodedImage{img: img, err: err, settle: settle}
	}()
}

// imagePumpFrameBudget は1フレームのうちpumpがGPUテクスチャ生成に使ってよい時間。
const imagePumpFrameBudget = 4 * time.Millisecond

// pump はUpdate()から毎フレーム呼ばれ、裏で読んだ画像を反映する。ebiten.Imageの
// 生成(GPUテクスチャ確保)はメインゴルーチンでしか行えないので、ここで行う。
func (c *imageCache) pump() {
	start := time.Now()
	for time.Since(start) < imagePumpFrameBudget {
		select {
		case r := <-c.done:
			if r.err != nil {
				r.settle(nil)
			} else {
				r.settle(ebiten.NewImageFromImage(r.img))
			}
		default:
			return
		}
	}
}
