package main

import (
	"localmedia/dedup"
)

// Check all candidates, including compact, dotted and space-separated IDs,
// using the same recognition copy as the video scanner. Never pick a title
// solely because its number happens to be one of several in a name.
func subNameKey(name string) string {
	if len(name) > 4096 || subDemo.MatchString(name) {
		return ""
	}
	return dedup.MatchKey(dedup.ResolveName(name))
}
func subMatcher(id string) func(string) bool {
	key := dedup.MatchKey(id)
	return func(name string) bool {
		return key != "" && subNameKey(name) == key
	}
}
