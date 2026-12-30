package main

import "github.com/hajimehoshi/ebiten/v2"

// mustShader はシェーダーを作る。書きまちがいがあれば、起動したときに止まる。
func mustShader(src string) *ebiten.Shader {
	s, err := ebiten.NewShader([]byte(src))
	if err != nil {
		panic(err)
	}
	return s
}

var hitFlashShader = mustShader(`
package main

var Intensity float

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	c := imageSrc0UnsafeAt(srcPos)
	white := vec4(c.a, c.a, c.a, c.a)
	return mix(c, white, Intensity) * color
}
`)

// drawWithHitFlash は、srcをintensity(0〜1)の強さで白く光らせて描く。
func drawWithHitFlash(dst, src *ebiten.Image, g ebiten.GeoM, intensity float64) {
	if intensity <= 0 {
		dst.DrawImage(src, &ebiten.DrawImageOptions{GeoM: g})
		return
	}
	op := &ebiten.DrawRectShaderOptions{GeoM: g}
	op.Images[0] = src
	op.Uniforms = map[string]any{"Intensity": float32(min(intensity, 1))}
	dst.DrawRectShader(src.Bounds().Dx(), src.Bounds().Dy(), hitFlashShader, op)
}
