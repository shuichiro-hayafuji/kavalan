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

type Pace struct {
	Samples, LastGrams, NextGrams int
	Last, Next, Arrival, Reason   string
}

func EffectiveGoal(goals map[string]HealthGoal, day string) (string, HealthGoal) {
	since := ""
	for k := range goals {
		if k <= day && k > since {
			since = k
		}
	}
	return since, goals[since]
}

// WeightPace は指定日を含む28日間の測定値から推移を求める。
func WeightPace(weights map[string]int, at time.Time, aim int) Pace {
	at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	var p Pace
	var x, y, xy, xx float64
	span, oldest := 0, 0
	for i := 0; i < 28; i++ {
		day := at.AddDate(0, 0, -i).Format(time.DateOnly)
		grams := weights[day]
		if grams == 0 {
			continue
		}
		if p.Samples == 0 {
			p.Last = day
			p.LastGrams = grams
			span = i
		}
		oldest = i
		dx, dy := float64(span-i), float64(grams)
		x += dx
		y += dy
		xy += dx * dy
		xx += dx * dx
		p.Samples++
	}
	if p.Samples < 3 || oldest-span < 7 || p.Last < at.AddDate(0, 0, -6).Format(time.DateOnly) {
		p.Reason = "直近28日で7日以上離れた測定を含む3件以上と、直近7日の測定が必要です。"
		return p
	}
	first, _ := time.Parse(time.DateOnly, p.Last)
	n := float64(p.Samples)
	slope := (n*xy - x*y) / (n*xx - x*x)
	last := float64(p.LastGrams)
	next := time.Date(at.Year(), at.Month()+2, 0, 0, 0, 0, 0, time.UTC)
	if at.Day() < next.Day() {
		next = at.AddDate(0, 1, 0)
	}
	predicted := int(math.Round(last + slope*next.Sub(first).Hours()/24))
	if predicted > 0 && predicted <= 999999 {
		p.Next = next.Format(time.DateOnly)
		p.NextGrams = predicted
	}
	if aim > 0 {
		switch {
		case aim >= p.LastGrams:
			p.Reason = "直近の測定で目標に到達"
		case slope >= 0:
			p.Reason = "現在の傾向では到達時期を推定できません。"
		default:
			days := math.Ceil((float64(aim) - last) / slope)
			if days <= float64(span) {
				p.Reason = "推定した到達日を過ぎています。再測定してください。"
			} else if days > 365 {
				p.Reason = "1年を超えるため到達時期は未表示です。"
			} else {
				p.Arrival = first.AddDate(0, 0, int(days)).Format(time.DateOnly)
			}
		}
	}
	return p
}
