package vulns

import (
	"math"
	"strings"
)

// severityOfVector rates a CVSS vector. Version 3 is computed as specified;
// version 4 has no simple formula, so its vector is read for what matters.
func severityOfVector(vector string) string {
	m := map[string]string{}
	parts := strings.Split(vector, "/")
	for _, p := range parts[1:] {
		if k, v, ok := strings.Cut(p, ":"); ok {
			m[k] = v
		}
	}
	switch {
	case strings.HasPrefix(vector, "CVSS:3."):
		s, ok := cvss3(m)
		if !ok {
			return Unknown
		}
		return severityOfScore(s)
	case strings.HasPrefix(vector, "CVSS:4."):
		high := 0
		for _, k := range []string{"VC", "VI", "VA"} {
			if m[k] == "H" {
				high++
			}
		}
		open := m["AV"] == "N" && m["PR"] == "N" && m["UI"] == "N"
		switch {
		case high >= 2 && open:
			return Critical
		case high > 0 && (open || high == 3):
			return High
		case high > 0 || m["VC"] == "L" || m["VI"] == "L" || m["VA"] == "L":
			return Medium
		}
		return Low
	}
	return Unknown
}

func severityOfScore(s float64) string {
	switch {
	case s >= 9:
		return Critical
	case s >= 7:
		return High
	case s >= 4:
		return Medium
	case s > 0:
		return Low
	}
	return Unknown
}

func cvss3(m map[string]string) (float64, bool) {
	pick := func(k string, values map[string]float64) (float64, bool) {
		v, ok := values[m[k]]
		return v, ok
	}
	changed := m["S"] == "C"
	pr := map[string]float64{"N": 0.85, "L": 0.62, "H": 0.27}
	if changed {
		pr = map[string]float64{"N": 0.85, "L": 0.68, "H": 0.5}
	}
	impact := map[string]float64{"H": 0.56, "L": 0.22, "N": 0}
	av, ok1 := pick("AV", map[string]float64{"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2})
	ac, ok2 := pick("AC", map[string]float64{"L": 0.77, "H": 0.44})
	p, ok3 := pick("PR", pr)
	ui, ok4 := pick("UI", map[string]float64{"N": 0.85, "R": 0.62})
	c, ok5 := pick("C", impact)
	i, ok6 := pick("I", impact)
	a, ok7 := pick("A", impact)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) {
		return 0, false
	}
	iss := 1 - (1-c)*(1-i)*(1-a)
	base := 6.42 * iss
	if changed {
		base = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	if base <= 0 {
		return 0, true
	}
	score := base + 8.22*av*ac*p*ui
	if changed {
		score *= 1.08
	}
	return math.Ceil(math.Round(min(score, 10)*1e5)/1e4) / 10, true
}
