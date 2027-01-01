//go:build darwin && devicechat

package plan

import (
	"bufio"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestSwiftDeviceChat(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)

	run := func(ctx context.Context, args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, "xcrun", args...).Output()
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				t.Log(string(e.Stderr))
			}
			t.Fatal(args[0], err)
		}
		return strings.TrimSpace(string(out))
	}
	dir := t.TempDir()
	src := filepath.Join("..", "..", "scripts", "local")
	var devices []consult.Next
	var commands []*exec.Cmd
	defer func() {
		cancel()
		for _, cmd := range commands {
			if cmd.ProcessState == nil {
				_ = cmd.Wait()
			}
		}
	}()
	for _, sdk := range []string{"iphonesimulator", "macosx"} {
		bin := filepath.Join(dir, sdk)
		args := []string{"--sdk", sdk, "swiftc", "-parse-as-library", "-D", "DEBUG", "-D", "DEVICE_CHAT", "-sdk", run(ctx, "--sdk", sdk, "--show-sdk-path")}
		if sdk == "iphonesimulator" {
			args = append(args, "-target", map[string]string{"arm64": "arm64", "amd64": "x86_64"}[runtime.GOARCH]+"-apple-ios18.0-simulator")
		}
		run(ctx, append(args, filepath.Join(src, "DeviceCallbackCheck.swift"), filepath.Join(src, "DeviceChat.swift"), "-o", bin)...)
		cmd := exec.CommandContext(ctx, bin)
		if sdk == "iphonesimulator" {
			sim := run(ctx, "simctl", "create", "Kavalan-Chat-"+filepath.Base(dir), "com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro", "com.apple.CoreSimulator.SimRuntime.iOS-26-5")
			if sim == "" {
				t.Fatal("simulator")
			}
			t.Cleanup(func() {
				cleanup, stop := context.WithTimeout(context.Background(), time.Minute)
				defer stop()
				_ = exec.CommandContext(cleanup, "xcrun", "simctl", "shutdown", sim).Run()
				run(cleanup, "simctl", "delete", sim)
			})
			run(ctx, "simctl", "bootstatus", sim, "-b")
			cmd = exec.CommandContext(ctx, "xcrun", "simctl", "spawn", sim, bin)
		}
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
		enc, scan := json.NewEncoder(stdin), bufio.NewScanner(stdout)
		devices = append(devices, func(_ context.Context, turn consult.Turn) (string, error) {
			if err := enc.Encode(turn); err != nil {
				t.Fatal(err)
			}
			if !scan.Scan() {
				t.Fatal(sdk, "no response", scan.Err())
			}
			return scan.Text(), nil
		})
	}
	const start, end = "2031-03-15", "2031-04-14"
	snapshot := consult.Snapshot{Version: "trial", Opening: 900, Anchor: 15, Start: start, End: end, Budgets: []consult.Budget{{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 300}}}
	var thread consult.Thread
	var rev uint64
	var proposals []consult.Proposal
	for range 2 {
		for _, next := range devices {
			reply, err := thread.Discuss(ctx, snapshot, rev, "試算", next)
			if err != nil {
				t.Fatal(err)
			}
			if len(reply.Proposals) != 1 || reply.Revision <= rev || snapshot.Budgets[0].Limit != 300 {
				t.Fatal("試算")
			}
			if diff := reply.Proposals[0].Result.Differences; len(diff) != 1 || diff[0].Delta != 100 {
				t.Fatal("食費の差額")
			}
			if rev != 0 && !reflect.DeepEqual(reply.Proposals, proposals) {
				t.Fatal("端末間の差")
			}
			rev, proposals = reply.Revision, reply.Proposals
		}
	}
	for _, cmd := range commands {
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
}
