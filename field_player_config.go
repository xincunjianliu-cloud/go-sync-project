package main

import (
	"encoding/json"
	"fmt"
	"image"
)

type FieldDirectionConfig struct {
	IdleRow int `json:"idleRow"`
	WalkRow int `json:"walkRow"`
	DashRow int `json:"dashRow"`
	Frames  int `json:"frames"`
}

type FieldDrawConfig struct {
	FootOffsetX float64 `json:"footOffsetX"`
	FootOffsetY float64 `json:"footOffsetY"`
}

type FieldHorizontalCollisionOverride struct {
	OffsetX float64 `json:"offsetX"`
}

type FieldCollisionConfig struct {
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	OffsetX float64 `json:"offsetX"`
	OffsetY float64 `json:"offsetY"`

	Left  FieldHorizontalCollisionOverride `json:"left"`
	Right FieldHorizontalCollisionOverride `json:"right"`
}

type FieldCameraConfig struct {
	OffsetX float64 `json:"offsetX"`
	OffsetY float64 `json:"offsetY"`
}

// FieldPlayerConfig の FrameWidth/Height は画像の1コマの大きさ(等倍)。それ以外の
// 長さ(足もとのずれ・当たり判定・速さなど)は画面の大きさで書く。
type FieldPlayerConfig struct {
	FrameWidth  int `json:"frameWidth"`
	FrameHeight int `json:"frameHeight"`

	Directions [4]FieldDirectionConfig `json:"directions"`

	Draw      FieldDrawConfig      `json:"draw"`
	Collision FieldCollisionConfig `json:"collision"`
	Camera    FieldCameraConfig    `json:"camera"`

	AnimFramesPerStep   int     `json:"animFramesPerStep"`
	MoveSpeed           float64 `json:"moveSpeed"`
	DashSpeedMultiplier float64 `json:"dashSpeedMultiplier"`
}

const fieldPlayerConfigPath = "assets/field_player.json"

// fieldPlayerConfig は loadFieldPlayerConfig が最初に読んだもの。
var fieldPlayerConfig *FieldPlayerConfig

func loadFieldPlayerConfig() (FieldPlayerConfig, error) {
	if fieldPlayerConfig != nil {
		return *fieldPlayerConfig, nil
	}
	data, err := loadAssetBytesCached(fieldPlayerConfigPath)
	if err != nil {
		return FieldPlayerConfig{}, err
	}
	var cfg FieldPlayerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", fieldPlayerConfigPath, err)
	}
	fieldPlayerConfig = &cfg
	return cfg, nil
}

func (cfg FieldPlayerConfig) CollisionRectForDirAt(dir int, px, py float64) (left, top, right, bottom float64) {
	offsetX := cfg.Collision.OffsetX
	switch dir {
	case 1:
		offsetX = cfg.Collision.Left.OffsetX
	case 2:
		offsetX = cfg.Collision.Right.OffsetX
	}
	cx := px + offsetX
	cy := py + cfg.Collision.OffsetY
	return cx, cy, cx + cfg.Collision.Width, cy + cfg.Collision.Height
}

// DrawSize は主人公を画面に描く大きさ。
func (cfg FieldPlayerConfig) DrawSize() (w, h float64) {
	return float64(cfg.FrameWidth * pixelArtScale), float64(cfg.FrameHeight * pixelArtScale)
}

func (cfg FieldPlayerConfig) DrawTopLeftAt(px, py float64) (x, y float64) {
	fw, fh := cfg.DrawSize()
	footX := px + cfg.Draw.FootOffsetX
	footY := py + cfg.Draw.FootOffsetY
	return footX - fw/2, footY - fh
}

func (cfg FieldPlayerConfig) CameraAnchorAt(px, py float64) (x, y float64) {
	return px + cfg.Camera.OffsetX, py + cfg.Camera.OffsetY
}

// SourceRect は歩き画像の、今描くコマの範囲。animCountは歩き続けているフレーム数で、
// 0なら立ち止まっている。
func (cfg FieldPlayerConfig) SourceRect(dir, animCount int, dashing bool) image.Rectangle {
	d := cfg.Directions[dir]
	row, frame := d.IdleRow, 0
	if animCount > 0 {
		row = d.WalkRow
		if dashing {
			row = d.DashRow
		}
		frame = animCount / cfg.AnimFramesPerStep % d.Frames
	}
	w, h := cfg.FrameWidth, cfg.FrameHeight
	return image.Rect(frame*w, row*h, (frame+1)*w, (row+1)*h)
}
