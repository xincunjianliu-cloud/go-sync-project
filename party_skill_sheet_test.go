package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// partySkillSheetCSV は今のゲームの味方の技を、味方の技のシートの形で書く。
// 書き方は docs/作業の手順.md と説明タブのとおり。
func partySkillSheetCSV() []byte {
	elemName := map[Element]string{ElemFire: "火", ElemLightning: "雷", ElemIce: "氷", ElemWind: "風"}
	statNames := map[EffectType]string{}
	for k, v := range sheetDebuffs {
		statNames[v] = k
	}
	for k, v := range sheetBuffs {
		statNames[v] = k
	}
	f := func(v float64) string {
		if v == 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	n := func(v int) string {
		if v == 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write([]string{"キャラ", "技名", "技Lv", "習得レベル", "対象", "物魔", "属性", "倍率1人", "倍率全員", "回復1人", "回復全員", "MP", "CT", "TP", "必要SP", "ステータス変化", "効果", "説明"})
	for c, skills := range characterSkillSets {
		for _, sk := range skills {
			for lv, d := range sk.Levels {
				side := "敵"
				if d.Ally || d.IsHeal || d.ReviveHPPercent > 0 {
					side = "味方"
				}
				target := map[SkillTarget]string{TargetSingle: side + "1人", TargetAll: side + "全員", TargetBoth: side + "1人か全員", TargetSelf: "自分"}[d.Target]
				mm, el := "物", "なし"
				switch d.Element {
				case ElemPhysicalNone:
				case ElemMagicNone:
					mm = "魔"
				default:
					el = elemName[d.Element]
					if !d.Physical {
						mm = "魔"
					}
				}
				var stats []string
				b := d.StatBonus
				for i, v := range []int{b.HP, b.MP, b.PhysAtk, b.MagicAtk, b.PhysDef, b.MagicDef, b.Spd, b.Luck} {
					if v != 0 {
						stats = append(stats, statsheet.PartyStatNames[i]+"+"+strconv.Itoa(v))
					}
				}
				var eff []string
				for _, e := range d.Effects {
					up := "下げる"
					if _, ok := sheetBuffs[statNames[e.Type]]; ok && sheetBuffs[statNames[e.Type]] == e.Type {
						up = "上げる"
					}
					s := fmt.Sprintf("%sを%d%%", statNames[e.Type], e.Percent)
					if e.PercentAll != 0 && e.PercentAll != e.Percent {
						s += fmt.Sprintf("(全員なら%d%%)", e.PercentAll)
					}
					s += up
					if e.Seconds != 0 {
						s += fmt.Sprintf("(%g秒)", e.Seconds)
					}
					eff = append(eff, s)
				}
				if d.Knockback > 0 {
					s := fmt.Sprintf("対象を%gノックバック", d.Knockback)
					if d.KnockbackPerTG > 0 {
						s += fmt.Sprintf("(TGレベルが1上がるごとに+%g)", d.KnockbackPerTG)
					}
					eff = append(eff, s)
				}
				if d.TGPowerSingle > 0 {
					eff = append(eff, fmt.Sprintf("TGレベル%d以上で倍率1人%d", d.TGPowerLevel, d.TGPowerSingle))
				}
				if d.TGPowerAll > 0 {
					eff = append(eff, fmt.Sprintf("TGレベル%d以上で倍率全員%d", d.TGPowerLevel, d.TGPowerAll))
				}
				if d.TGMPHealLevel > 0 {
					s := fmt.Sprintf("TGレベル%d以上でMPも%d回復", d.TGMPHealLevel, d.MPHealSingle)
					if d.MPHealAll > 0 {
						s += fmt.Sprintf("(全員なら%d)", d.MPHealAll)
					}
					eff = append(eff, s)
				}
				if d.Scan {
					eff = append(eff, "HPと弱点を調べる")
				}
				if d.NonLethal {
					eff = append(eff, "倒せない")
				}
				if d.ReviveHPPercent > 0 {
					eff = append(eff, fmt.Sprintf("HP%d%%で復活させる", d.ReviveHPPercent))
				}
				if d.DrainDivisor > 0 {
					eff = append(eff, fmt.Sprintf("ダメージの1/%dのMPを回復(最大%d)", d.DrainDivisor, d.DrainMax))
				}
				if d.CritVsDefDown {
					eff = append(eff, "物防が下がった敵には確定クリティカル")
				}
				if d.CoverCount > 0 {
					eff = append(eff, fmt.Sprintf("単体攻撃を%d回かばう", d.CoverCount))
				}
				if d.CounterSeconds > 0 {
					s := fmt.Sprintf("%g秒カウンター", d.CounterSeconds)
					if d.CounterBonus > 0 {
						s += fmt.Sprintf("(威力+%d%%)", d.CounterBonus)
					}
					eff = append(eff, s)
				}
				if d.GuardHPPercent > 0 {
					eff = append(eff, fmt.Sprintf("HPが%d%%以下になる攻撃を%d回無効", d.GuardHPPercent, d.GuardCount))
				}
				unlock := ""
				if lv == 0 {
					unlock = strconv.Itoa(sk.UnlockLevel)
				}
				w.Write([]string{statsheet.SlotNames[c], sk.Name, strconv.Itoa(lv + 1), unlock, target, mm, el,
					n(d.PowerSingle), n(d.PowerAll), f(d.HealMultiplierSingle), f(d.HealMultiplierAll),
					strconv.Itoa(d.MPCost), strconv.Itoa(int(atbMax - d.ReturnPosition)), strconv.Itoa(d.GaugePoint), n(d.UpgradeSP),
					strings.Join(stats, "、"), strings.Join(eff, "、"), d.Description})
			}
		}
	}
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
}
