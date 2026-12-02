package router

import (
	"math/rand/v2"
	"sort"
)

type acquiredNode struct {
	node    ProviderNode
	isProbe bool
}

// selectBucketedCandidates groups nodes by priority ascending and returns a weighted-shuffled ordering per bucket.
func selectOrderedNodes(nodes []ProviderNode, excluded map[string]bool) []ProviderNode {
	filtered := make([]ProviderNode, 0, len(nodes))
	for _, n := range nodes {
		if excluded[n.ID] || !n.Enabled {
			continue
		}
		filtered = append(filtered, n)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].Priority < filtered[j].Priority
	})

	ordered := make([]ProviderNode, 0, len(filtered))
	for i := 0; i < len(filtered); {
		j := i + 1
		for j < len(filtered) && filtered[j].Priority == filtered[i].Priority {
			j++
		}
		bucket := weightedShuffle(filtered[i:j])
		ordered = append(ordered, bucket...)
		i = j
	}
	return ordered
}

func weightedShuffle(bucket []ProviderNode) []ProviderNode {
	if len(bucket) <= 1 {
		out := make([]ProviderNode, len(bucket))
		copy(out, bucket)
		return out
	}
	remaining := make([]ProviderNode, len(bucket))
	copy(remaining, bucket)
	out := make([]ProviderNode, 0, len(bucket))
	for len(remaining) > 0 {
		idx := pickWeightedIndex(remaining)
		out = append(out, remaining[idx])
		remaining = append(remaining[:idx], remaining[idx+1:]...)
	}
	return out
}

func pickWeightedIndex(nodes []ProviderNode) int {
	total := 0
	for _, n := range nodes {
		w := n.Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	r := rand.IntN(total)
	acc := 0
	for i, n := range nodes {
		w := n.Weight
		if w <= 0 {
			w = 1
		}
		acc += w
		if r < acc {
			return i
		}
	}
	return 0
}
