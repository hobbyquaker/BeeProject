package wiki

import "strings"

// maxMergeEdits bounds the work of the line diff. Texts further apart than this are reported as
// a conflict, which is always safe: the user decides.
const maxMergeEdits = 2000

// merge3 combines two texts that were both made from base, line by line. ok is false if both
// changed the same or touching lines in different ways; the caller must then ask the user.
func merge3(base, ours, theirs string) (merged string, ok bool) {
	switch {
	case ours == theirs, theirs == base:
		return ours, true
	case ours == base:
		return theirs, true
	}
	b, o, t := lines(base), lines(ours), lines(theirs)
	he, ok1 := diffLines(b, o)
	te, ok2 := diffLines(b, t)
	if !ok1 || !ok2 {
		return "", false
	}
	var out []string
	pos := 0 // in base
	for len(he) > 0 || len(te) > 0 {
		var h hunk
		var side []string
		switch {
		case len(te) == 0 || (len(he) > 0 && he[0].from <= te[0].from):
			h, side = he[0], o
			if len(te) > 0 && te[0].from <= h.to { // overlapping or touching
				if te[0].from != h.from || te[0].to != h.to || !sameLines(o[h.newFrom:h.newTo], t[te[0].newFrom:te[0].newTo]) {
					return "", false
				}
				te = te[1:] // the same change on both sides
			}
			he = he[1:]
		default:
			h, side = te[0], t
			if len(he) > 0 && he[0].from <= h.to {
				return "", false
			}
			te = te[1:]
		}
		out = append(out, b[pos:h.from]...)
		out = append(out, side[h.newFrom:h.newTo]...)
		pos = h.to
	}
	out = append(out, b[pos:]...)
	return strings.Join(out, "\n"), true
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// hunk replaces base[from:to] by new[newFrom:newTo].
type hunk struct{ from, to, newFrom, newTo int }

// diffLines computes the shortest edit from a to b (Myers), as hunks in order.
func diffLines(a, b []string) ([]hunk, bool) {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	post := 0
	for post < len(a)-pre && post < len(b)-pre && a[len(a)-1-post] == b[len(b)-1-post] {
		post++
	}
	x, y := a[pre:len(a)-post], b[pre:len(b)-post]
	n, m := len(x), len(y)

	// v[k+off] is the furthest x reached on diagonal k; trace keeps v before each round.
	limit := min(n+m, maxMergeEdits)
	off := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int
	found := false
	for d := 0; d <= limit && !found; d++ {
		trace = append(trace, append([]int(nil), v[off-d-1:off+d+2]...))
		for k := -d; k <= d; k += 2 {
			var i int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				i = v[off+k+1]
			} else {
				i = v[off+k-1] + 1
			}
			j := i - k
			for i < n && j < m && x[i] == y[j] {
				i, j = i+1, j+1
			}
			v[off+k] = i
			if i >= n && j >= m {
				found = true
				break
			}
		}
	}
	if !found {
		return nil, false
	}

	// Walk back, collecting single edits, then join neighbours into hunks.
	var edits []hunk
	i, j := n, m
	for d := len(trace) - 1; d > 0; d-- {
		at := func(k int) int { return trace[d][k+d+1] }
		k := i - j
		prev := k - 1
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			prev = k + 1
		}
		pi := at(prev)
		pj := pi - prev
		if prev == k+1 { // inserted y[pj]
			edits = append(edits, hunk{pi, pi, pj, pj + 1})
		} else { // deleted x[pi]
			edits = append(edits, hunk{pi, pi + 1, pj, pj})
		}
		i, j = pi, pj
	}
	var hunks []hunk
	for e := len(edits) - 1; e >= 0; e-- {
		h := edits[e]
		h.from, h.to, h.newFrom, h.newTo = h.from+pre, h.to+pre, h.newFrom+pre, h.newTo+pre
		if l := len(hunks); l > 0 && hunks[l-1].to == h.from && hunks[l-1].newTo == h.newFrom {
			hunks[l-1].to, hunks[l-1].newTo = h.to, h.newTo
		} else {
			hunks = append(hunks, h)
		}
	}
	return hunks, true
}
