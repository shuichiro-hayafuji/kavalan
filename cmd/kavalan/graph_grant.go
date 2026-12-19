package main

import (
	"context"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"golang.org/x/oauth2"
)

// acceptGrant は本人と今回の要求範囲を検証済みの結果だけを受け取る。
func (l *graphLink) acceptGrant(ctx context.Context, generation uint64, subject string, token *oauth2.Token) bool {
	if token == nil || !strings.EqualFold(token.TokenType, "Bearer") || token.Expiry.IsZero() || !token.Valid() {
		return false
	}
	scope, _ := token.Extra("scope").(string)
	if scope == "" {
		return false
	}
	client := msgraph.NewExpiring(token.AccessToken, token.Expiry, l.binding.transport)
	return l.applyGrant(ctx, generation, subject, client, strings.Split(scope, " "))
}
