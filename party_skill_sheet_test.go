package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// partySkillSheetCSV は今のゲームの味方の技を、味方の技のシートの形で書く。
// 書き方は docs/作業の手順.md のとおり。キャラと技名は最初の行だけに書く。
func partySkillSheetCSV() []byte {
	elemName := map[Element]string{ElemFire: "火", ElemLightning: "雷", ElemIce: "氷", ElemWind: "風"}
	effectNames := map[EffectType]string{}
	pair := strings.NewReplacer("攻撃", "物攻・魔攻", "防御", "物防・魔防")
	for k, v := range sheetDebuffs {
		effectNames[v] = pair.Replace(k) + "ダウン"
	}
	for k, v := range sheetBuffs {
		effectNames[v] = pair.Replace(k) + "アップ"
	}
	header := []string{"キャラ", "技名", "Lv", "習得", "対象", "物魔", "属性", "1人の倍率", "全員の倍率", "MP", "CT", "ゲージ", "SP", "ノック",
		"効果1", "効果1の対象", "どれだけ1", "全員にはどれだけ1", "いつまで1", "効果2", "効果2の対象", "どれだけ2", "全員にはどれだけ2", "いつまで2", "効果3", "効果3の対象", "どれだけ3", "全員にはどれだけ3", "いつまで3",
		"HP+", "MP+", "物攻+", "魔攻+", "物防+", "魔防+", "素早さ+", "運+", "説明"}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write(header)
	write := func(cells map[string]string, d SkillLevelData) {
		cells["説明"] = d.Description
		num := func(key string, v float64) {
			if v != 0 {
				cells[key] = strconv.FormatFloat(v, 'f', -1, 64)
			}
		}
		side := "敵"
		if d.Ally || d.IsHeal || d.ReviveHPPercent > 0 {
			side = "味方"
		}
		cells["対象"] = map[SkillTarget]string{TargetSingle: side + "1人", TargetAll: side + "全員", TargetBoth: side + "1人か全員", TargetSelf: "自分"}[d.Target]
		cells["物魔"] = "魔"
		if d.usesPhysical() {
			cells["物魔"] = "物"
		}
		cells["属性"] = elemName[d.Element]
		num("1人の倍率", float64(d.PowerSingle)+math.Round(d.HealMultiplierSingle*100))
		num("全員の倍率", float64(d.PowerAll)+math.Round(d.HealMultiplierAll*100))
		num("MP", float64(d.MPCost))
		cells["CT"] = strconv.Itoa(int(atbMax - d.ReturnPosition))
		num("ゲージ", float64(d.GaugePoint))
		num("SP", float64(d.UpgradeSP))
		num("ノック", d.Knockback)
		b := d.StatBonus
		for i, v := range []int{b.HP, b.MP, b.PhysAtk, b.MagicAtk, b.PhysDef, b.MagicDef, b.Spd, b.Luck} {
			num([]string{"HP+", "MP+", "物攻+", "魔攻+", "物防+", "魔防+", "素早さ+", "運+"}[i], float64(v))
		}
		slot := 0
		effect := func(name string, n, all int, sec float64) {
			slot++
			s := strconv.Itoa(slot)
			cells["効果"+s] = name
			num("どれだけ"+s, float64(n))
			num("全員にはどれだけ"+s, float64(all))
			num("いつまで"+s, sec)
		}
		for _, e := range d.Effects {
			effect(effectNames[e.Type], e.Percent, e.PercentAll, e.Seconds)
			cells["効果"+strconv.Itoa(slot)+"の対象"] = effectTargetTexts[e.To]
		}
		for _, e := range []struct {
			on     bool
			name   string
			n, all int
			sec    float64
		}{
			{d.KnockbackPerTG > 0, "ゲージLvごとにノック+", int(d.KnockbackPerTG), 0, 0},
			{d.TGPowerLevel > 0, fmt.Sprintf("ゲージLv%d以上で倍率", d.TGPowerLevel), d.TGPowerSingle, d.TGPowerAll, 0},
			{d.TGMPHealLevel > 0, fmt.Sprintf("ゲージLv%d以上でMP回復", d.TGMPHealLevel), d.MPHealSingle, d.MPHealAll, 0},
			{d.Scan, "HPと弱点を調べる", 0, 0, 0},
			{d.NonLethal, "HPを必ず1残す", 0, 0, 0},
			{d.ReviveHPPercent > 0, "このHPで復活", d.ReviveHPPercent, 0, 0},
			{d.DrainPercent > 0, "与えたダメージでMP回復", d.DrainPercent, 0, float64(d.DrainMax)},
			{d.CritVsDefDown, "物防ダウン中ならクリティカル", 0, 0, 0},
			{d.CoverCount > 0, "かばう", 0, 0, float64(d.CoverCount)},
			{d.CounterSeconds > 0, "カウンター", d.CounterBonus, 0, d.CounterSeconds},
			{d.GuardHPPercent > 0, "HPがこれ以下になる攻撃を無効", d.GuardHPPercent, 0, float64(d.GuardCount)},
		} {
			if e.on {
				effect(e.name, e.n, e.all, e.sec)
			}
		}
		rec := make([]string, len(header))
		for i, h := range header {
			rec[i] = cells[h]
		}
		w.Write(rec)
	}
	for c, skills := range characterSkillSets {
		for i, sk := range skills {
			for lv, d := range sk.Levels {
				cells := map[string]string{"Lv": strconv.Itoa(lv + 1)}
				if lv == 0 {
					cells["技名"], cells["習得"] = sk.Name, strconv.Itoa(sk.UnlockLevel)
					if i == 0 {
						cells["キャラ"] = statsheet.SlotNames[c]
					}
				}
				write(cells, d)
			}
		}
	}
	write(map[string]string{"キャラ": statsheet.WaitWho, "技名": statsheet.WaitName}, waitAttack)
	w.Flush()
	return buf.Bytes()
}

// loadSeedSheetWithParty は種のCSVと、partyを味方の技のシートとして読む。
func loadSeedSheetWithParty(t *testing.T, party []byte) *statsheet.Data {
	t.Helper()
	seed := map[string]string{"p": "player_stats.csv", "x": "player_exp.csv", "e": "enemies.csv", "b": "bosses.csv"}
	cfg := statsheet.Config{PlayerStatsURL: "p", PlayerExpURL: "x", EnemiesURL: "e", BossesURL: "b", PartySkillsURL: "k"}
	data, err := statsheet.Load(cfg, func(src string) ([]byte, error) {
		if src == "k" {
			return party, nil
		}
		return os.ReadFile("tools/genstats/seed/" + seed[src])
	}, gameSheetInfo())
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Unsupported) > 0 {
		t.Fatal(data.Unsupported)
	}
	return data
}

// 今の味方の技をシートに書いて読み直すと、同じ技になる。取り込み
// (tools/genstats が書いた party_skills_generated.go)と、お試しモードの
// 読み方(sheetPartySkills)が食い違っていないことの確認にもなる。
func TestPartySkillSheetRoundTrip(t *testing.T) {
	data := loadSeedSheetWithParty(t, partySkillSheetCSV())
	for c := range characterSkillSets {
		got := sheetPartySkills(data.PartySkills[c])
		if !reflect.DeepEqual(got, characterSkillSets[c]) {
			for i := range got {
				if i < len(characterSkillSets[c]) && !reflect.DeepEqual(got[i], characterSkillSets[c][i]) {
					t.Errorf("%s\nシート %+v\nゲーム %+v", got[i].Name, got[i], characterSkillSets[c][i])
				}
			}
			t.Errorf("char %d: シートから読んだ技がゲームと違う", c)
		}
	}
	if data.WaitAttack == nil {
		t.Fatal("たいきの行が読めていない")
	}
	if got := sheetPartySkillLevel(*data.WaitAttack); !reflect.DeepEqual(got, waitAttack) {
		t.Errorf("たいき\nシート %+v\nゲーム %+v", got, waitAttack)
	}
}
