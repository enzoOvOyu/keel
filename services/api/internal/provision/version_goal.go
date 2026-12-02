package provision

import (
	"regexp"
	"strconv"
	"strings"
)

// 精确值保留发行版、内核和包修订原文。范围只接受明确的数字版本，避免把发行版后缀误判为正式版。
var numericVersion = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,9}){0,7}$`)

func compareNumberVersions(left, right string) int {
	a, b := strings.Split(left, "."), strings.Split(right, ".")
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

// Numeric runtime bounds are inclusive. Either end may be left open.
func ValidRuntimeGoal(goal string) bool {
	lo, hi, ranged := strings.Cut(goal, "..")
	if !ranged {
		return strings.TrimSpace(goal) != "" && strings.TrimSpace(goal) == goal
	}
	return (lo != "" || hi != "") && (lo == "" || numericVersion.MatchString(lo)) && (hi == "" || numericVersion.MatchString(hi)) && (lo == "" || hi == "" || compareNumberVersions(lo, hi) <= 0)
}

func matchesRuntimeGoal(actual, goal string) bool {
	lo, hi, ranged := strings.Cut(goal, "..")
	if !ranged {
		return actual == goal
	}
	return ValidRuntimeGoal(goal) && numericVersion.MatchString(actual) && (lo == "" || compareNumberVersions(actual, lo) >= 0) && (hi == "" || compareNumberVersions(actual, hi) <= 0)
}
