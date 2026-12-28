package main

import (
	"fmt"
	"sort"
)

// largest lists up to four programs with 400 MB or more, the largest first.
func largest(use map[string]uint64) []string {
	var names []string
	for n, b := range use {
		if b >= 400<<20 {
			names = append(names, n)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if use[names[i]] != use[names[j]] {
			return use[names[i]] > use[names[j]]
		}
		return names[i] < names[j]
	})
	names = names[:min(len(names), 4)]
	for i, n := range names {
		names[i] = fmt.Sprintf("%s: %.1f GB", n, float64(use[n])/(1<<30))
	}
	return names
}
