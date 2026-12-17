package plan

import (
	"context"
	"encoding/json"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan/skills"
)

func (c *Connection) Next(ctx context.Context, t consult.Turn) (string, error) {
	prompt, ok := skills.Chat(t.InferenceScope())
	if !ok {
		return "", consult.ErrStep
	}
	raw, err := runSkill(c, ctx, prompt, t)
	if err == nil {
		if c.simulated {
			consult.ReportChatRoute(ctx, "demo")
		} else {
			consult.ReportChatRoute(ctx, "chatgpt")
		}
	}
	return raw, err
}

// Extract は入力欄の各行だけを渡す。台帳や会話履歴は参照しない。
func (c *Connection) Extract(ctx context.Context, lines []string) (string, error) {
	return runSkill(c, ctx, skills.Facts, lines)
}

func (c *Connection) ExtractTask(ctx context.Context, lines []string) (string, error) {
	return runSkill(c, ctx, skills.Task, lines)
}

func (c *Connection) ExtractDay(ctx context.Context, lines []string) (string, error) {
	return runSkill(c, ctx, skills.Schedule, lines)
}

func runSkill[T consult.Turn | []string](c *Connection, ctx context.Context, prompt string, value T) (string, error) {
	input, e := json.Marshal(value)
	if e != nil || len(input) > 512<<10 {
		return "", errUpstream
	}
	raw, err := c.generate(ctx, prompt, string(input))
	switch err {
	case errSession:
		return "", consult.ErrUnauthorized
	case errQuota:
		return "", consult.ErrQuota
	}
	return raw, err
}

func (c *Connection) ExtractRecurring(ctx context.Context, lines []string) (string, error) {
	return runSkill(c, ctx, skills.Recurring, lines)
}

func (c *Connection) ExtractBalance(ctx context.Context, lines []string) (string, error) {
	return runSkill(c, ctx, skills.Balance, lines)
}
