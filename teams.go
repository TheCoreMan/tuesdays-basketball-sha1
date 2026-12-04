package main

import (
	"math/bits"
	"sort"
)

const teamSize = 5

type teamPlayer struct {
	ID    int64  `json:"id,omitempty"`
	Name  string `json:"name"`
	Rank  int    `json:"rank"`
	Guest bool   `json:"guest"`
}

type team struct {
	Players []teamPlayer `json:"players"`
	Total   int          `json:"total"`
}

type lineup struct {
	Teams []team       `json:"teams"`
	Bench []teamPlayer `json:"bench"`
}

func balance(attendees []teamPlayer) lineup {
	n := len(attendees) / teamSize
	active := attendees[:n*teamSize]
	result := lineup{Teams: make([]team, n), Bench: append([]teamPlayer{}, attendees[len(active):]...)}
	switch n {
	case 0:
	case 1:
		for _, p := range active {
			result.Teams[0].add(p)
		}
	case 2:
		// For 5-on-5, exhaust all distinct splits and pick the smallest power gap.
		total := 0
		for _, p := range active {
			total += p.Rank
		}
		bestMask, bestGap := 0, total+1
		for mask := 1; mask < 1<<len(active); mask += 2 {
			if bits.OnesCount(uint(mask)) != teamSize {
				continue
			}
			score := 0
			for i, p := range active {
				if mask&(1<<i) != 0 {
					score += p.Rank
				}
			}
			gap := abs(total - 2*score)
			if gap < bestGap {
				bestMask, bestGap = mask, gap
			}
			if bestGap == total%2 {
				break
			}
		}
		for i, p := range active {
			index := 1
			if bestMask&(1<<i) != 0 {
				index = 0
			}
			result.Teams[index].add(p)
		}
	default:
		// For larger sessions, start with the highest-ranked players and assign each
		// to the weakest team with space. Then swap players until no single swap
		// reduces the variance of team totals.
		sorted := append([]teamPlayer{}, active...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Rank > sorted[j].Rank })
		for _, p := range sorted {
			next := -1
			for i, t := range result.Teams {
				if len(t.Players) < teamSize && (next < 0 || t.Total < result.Teams[next].Total) {
					next = i
				}
			}
			result.Teams[next].add(p)
		}
		for improve(result.Teams) {
		}
	}
	return result
}

func (t *team) add(p teamPlayer) { t.Players = append(t.Players, p); t.Total += p.Rank }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func improve(teams []team) bool {
	var ai, ap, bi, bp, delta, best int
	for i, a := range teams {
		for j := i + 1; j < len(teams); j++ {
			b := teams[j]
			for x, p := range a.Players {
				for y, q := range b.Players {
					d := q.Rank - p.Rank
					gain := -2 * d * (a.Total - b.Total + d)
					if gain > best {
						ai, ap, bi, bp, delta, best = i, x, j, y, d, gain
					}
				}
			}
		}
	}
	if best == 0 {
		return false
	}
	a, b := &teams[ai], &teams[bi]
	a.Players[ap], b.Players[bp] = b.Players[bp], a.Players[ap]
	a.Total += delta
	b.Total -= delta
	return true
}
