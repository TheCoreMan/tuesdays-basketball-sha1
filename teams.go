package main

import "math/bits"

const (
	minPlayers  = 4
	maxTeamSize = 5
	maxPlayers  = 20
)

type teamPlayer struct {
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name"`
	Rank     int    `json:"rank,omitzero"`
	Guest    bool   `json:"guest"`
	Portrait *int   `json:"portrait,omitempty"`
}

type team struct {
	Players  []teamPlayer `json:"players"`
	Total    int          `json:"total,omitzero"`
	Strength string       `json:"strength,omitempty"`
}

const typicalGuestWeight = 6

// Team-builder lineups use broad, private weights throughout. Players with
// different ranks in the same band are indistinguishable even across requests.
func privateWeight(rank int) int {
	switch {
	case rank >= 8:
		return 9
	case rank >= 5:
		return 6
	default:
		return 3
	}
}

func (l *lineup) hideScores() {
	for _, teams := range [][]team{l.Teams, l.Queue} {
		for i := range teams {
			t := &teams[i]
			switch {
			case 2*t.Total >= 15*len(t.Players):
				t.Strength = "Strong squad"
			case 2*t.Total >= 9*len(t.Players):
				t.Strength = "Solid squad"
			default:
				t.Strength = "Steady squad"
			}
			t.Total = 0
			for j := range t.Players {
				t.Players[j].Rank = 0
			}
		}
	}
	for i := range l.Bench {
		l.Bench[i].Rank = 0
	}
}

type lineup struct {
	Teams    []team       `json:"teams"`
	Queue    []team       `json:"queue"`
	Bench    []teamPlayer `json:"bench"`
	TeamSize int          `json:"teamSize"`
	Court    string       `json:"court"`
}

// balance puts the earliest attendees on the court. With at most ten starters,
// checking every distinct split is cheap and guarantees the smallest power gap.
func balance(attendees []teamPlayer) lineup {
	if len(attendees) < minPlayers {
		return lineup{}
	}
	size := min(maxTeamSize, len(attendees)/2)
	active := attendees[:2*size]
	result := lineup{Teams: make([]team, 2), Queue: []team{}, TeamSize: size, Court: "half"}
	waiting := attendees[len(active):]
	for len(waiting) >= maxTeamSize {
		queued := team{Players: append([]teamPlayer{}, waiting[:maxTeamSize]...)}
		for _, p := range queued.Players {
			queued.Total += p.Rank
		}
		result.Queue = append(result.Queue, queued)
		waiting = waiting[maxTeamSize:]
	}
	result.Bench = append([]teamPlayer{}, waiting...)
	if size >= 4 {
		result.Court = "full"
	}
	total := 0
	for _, p := range active {
		total += p.Rank
	}
	bestMask, bestGap := 0, total+1
	// Keep the first player on Team 1 to skip mirror-image splits.
	for mask := 1; mask < 1<<len(active); mask += 2 {
		if bits.OnesCount(uint(mask)) != size {
			continue
		}
		score := 0
		for i, p := range active {
			if mask&(1<<i) != 0 {
				score += p.Rank
			}
		}
		if gap := abs(total - 2*score); gap < bestGap {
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
		result.Teams[index].Players = append(result.Teams[index].Players, p)
		result.Teams[index].Total += p.Rank
	}
	return result
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
