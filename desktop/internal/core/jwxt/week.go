package jwxt

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const maxWeek = 31

var weekRangeRe = regexp.MustCompile(`(\d+)\s*[-－~～至]\s*(\d+)|(\d+)`)

// ParseWeekNumbers parses 正方教务 week expressions such as "1-16周", "1-7周(单)",
// "2,4,6-12周(双)", "1-3,5-7周(单)", "1-7周(单),9-16周", and "第1-16周".
func ParseWeekNumbers(zcd string) []int {
	if strings.TrimSpace(zcd) == "" {
		return nil
	}
	seen := make(map[int]struct{})
	var pending []string

	flush := func(parityFrom string) {
		single := strings.Contains(parityFrom, "单")
		double := strings.Contains(parityFrom, "双")
		for _, seg := range pending {
			for _, m := range weekRangeRe.FindAllStringSubmatch(seg, -1) {
				var start, end int
				if m[3] != "" {
					n, err := strconv.Atoi(m[3])
					if err != nil {
						continue
					}
					start, end = n, n
				} else {
					a, err1 := strconv.Atoi(m[1])
					b, err2 := strconv.Atoi(m[2])
					if err1 != nil || err2 != nil {
						continue
					}
					if a <= b {
						start, end = a, b
					} else {
						start, end = b, a
					}
				}
				for w := start; w <= end; w++ {
					if w < 1 || w > maxWeek {
						continue
					}
					if single && w%2 == 0 {
						continue
					}
					if double && w%2 == 1 {
						continue
					}
					seen[w] = struct{}{}
				}
			}
		}
		pending = pending[:0]
	}

	cleaned := strings.ReplaceAll(zcd, "第", "")
	parts := strings.FieldsFunc(cleaned, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ';' || r == '；'
	})
	for _, raw := range parts {
		seg := strings.TrimSpace(raw)
		if seg == "" {
			continue
		}
		if idx := strings.Index(seg, "周"); idx >= 0 {
			pending = append(pending, seg[:idx])
			flush(seg[idx:])
		} else {
			pending = append(pending, seg)
		}
	}
	flush("")

	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for w := range seen {
		out = append(out, w)
	}
	sort.Ints(out)
	return out
}

// WeekMask converts a week text expression into a 31-bit bitmask (bit w-1 = week w).
func WeekMask(text string) int {
	mask := 0
	for _, w := range ParseWeekNumbers(text) {
		mask |= 1 << (w - 1)
	}
	return mask
}

// IncludesWeek reports whether week (1..31) is set in mask.
func IncludesWeek(mask, week int) bool {
	return week >= 1 && week <= maxWeek && (mask&(1<<(week-1))) != 0
}
