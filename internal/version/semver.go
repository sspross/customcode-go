package version

import (
	"strconv"
	"strings"
)

type semVer struct {
	core       [3]uint64
	preRelease []string
}

func Compare(left, right string) (order int, comparable bool) {
	parsedLeft, leftIsSemVer := parse(left)
	parsedRight, rightIsSemVer := parse(right)
	if !leftIsSemVer || !rightIsSemVer {
		return 0, false
	}
	for index := range parsedLeft.core {
		if parsedLeft.core[index] != parsedRight.core[index] {
			return orderOf(parsedLeft.core[index] < parsedRight.core[index]), true
		}
	}
	return comparePreReleases(parsedLeft.preRelease, parsedRight.preRelease), true
}

func Same(left, right string) bool {
	if order, comparable := Compare(left, right); comparable {
		return order == 0
	}
	return left != "" && left == right
}

func orderOf(leftIsLower bool) int {
	if leftIsLower {
		return -1
	}
	return 1
}

func comparePreReleases(left, right []string) int {
	if len(left) == 0 || len(right) == 0 {
		if len(left) == len(right) {
			return 0
		}
		return orderOf(len(left) > 0)
	}
	for index := 0; index < len(left) && index < len(right); index++ {
		if order := compareIdentifiers(left[index], right[index]); order != 0 {
			return order
		}
	}
	if len(left) == len(right) {
		return 0
	}
	return orderOf(len(left) < len(right))
}

func compareIdentifiers(left, right string) int {
	if left == right {
		return 0
	}
	leftNumber, leftIsNumeric := numericIdentifier(left)
	rightNumber, rightIsNumeric := numericIdentifier(right)
	switch {
	case leftIsNumeric && rightIsNumeric:
		return orderOf(leftNumber < rightNumber)
	case leftIsNumeric != rightIsNumeric:
		return orderOf(leftIsNumeric)
	default:
		return orderOf(left < right)
	}
}

func parse(text string) (semVer, bool) {
	text = strings.TrimPrefix(text, "v")
	text, buildMetadata, hasBuildMetadata := strings.Cut(text, "+")
	if hasBuildMetadata && !areIdentifiers(strings.Split(buildMetadata, "."), false) {
		return semVer{}, false
	}
	coreText, preReleaseText, hasPreRelease := strings.Cut(text, "-")
	var parsed semVer
	if hasPreRelease {
		parsed.preRelease = strings.Split(preReleaseText, ".")
		if !areIdentifiers(parsed.preRelease, true) {
			return semVer{}, false
		}
	}
	numbers := strings.Split(coreText, ".")
	if len(numbers) != len(parsed.core) {
		return semVer{}, false
	}
	for index, number := range numbers {
		value, isNumeric := numericIdentifier(number)
		if !isNumeric || hasLeadingZero(number) {
			return semVer{}, false
		}
		parsed.core[index] = value
	}
	return parsed, true
}

func areIdentifiers(identifiers []string, refuseLeadingZeros bool) bool {
	for _, identifier := range identifiers {
		if identifier == "" {
			return false
		}
		for _, character := range identifier {
			isAllowed := character == '-' || (character >= '0' && character <= '9') ||
				(character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
			if !isAllowed {
				return false
			}
		}
		if _, isNumeric := numericIdentifier(identifier); isNumeric && refuseLeadingZeros && hasLeadingZero(identifier) {
			return false
		}
	}
	return true
}

func hasLeadingZero(number string) bool {
	return len(number) > 1 && number[0] == '0'
}

func numericIdentifier(identifier string) (uint64, bool) {
	if identifier == "" {
		return 0, false
	}
	for _, character := range identifier {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	value, err := strconv.ParseUint(identifier, 10, 64)
	return value, err == nil
}
