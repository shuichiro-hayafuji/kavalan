package consult

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// 092cedb の手取り判定と支給額を比較する。
func TestPayParsingParity(t *testing.T) {
	h := sha256.New()
	for _, gross := range []string{"", "額面200円、", "総支給額は1,000円、", "控除額10円、", "月給５０万円。"} {
		for _, name := range []string{"手取り", "手取額は", "税引き後", "振込金額", "支給総額", "源泉徴収", ""} {
			for _, amount := range []string{"１２０円", "1,000円", "0円", "1 2円", "1,00円", "999999999円", "1000000000円", "２万円", "1.1万円", "99999万円", "100000万円"} {
				for _, suffix := range []string{"", "入金予定", "かも"} {
					v := gross + name + amount + suffix
					n, ok := NetPayAmount(v)
					fmt.Fprintln(h, v, HasPayLabel(v), n, ok)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "59887906dab592229257a89378fea93feb7f6d19fa03ad242ecaf545de0b3fde" {
		t.Fatal(got)
	}
}

func TestNetWhitespace(t *testing.T) {
	for _, line := range []string{"手取り1\t2円", "手取り１\u00a0２円", "手取り1\n2円"} {
		if _, ok := NetPayAmount(line); ok {
			t.Error(line)
		}
	}
}
