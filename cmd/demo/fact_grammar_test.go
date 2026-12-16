package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
)

type fields = input.Fields
type group = consult.Group
type groups = consult.Groups
type explanation = httpapi.Explanation

var (
	parse              = input.Parse
	checkedSuggestions = consult.CheckedSuggestions
	anchored           = input.Anchored
	factDate           = input.FactDate
	errInvalidDate     = input.ErrInvalidDate
	extractHandler     = httpapi.Lines
)
