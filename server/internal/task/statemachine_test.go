package task

import (
	"testing"
)

func TestTransitions(t *testing.T) {
	allowed := [][2]Status{{Metadata, Waiting}, {Waiting, Queued}, {Waiting, Streaming}, {Queued, Downloading}, {Downloading, Paused}, {Streaming, Waiting}, {Paused, Queued}, {Paused, Streaming}, {Downloading, Completed}, {Failed, Metadata}}
	for _, pair := range allowed {
		if !CanTransition(pair[0], pair[1]) {
			t.Errorf("rejected %v", pair)
		}
	}
	for _, pair := range [][2]Status{{Metadata, Downloading}, {Failed, Downloading}, {Waiting, Completed}, {Completed, Downloading}} {
		if CanTransition(pair[0], pair[1]) {
			t.Errorf("accepted %v", pair)
		}
	}
}
