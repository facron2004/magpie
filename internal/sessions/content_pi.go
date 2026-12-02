package sessions

import (
	"encoding/json"
	"strings"
)

// piContent is what was said in a Pi call, Step Code's included: the lines
// from where the call was asked — after the reply before it — to where its
// own reply ended, as Pi writes them (message entries' parts, piParts).
// What a tool said is an input part of the call that ran it, as in Claude
// Code's content; a compaction's or a branch summary's own line says what
// the model was given in its place.
func piContent(c Call, add func(input bool, p Part) bool) error {
	if c.File == "" {
		return errNoPlace
	}
	more := true
	_, err := scanAt(c.File, c.From, nil, func(b []byte, start, end int64) bool {
		if start >= c.To {
			return false
		}
		var e piEntry
		if json.Unmarshal(b, &e) != nil {
			return true
		}
		if e.Type != "message" && e.Type != "compaction" && e.Type != "branch_summary" {
			return true
		}
		// a retry or a branch left another reply in the range: this call's
		// is the one its message names (piCall's Msg), as in Claude's
		if e.Type == "message" && e.Message != nil && e.Message.Role == "assistant" &&
			c.Msg != "" && !strings.HasPrefix(c.Msg, c.Agent+":"+e.ID+":") {
			return true
		}
		for _, p := range piParts(e) {
			if p.Role == "assistant" && e.Message != nil {
				p.Model = e.Message.Model
			}
			more = add(p.Role != "assistant", p) && more
		}
		return more
	})
	return err
}
