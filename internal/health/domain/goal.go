package domain

import (
	"math"
	"time"
)

// HealthGoal は指定日から有効。本人が確定した値だけを保存する。
type HealthGoal struct {
	HeightMM, Target, Burn, Aim, Low, High int
	Mode                                   string
}

func (g HealthGoal) Valid() bool {
	if g.HeightMM < 1 || g.HeightMM > 3000 || g.Target <= 0 || g.Target > 99999 || g.Burn <= 0 || g.Burn > 99999 {
		return false
	}
	return g.Mode == "loss" && g.Aim > 0 && g.Aim <= 999999 && g.Low == 0 && g.High == 0 || g.Mode == "maintain" && g.Low > 0 && g.Low <= g.High && g.High <= 999999 && g.Aim == 0
}

type Suggestion struct {
	Burn, Target, Grams int
	Date                string
}

// 成人の架空データで操作を試すための仮定。年齢や活動量に合わせた個別評価には使わない。
func Estimate(weights map[string]int, date, mode string, heightMM int) (Suggestion, error) {
	var s Suggestion
	at, e := time.Parse(time.DateOnly, date)
	if e != nil || at.Year() < 2 || at.Year() > 9998 || heightMM < 1200 || heightMM > 2300 || mode != "loss" && mode != "maintain" {
		return s, ErrCandidate
	}
	for i := 0; i < 7; i++ {
		s.Date = at.AddDate(0, 0, -i).Format(time.DateOnly)
		if s.Grams = weights[s.Date]; s.Grams != 0 {
			break
		}
	}
	kg := float64(s.Grams) / 1000
	cm := float64(heightMM) / 10
	bmi := kg * 10000 / (cm * cm)
	if bmi < 18.5 || bmi >= 35 || mode == "loss" && bmi < 22 {
		return Suggestion{}, ErrCandidate
	}
	area := math.Sqrt(cm * kg / 3600)
	s.Burn = int(math.Round(area*37*24*1.5/10)) * 10
	s.Target = s.Burn
	if mode == "loss" {
		s.Target = int(math.Round(float64(s.Burn)*0.95/10)) * 10
	}
	return s, nil
}
