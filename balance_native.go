//go:build !js

package main

import (
	"flag"

	"my-rpg/internal/sheetfile"
)

// PC版は、このどちらかを付けて始めるとお試しモードになる(Web版は ?test=1 と ?test=2)。
var (
	devBalance  = flag.Bool("balance", false, "お試しモード(スプレッドシートの数値ですぐ戦う)で始める")
	devScenario = flag.Bool("scenario", false, "お試しモード(スプレッドシートの会話をすぐ見る)で始める")
)

func detectBalanceMode() bool { return *devBalance }

func detectScenarioMode() bool { return *devScenario }

func fetchSheet(source string) ([]byte, error) { return sheetfile.Read(source) }
