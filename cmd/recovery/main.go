// Command recovery は停止中のローカルデモの記録を照合し、空の主系へ復元する。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 4 && args[0] == "restore-auto" {
		point, err := consult.RestoreWitnessed(args[1], args[2], args[3])
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(point)
	}
	if len(args) != 3 {
		return consult.ErrRecovery
	}
	var point consult.RecoveryPoint
	switch args[0] {
	case "checkpoint":
		var err error
		point, err = consult.LocalCheckpoint(args[1], args[2])
		if err != nil {
			return err
		}
	case "restore":
		const limit = 4096
		data, err := io.ReadAll(io.LimitReader(in, limit+1))
		if err != nil || len(data) > limit {
			return consult.ErrRecovery
		}
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		if d.Decode(&point) != nil || d.Decode(new(any)) != io.EOF {
			return consult.ErrRecovery
		}
		if err = consult.RestoreCheckpoint(args[1], args[2], point); err != nil {
			return err
		}
	default:
		return consult.ErrRecovery
	}
	return json.NewEncoder(out).Encode(point)
}
func main() {
	if run(os.Args[1:], os.Stdin, os.Stdout) != nil {
		fmt.Fprintln(os.Stderr, "照合または復元に失敗しました。記録と照合情報を確認してください。")
		fmt.Fprintln(os.Stderr, "recovery checkpoint PRIMARY BACKUP")
		fmt.Fprintln(os.Stderr, "recovery restore EMPTY_TARGET BACKUP < point.json")
		fmt.Fprintln(os.Stderr, "recovery restore-auto EMPTY_TARGET BACKUP WITNESS")
		os.Exit(1)
	}
}
