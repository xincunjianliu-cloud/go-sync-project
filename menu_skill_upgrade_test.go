package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// 強化すると、揺れが収まってから「〜のレベル2が解放されました」の窓が出る。
// 窓が閉じるまで、左のコマンドなどほかの操作は受け付けない。
func TestSkillUpgradeMessage(t *testing.T) {
	g := &Game{}
	for j := range g.PlayerSkillLv[0] {
		g.PlayerSkillLv[0][j] = 1
	}
	g.PlayerSP[0] = 1000
	m := &MenuScene{game: g, menuState: menuStateSkillSub, skillLevelCursor: 2, upgradeProgress: 1}

	m.upgradeSelectedSkill()
	if want := g.CharacterSkills(0)[0].Name + "のレベル2が解放されました"; m.upgradeMsg != want {
		t.Errorf("知らせ = %q, want %q", m.upgradeMsg, want)
	}
	if !m.isModalMenuState() {
		t.Error("知らせが出る前に、ほかの操作ができる")
	}
	if m.upgradeMsgShown() {
		t.Error("揺れている間に窓が出ている")
	}
	for range 60 {
		m.updateShake(1.0 / 60)
	}
	if !m.upgradeMsgShown() {
		t.Error("揺れが収まっても窓が出ない")
	}
}

func TestSkillUpgradeMessageFitsDialog(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(dialogFontSize)
	for c := range partySize {
		for _, sk := range g.CharacterSkills(c) {
			msg := skillUpgradeMessage(sk.Name, MaxSkillLevel)
			if w := text.Advance(msg, face); w > dialogW-40 {
				t.Errorf("「%s」が窓からはみ出す(%.0f)", msg, w)
			}
		}
	}
}
