package updater

import (
	"strconv"
	"strings"
)

type semver struct {
	major      int
	minor      int
	patch      int
	prerelease []string
}

// NormalizeVersion trims whitespace and strips a single leading 'v' or 'V'.
func NormalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		return s[1:]
	}
	return s
}

func parseSemver(raw string) (semver, bool) {
	s := NormalizeVersion(raw)
	if s == "" {
		return semver{}, false
	}
	if plusIdx := strings.IndexByte(s, '+'); plusIdx >= 0 {
		s = s[:plusIdx]
	}
	if s == "" {
		return semver{}, false
	}

	var preParts []string
	if hyphenIdx := strings.IndexByte(s, '-'); hyphenIdx >= 0 {
		preStr := s[hyphenIdx+1:]
		s = s[:hyphenIdx]
		if preStr == "" {
			return semver{}, false
		}
		preParts = strings.Split(preStr, ".")
		for _, p := range preParts {
			if p == "" {
				return semver{}, false
			}
		}
	}

	core := strings.Split(s, ".")
	if len(core) < 1 || len(core) > 3 {
		return semver{}, false
	}

	nums := [3]int{}
	for i, part := range core {
		if part == "" || !isDigits(part) {
			return semver{}, false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return semver{}, false
		}
		nums[i] = n
	}

	return semver{
		major:      nums[0],
		minor:      nums[1],
		patch:      nums[2],
		prerelease: preParts,
	}, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func comparePrerelease(a, b []string) int {
	aEmpty := len(a) == 0
	bEmpty := len(b) == 0
	if aEmpty && bEmpty {
		return 0
	}
	// Per SemVer 2.0.0: a normal version has higher precedence than a pre-release version.
	if aEmpty {
		return 1
	}
	if bEmpty {
		return -1
	}

	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		ai, bi := a[i], b[i]
		if ai == bi {
			continue
		}
		aNum := isDigits(ai)
		bNum := isDigits(bi)
		switch {
		case aNum && bNum:
			av, errA := strconv.Atoi(ai)
			bv, errB := strconv.Atoi(bi)
			if errA == nil && errB == nil {
				if av < bv {
					return -1
				}
				if av > bv {
					return 1
				}
			}
			// Fallback to length/lexical if integer overflows
			if len(ai) != len(bi) {
				if len(ai) < len(bi) {
					return -1
				}
				return 1
			}
			if ai < bi {
				return -1
			}
			return 1
		case aNum && !bNum:
			// Numeric identifiers always have lower precedence than non-numeric identifiers.
			return -1
		case !aNum && bNum:
			return 1
		default:
			if ai < bi {
				return -1
			}
			return 1
		}
	}

	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// CompareVersions compares two SemVer 2.0.0 version strings.
// It returns (-1, true) if a < b, (0, true) if a == b, (1, true) if a > b,
// or (0, false) if either string is not a valid SemVer version.
func CompareVersions(a, b string) (int, bool) {
	va, okA := parseSemver(a)
	if !okA {
		return 0, false
	}
	vb, okB := parseSemver(b)
	if !okB {
		return 0, false
	}

	if va.major != vb.major {
		if va.major < vb.major {
			return -1, true
		}
		return 1, true
	}
	if va.minor != vb.minor {
		if va.minor < vb.minor {
			return -1, true
		}
		return 1, true
	}
	if va.patch != vb.patch {
		if va.patch < vb.patch {
			return -1, true
		}
		return 1, true
	}

	return comparePrerelease(va.prerelease, vb.prerelease), true
}

// IsNewer reports whether latest is strictly newer than current according to SemVer 2.0.0.
func IsNewer(current, latest string) bool {
	cmp, ok := CompareVersions(latest, current)
	return ok && cmp > 0
}
