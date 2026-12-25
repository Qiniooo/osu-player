package player

import (
	"strconv"

	"golang.org/x/image/font"
)

func textBounds(f font.Face, s string) int { return textW(f, s) }

func itoa(n int) string { return strconv.Itoa(n) }
