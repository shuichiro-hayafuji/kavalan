package main

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
)

type fields = input.Fields
type group = input.Group
type groups = input.Groups
type explanation = httpapi.Explanation

var (
	parse              = input.Parse
	checkedSuggestions = input.CheckedSuggestions
	anchored           = input.Anchored
	factDate           = input.FactDate
	errInvalidDate     = input.ErrInvalidDate
	extractHandler     = httpapi.Lines
)
