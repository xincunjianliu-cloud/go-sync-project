package main

import "github.com/hajimehoshi/ebiten/v2"

var screenBrightnessShaderSrc = []byte(`
package main

var Exponent float

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	c := imageSrc0UnsafeAt(srcPos)
	return vec4(pow(c.r, Exponent), pow(c.g, Exponent), pow(c.b, Exponent), c.a) * color
}
`)

var screenBrightnessShader *ebiten.Shader

func init() {
	s, err := ebiten.NewShader(screenBrightnessShaderSrc)
	if err != nil {
		panic(err)
	}
	screenBrightnessShader = s
}

func drawWithScreenBrightness(dst, src *ebiten.Image, exponent float64) {
	op := &ebiten.DrawRectShaderOptions{}
	op.Images[0] = src
	op.Uniforms = map[string]any{"Exponent": float32(exponent)}
	dst.DrawRectShader(gameWidth, gameHeight, screenBrightnessShader, op)
}
