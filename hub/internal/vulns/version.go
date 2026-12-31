package vulns

import (
	"regexp"
	"strconv"
	"strings"
)

// Compare orders two versions the way the ecosystem's package manager does.
func Compare(ecosystem, a, b string) int {
	switch {
	case strings.HasPrefix(ecosystem, "Ubuntu:"), strings.HasPrefix(ecosystem, "Debian:"):
		return compareEVR(a, b, compareDeb)
	case strings.HasPrefix(ecosystem, "AlmaLinux:"), strings.HasPrefix(ecosystem, "Rocky Linux:"):
		return compareEVR(a, b, compareRPM)
	}
	return compareGeneric(a, b)
}

// compareEVR compares epoch, then version, then release.
func compareEVR(a, b string, part func(a, b string) int) int {
	ea, va, ra := splitEVR(a)
	eb, vb, rb := splitEVR(b)
	if ea != eb {
		return sign(ea - eb)
	}
	if c := part(va, vb); c != 0 {
		return c
	}
	return part(ra, rb)
}

func splitEVR(s string) (epoch int, version, release string) {
	if e, rest, ok := strings.Cut(s, ":"); ok {
		epoch, _ = strconv.Atoi(e)
		s = rest
	}
	if i := strings.LastIndexByte(s, '-'); i >= 0 {
		return epoch, s[:i], s[i+1:]
	}
	return epoch, s, ""
}

// compareDeb is dpkg's algorithm: alternating text and number parts, where
// "~" sorts before everything, even the end.
func compareDeb(a, b string) int {
	order := func(s string) int {
		switch {
		case s == "" || isDigit(s[0]):
			return 0
		case s[0] == '~':
			return -1
		case isLetter(s[0]):
			return int(s[0])
		}
		return int(s[0]) + 256
	}
	for a != "" || b != "" {
		for (a != "" && !isDigit(a[0])) || (b != "" && !isDigit(b[0])) {
			if x, y := order(a), order(b); x != y {
				return sign(x - y)
			}
			a, b = a[min(1, len(a)):], b[min(1, len(b)):]
		}
		var x, y string
		x, a = digits(a)
		y, b = digits(b)
		if c := compareNumber(x, y); c != 0 {
			return c
		}
	}
	return 0
}

// compareRPM is rpmvercmp.
func compareRPM(a, b string) int {
	for a != "" || b != "" {
		skip := func(s string) string {
			return strings.TrimLeftFunc(s, func(r rune) bool {
				return !(r < 128 && (isDigit(byte(r)) || isLetter(byte(r)))) && r != '~' && r != '^'
			})
		}
		a, b = skip(a), skip(b)
		if at, bt := strings.HasPrefix(a, "~"), strings.HasPrefix(b, "~"); at || bt {
			if at && bt {
				a, b = a[1:], b[1:]
				continue
			}
			if at {
				return -1
			}
			return 1
		}
		if ac, bc := strings.HasPrefix(a, "^"), strings.HasPrefix(b, "^"); ac || bc {
			switch {
			case ac && bc:
				a, b = a[1:], b[1:]
				continue
			case ac && b == "":
				return 1
			case bc && a == "":
				return -1
			case ac:
				return -1
			}
			return 1
		}
		if a == "" || b == "" {
			break
		}
		if isDigit(a[0]) != isDigit(b[0]) {
			if isDigit(a[0]) {
				return 1
			}
			return -1
		}
		var x, y string
		if isDigit(a[0]) {
			x, a = digits(a)
			y, b = digits(b)
			if c := compareNumber(x, y); c != 0 {
				return c
			}
			continue
		}
		x, a = letters(a)
		y, b = letters(b)
		if c := strings.Compare(x, y); c != 0 {
			return c
		}
	}
	return sign(len(a) - len(b))
}

var preRelease = regexp.MustCompile(`(?i)^[-._]?(dev|alpha|a|beta|b|rc|patch|pl|p)?[-._]?(\d*)(.*)$`)

// compareGeneric covers semver and Composer versions: numbers first, then
// 1.0-dev < 1.0-alpha < 1.0-beta < 1.0-RC < 1.0 < 1.0-p1.
func compareGeneric(a, b string) int {
	na, sa := splitGeneric(a)
	nb, sb := splitGeneric(b)
	for i := range max(len(na), len(nb)) {
		x, y := "0", "0"
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if c := compareNumber(x, y); c != 0 {
			return c
		}
	}
	ra, da, ta := stability(sa)
	rb, db, tb := stability(sb)
	if ra != rb {
		return sign(ra - rb)
	}
	if c := compareNumber(da, db); c != 0 {
		return c
	}
	return strings.Compare(ta, tb)
}

func splitGeneric(s string) (numbers []string, suffix string) {
	s = strings.TrimLeft(strings.TrimSpace(s), "vV")
	s, _, _ = strings.Cut(s, "+")
	for s != "" && isDigit(s[0]) {
		var d string
		d, s = digits(s)
		numbers = append(numbers, d)
		if len(s) < 2 || s[0] != '.' || !isDigit(s[1]) {
			break
		}
		s = s[1:]
	}
	return numbers, s
}

func stability(s string) (rank int, number, rest string) {
	if s == "" {
		return 0, "", ""
	}
	m := preRelease.FindStringSubmatch(s)
	switch strings.ToLower(m[1]) {
	case "dev":
		return -5, m[2], m[3]
	case "alpha", "a":
		return -4, m[2], m[3]
	case "beta", "b":
		return -3, m[2], m[3]
	case "rc":
		return -2, m[2], m[3]
	case "patch", "pl", "p":
		return 1, m[2], m[3]
	}
	return -4, m[2], m[3] // 5.0.0-next.1 and the like come before the release
}

func compareNumber(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return sign(len(a) - len(b))
	}
	return strings.Compare(a, b)
}

func digits(s string) (string, string) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func letters(s string) (string, string) {
	i := 0
	for i < len(s) && isLetter(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func sign(n int) int { return min(1, max(-1, n)) }

var comparator = regexp.MustCompile(`^(>=|<=|!=|==|>|<|=)?\s*v?(\d[0-9A-Za-z.+*-]*|\*)$`)

// matchConstraint checks a version against an advisory's range, such as
// ">=4.3.2,<4.4.14|>=3.0,<3.6.4", and returns the first unaffected version of
// the part that matched when the range names it.
func matchConstraint(constraint, version string) (affected bool, fixed string) {
	for _, alternative := range strings.Split(strings.ReplaceAll(constraint, "||", "|"), "|") {
		ok, bound, terms := true, "", 0
		for _, term := range strings.FieldsFunc(alternative, func(r rune) bool { return r == ',' }) {
			m := comparator.FindStringSubmatch(strings.TrimSpace(term))
			if m == nil {
				ok = false
				break
			}
			terms++
			op, v := m[1], m[2]
			if v == "*" {
				continue
			}
			if prefix, wild := strings.CutSuffix(v, ".*"); wild {
				ok = ok && (version == prefix || strings.HasPrefix(version, prefix+"."))
				continue
			}
			c := compareGeneric(version, v)
			switch op {
			case ">=":
				ok = ok && c >= 0
			case ">":
				ok = ok && c > 0
			case "<=":
				ok = ok && c <= 0
			case "<":
				ok, bound = ok && c < 0, v
			case "!=":
				ok = ok && c != 0
			default:
				ok = ok && c == 0
			}
		}
		if ok && terms > 0 {
			return true, bound
		}
	}
	return false, ""
}
