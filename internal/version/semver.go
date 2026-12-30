package version

import (
	"strconv"
	"strings"
)

// Normalize trims spaces and a leading "v" from a version or release tag.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	return v
}

// Compare compares two version strings. It returns -1 when a < b, 0 when they
// are equal and 1 when a > b. Build metadata (+...) is ignored and a version
// without a pre-release suffix sorts after the same version with one.
func Compare(a, b string) int {
	aCore, aPre := splitVersion(a)
	bCore, bPre := splitVersion(b)
	if c := compareCore(aCore, bCore); c != 0 {
		return c
	}
	switch {
	case aPre == "" && bPre == "":
		return 0
	case aPre == "":
		return 1
	case bPre == "":
		return -1
	default:
		return comparePre(aPre, bPre)
	}
}

func splitVersion(v string) (core, pre string) {
	v = Normalize(v)
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	return v, pre
}

func compareCore(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) > n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		av, aok := versionNumber(ap, i)
		bv, bok := versionNumber(bp, i)
		if !aok || !bok {
			// Fall back to a plain string comparison for non-numeric cores.
			return strings.Compare(a, b)
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

func versionNumber(parts []string, i int) (int, bool) {
	if i >= len(parts) {
		return 0, true
	}
	if parts[i] == "" {
		return 0, false
	}
	n := 0
	for _, r := range parts[i] {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000_000 {
			return 0, false
		}
	}
	return n, true
}

func comparePre(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) > n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		if i >= len(ap) {
			return -1
		}
		if i >= len(bp) {
			return 1
		}
		ai, aerr := strconv.Atoi(ap[i])
		bi, berr := strconv.Atoi(bp[i])
		switch {
		case aerr == nil && berr == nil:
			if ai < bi {
				return -1
			}
			if ai > bi {
				return 1
			}
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			if c := strings.Compare(ap[i], bp[i]); c != 0 {
				return c
			}
		}
	}
	return 0
}
