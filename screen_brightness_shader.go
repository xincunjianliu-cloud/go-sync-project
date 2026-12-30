package main

import "github.com/hajimehoshi/ebiten/v2"

var screenBrightnessShader = mustShader(`
package main

var Exponent float

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	c := imageSrc0UnsafeAt(srcPos)
	return vec4(pow(c.r, Exponent), pow(c.g, Exponent), pow(c.b, Exponent), c.a) * color
}
`)

func drawWithScreenBrightness(dst, src *ebiten.Image, exponent float64) {
	op := &ebiten.DrawRectShaderOptions{}
	op.Images[0] = src
	op.Uniforms = map[string]any{"Exponent": float32(exponent)}
	dst.DrawRectShader(gameWidth, gameHeight, screenBrightnessShader, op)
}
