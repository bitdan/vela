package domain

import "time"

// CommitLogSnapshot fixes the reachable commit set and labels for every page.
// Tips contain commit OIDs, never mutable ref names. Treat snapshots as immutable.
type CommitLogSnapshot struct {
	Tips        []string
	Refs        map[string][]string
	Boundary    string
	Text        CommitLogTextFilter
	Authors     []CommitLogUser
	After       time.Time
	Before      time.Time
	Paths       []string
	ExcludeTip  string
	FirstParent bool
}

// CommitLogUser identifies an exact Git author name and email pair.
type CommitLogUser struct {
	Name, Email string
}

// CommitLogFilterData is queried from the complete frozen history, rather than
// inferred from the commits that happen to be visible in the UI.
type CommitLogFilterData struct {
	CurrentUser CommitLogUser
	Users       []CommitLogUser
	Paths       []string
}

// CommitLogTextFilter is applied to the frozen walk before page offsets.
type CommitLogTextFilter struct {
	Text                       string
	Regex, MatchCase, HashOnly bool
}

type CommitLogPage struct {
	Commits []Commit
	HasMore bool
}

// ReconnectCommitLog rebuilds loaded graph edges after appending a page. Original
// parent OIDs remain available even when their commits have not been loaded yet.
// The caller owns the slice and must not mutate it concurrently with a reader.
func ReconnectCommitLog(commits []Commit) {
	indices := make(map[string]int, len(commits))
	for i := range commits {
		indices[commits[i].Hash] = i
		commits[i].Parents = nil
	}
	for i := range commits {
		for _, hash := range commits[i].ParentHashes {
			if parent, ok := indices[hash]; ok && parent > i {
				commits[i].Parents = append(commits[i].Parents, parent)
			}
		}
	}
	var lanes []int
	pending := make(map[int]int)
	reserve := func(target int) int {
		for i, value := range lanes {
			if value == -1 {
				lanes[i] = target
				return i
			}
		}
		lanes = append(lanes, target)
		return len(lanes) - 1
	}
	for i := range commits {
		lane, ok := pending[i]
		if !ok {
			lane = reserve(i)
		}
		commits[i].Lane = lane
		lanes[lane] = -1
		delete(pending, i)
		for _, parent := range commits[i].Parents {
			if _, ok := pending[parent]; !ok {
				pending[parent] = reserve(parent)
			}
		}
	}
}
