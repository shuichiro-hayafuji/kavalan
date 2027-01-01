package statement

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/unicode/norm"
)

// Location は選択順と元の明細の開始行。どちらも1から数える。
type Location struct{ File, Line int }

// MonthlyError はファイルの選択順と定型文だけを返す。全体の上限では File を0にする。
type MonthlyError struct {
	File   int
	Reason string
}

func (e MonthlyError) Error() string {
	if e.File == 0 {
		return e.Reason
	}
	return fmt.Sprintf("ファイル%d　%s", e.File, e.Reason)
}
func (e MonthlyError) Unwrap() error { return errInvoice }

// MonthlyCSV は照合用の個別利用だけを返す。請求確認・入出金の登録には使わない。
type MonthlyCSV struct {
	Origins            map[string][]Location `json:"-"`
	CSV                string
	Excluded, Overlaps int
	Files              []FileAudit
}

// FileAudit は選択順のファイルごとに、明細の開始行を一つの理由だけに割り当てる。
type FileAudit struct {
	Rows, Inspected int
	Omissions       []Omission
}
type Omission struct {
	Reason string
	Lines  []int
}

func (a *FileAudit) omit(reason string, line int) {
	for i := range a.Omissions {
		if a.Omissions[i].Reason == reason {
			a.Omissions[i].Lines = append(a.Omissions[i].Lines, line)
			return
		}
	}
	a.Omissions = append(a.Omissions, Omission{reason, []int{line}})
}

func MonthlyCharges(service, source string, files [][]byte, since string) (MonthlyCSV, error) {
	var result MonthlyCSV
	if _, err := time.Parse(time.DateOnly, since); err != nil {
		return MonthlyCSV{}, errInvoice
	}
	if !alias.MatchString(source) || len(files) == 0 || len(files) > 12 || service != "myjcb" && service != "amex" && service != "smbc" {
		return MonthlyCSV{}, errInvoice
	}
	result.Origins = make(map[string][]Location)
	var output bytes.Buffer
	w := csv.NewWriter(&output)
	w.Write([]string{"kind", "source", "id", "date", "merchant", "amount"})
	seen := map[string]int{}
	total, lines := 0, 0
	for index, raw := range files {
		audit := FileAudit{}
		exclude := func(line int, reason string) {
			result.Excluded++
			audit.omit(reason, line)
		}
		total += len(raw)
		if total > 2<<20 && len(raw) <= 1<<20 {
			return MonthlyCSV{}, MonthlyError{0, "合計2 MiB以内で選んでください。"}
		}
		if len(raw) == 0 || len(raw) > 1<<20 {
			return MonthlyCSV{}, MonthlyError{index + 1, "空でない1 MiB以内の明細を選んでください。"}
		}
		data := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
		if !utf8.Valid(data) {
			var err error
			data, err = japanese.ShiftJIS.NewDecoder().Bytes(raw)
			if err != nil {
				return MonthlyCSV{}, MonthlyError{index + 1, "文字コードをUTF-8またはCP932にしてください。"}
			}
		}
		if bytes.IndexByte(data, 0) >= 0 || bytes.ContainsRune(data, '\uFFFD') {
			return MonthlyCSV{}, MonthlyError{index + 1, "文字コードをUTF-8またはCP932にしてください。"}
		}
		occurrences := map[string]int{}
		emit := func(kind, id, day, name string, amount int64, line int) {
			if day < since {
				result.Origins[id] = append(result.Origins[id], Location{index + 1, line})
			}
			if prior := seen[id]; prior != 0 {
				audit.omit(fmt.Sprintf("ファイル%dと重複", prior), line)
				result.Overlaps++
				return
			}
			seen[id] = index + 1
			if day >= since {
				audit.omit("基準日以後の利用", line)
			} else {
				audit.Inspected++
			}
			lines++
			w.Write([]string{kind, source, id, day, name, strconv.FormatInt(amount, 10)})
		}
		add := func(day, processed, name string, amount int64, line int) {
			name = strings.TrimSpace(name)
			switch {
			case amount < 0:
				exclude(line, "返金・入金などのマイナス明細")
				return
			case amount == 0:
				exclude(line, "利用額がゼロ")
				return
			case day == "" || name == "" || len(name) > 256:
				exclude(line, "利用日・利用先の不足または文字数超過")
				return
			}
			base := fmt.Sprintf("%s/%s/%s/%d/%s", service, day, processed, amount, name)
			occurrences[base]++
			id := Digest(strconv.Itoa(occurrences[base]) + "/" + base)
			emit("card", id, day, name, amount, line)
		}
		if service == "smbc" {
			rows, counts, err := (Run{From: "0001-01-01", Through: "9999-12-31"}).bankRows(data)
			if err != nil {
				return MonthlyCSV{}, MonthlyError{index + 1, "三井住友銀行の7列と入出金・残高の並びを確認してください。"}
			}
			for _, row := range rows {
				audit.Rows++
				switch {
				case row.amount > 0:
					exclude(row.line, "銀行入金")
				case counts[row.id] > 1:
					return MonthlyCSV{}, MonthlyError{index + 1, "同じ日の同額・同じ摘要・同じ残高の出金を区別できません。対象期間を確認してください。"}
				case row.description == "" || row.description == "銀行出金" || len(row.description) > 256 || row.amount < -999999999:
					exclude(row.line, "摘要または金額を確認してください")
				case CardSettlement(row.description):
					exclude(row.line, "カード代金の引落の可能性")
				default:
					emit("bank", row.id, row.date, row.description, -row.amount, row.line)
				}
			}
		} else if service == "myjcb" {
			r := Run{Alias: source, Service: service, From: "0001-01-01", Through: "9999-12-31"}
			_, err := r.parseJCB(data, nil, func(row []string, paid int64, line int) {
				audit.Rows++
				amount, e := bankYen(strings.TrimSpace(row[4]), false)
				mode := strings.TrimSpace(row[5])
				switch {
				case strings.TrimSpace(row[7]) != "":
					exclude(line, "支払方法の変更・訂正")
				case pendingJCB(row):
					exclude(line, "今回の支払額が空欄のため要確認")
				case paid < 0:
					exclude(line, "返金・入金などのマイナス明細")
				case strings.Contains(mode, "スキップ"):
					exclude(line, "スキップ払い")
				case e != nil || strings.TrimSpace(row[2]) == "":
					exclude(line, "利用日・利用額の不足")
				case mode != "１回" && mode != "1回":
					exclude(line, "その他の支払区分")
				case amount != paid:
					exclude(line, "利用額と今回支払額が異なる")
				default:
					add(statementDate(row[2]), "", row[3], amount, line)
				}
			})
			if err != nil {
				return MonthlyCSV{}, MonthlyError{index + 1, "MyJCBの書式と支払合計を確認してください。"}
			}
		} else {
			rd, err := amexRows(data)
			if err != nil {
				return MonthlyCSV{}, MonthlyError{index + 1, "アメックスの列名と並び順を確認してください。"}
			}
			for i := 0; ; i++ {
				row, e := rd.Read()
				if e == io.EOF {
					if i == 0 {
						return MonthlyCSV{}, MonthlyError{index + 1, "明細行がありません。"}
					}
					break
				}
				if e != nil || i >= 1000 {
					return MonthlyCSV{}, MonthlyError{index + 1, "列数、引用符、件数（1,000件以内）を確認してください。"}
				}
				day, processed := statementDate(row[0]), statementDate(row[1])
				amount, e := bankYen(strings.TrimSpace(row[3]), false)
				if day == "" || processed < day || e != nil || amount > 999999999 || amount < -999999999 {
					return MonthlyCSV{}, MonthlyError{index + 1, "利用日、処理日、金額を確認してください。"}
				}
				line, _ := rd.FieldPos(0)
				audit.Rows++
				add(day, processed, row[2], amount, line)
			}
		}
		result.Files = append(result.Files, audit)
		if lines > 1000 {
			return MonthlyCSV{}, MonthlyError{0, "照合用の明細が合計1,000件を超えました。選ぶ月を減らしてください。"}
		}
	}
	w.Flush()
	if w.Error() != nil || output.Len() > 256*1024 {
		return MonthlyCSV{}, MonthlyError{0, "照合用のデータが上限を超えました。選ぶ月を減らしてください。"}
	}
	result.CSV = output.String()
	return result, nil
}

// CardSettlement は二重計上を避けるため、カード代金らしい摘要を候補から外す。
// 表記だけでは判別できない支払先は、継続予定の作成前にも本人が確認する。
func CardSettlement(description string) bool {
	name := strings.ToUpper(strings.Join(strings.Fields(norm.NFKC.String(description)), ""))
	for _, token := range []string{"カード", "JCB", "ジェーシービー", "ジェイシービー", "アメックス", "AMEX", "アメリカンエキスプレス", "AMERICANEXPRESS", "VISA", "ビザ", "クレジット", "マスターカード", "MASTERCARD"} {
		if strings.Contains(name, token) {
			return true
		}
	}
	return false
}
