package dayplan

type State string

const (
	Unchecked   State = "unchecked"
	Ready       State = "ready"
	Confirmed   State = "confirmed"
	Missing     State = "missing"
	Ambiguous   State = "ambiguous"
	Denied      State = "denied"
	SignIn      State = "sign_in"
	Unavailable State = "unavailable"
	Invalid     State = "invalid"
	Mismatch    State = "mismatch"
	Unknown     State = "unknown"
)

const Failed State = "failed"
const Skipped State = "skipped"

type Result struct {
	Write, ReadBack State
	ExternalID      string `json:"-"`
}

type Progress struct {
	Outcome State
	Detail  State
	ID      string
}

func (p Progress) Finished() bool { return p.Outcome == Confirmed || p.Outcome == Skipped }

// AfterWrite は登録の応答だけでは成功とせず、読み戻した内容まで照合する。
func AfterWrite(res Result) Progress {
	p := Progress{Outcome: Unknown, Detail: res.Write, ID: res.ExternalID}
	switch res.Write {
	case Confirmed:
		p.Detail = res.ReadBack
		if res.ReadBack == Confirmed {
			p.Outcome = Confirmed
		}
	case Unknown, Skipped:
		p.Outcome = res.Write
	default:
		p.Outcome = Failed
	}
	return p
}

// AfterRestore は退避後の外部登録を否定できない操作を照合待ちにする。
// 通常の再起動では、明示的に拒否された操作の再試行を妨げない。
func (p Progress) AfterRestore() Progress {
	if p.Outcome == Unchecked || p.Outcome == Failed {
		p.Outcome, p.Detail = Unknown, Unknown
	}
	return p
}
