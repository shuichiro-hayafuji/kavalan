package main

import (
	"context"
	"slices"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"golang.org/x/oauth2"
)

// acceptGrant はサーバーのコード交換結果だけを受け取る。検証中に本人が
// 切断した場合や別の接続に替えた場合は、古い認可結果を適用しない。
func (l *graphLink) acceptGrant(ctx context.Context, generation uint64, token *oauth2.Token, verify func(context.Context, string, string) (string, error)) bool {
	if token == nil || verify == nil || !strings.EqualFold(token.TokenType, "Bearer") || token.Expiry.IsZero() || !token.Valid() {
		return false
	}
	raw, _ := token.Extra("id_token").(string)
	scope, _ := token.Extra("scope").(string)
	var scopes []string
	for _, s := range strings.Split(scope, " ") {
		s = strings.TrimPrefix(s, "https://graph.microsoft.com/")
		switch s {
		case "Calendars.ReadBasic", "Calendars.Read", "Calendars.ReadWrite", "Tasks.Read", "Tasks.ReadWrite":
			if !slices.Contains(scopes, s) {
				scopes = append(scopes, s)
			}
		}
	}
	if len(scopes) == 0 {
		return false
	}
	subject, err := verify(ctx, raw, token.AccessToken)
	if err != nil {
		return false
	}
	client := msgraph.NewExpiring(token.AccessToken, token.Expiry, l.binding.transport)
	return l.applyGrant(ctx, generation, subject, client, scopes)
}
