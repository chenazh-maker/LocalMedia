package main

import "localmedia/dedup"

type guiRequest struct {
	TargetLang                                                             string
	NFOFields                                                              []string
	NFO                                                                    *nfoSettings
	Languages                                                              languagePrefs
	checked                                                                *dedup.Report
	targets                                                                []*dedup.Entry
	Scope                                                                  string
	Solo, Ack                                                              bool
	Duration, SessionOnly, Authorized                                      bool
	scope                                                                  map[string]bool
	Op, Root, Source, Mode, Query, Text, Token, Suffix, Key, Value, Engine string
	Roots, Keys                                                            []string
	Online, Translate, Force, NoBackup, Confirm, Manual                    bool
	Edits                                                                  map[string]string
	Picks                                                                  map[string]int
}

type guiRow struct {
	TitleNotice                                                                                              string     `json:",omitempty"`
	NFOChanges                                                                                               []nfoDelta `json:",omitempty"`
	Gaps                                                                                                     bool       `json:",omitempty"`
	SubZH, SubEN, Plot                                                                                       string
	Candidates, Neighbors                                                                                    []string
	Multi, Independent, Confirmed, CanReview, CanBatch                                                       bool
	Pinned                                                                                                   string
	New                                                                                                      bool
	Key, ID, Name, Path, Detail, State, Reason, Target, Action, Old, Title, Original, Art, Sub, Group, Image string
	Can, Selected, Editable, Review                                                                          bool
	Pick                                                                                                     int
	Options                                                                                                  []guiOption
}
type guiOption struct {
	Index               int
	Name, Detail, Image string
	Disabled, Review    bool
}
type guiResult struct {
	Kind, Token, Message, Dir, Confirm, Error string
	Rows                                      []guiRow
	Data                                      any
}
type guiPlan struct {
	ReadSub func(guiRequest) (guiResult, error)
	View    guiResult
	// Commit is run once only after user confirmation. Keys = selected Keys in preview, Edits and Picks keyed by Key
	Commit func(guiRequest) (guiResult, error)
	// Optional re-preview when selected cover or title changes. Return updated preview and new commit closure.
	Revise func(guiRequest) (*guiPlan, error)
}
type guiEntry struct {
	Key string
	V   *dedup.Entry
}
