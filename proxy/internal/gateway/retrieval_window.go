package gateway

import (
	"bytes"
	"encoding/json"
	"github.com/JuliusBrussee/caveman/proxy/providers"
)

// Reconstruct demand from this request alone. No global user history or
// cumulative counters: retrying the same turn cannot train the policy.
type retrievalWindow struct {
	requested map[string]bool
	hits      map[string]int
	classes   map[string]byte
}

func newRetrievalWindow(body []byte) *retrievalWindow {
	if !bytes.Contains(body, []byte("recovery_handle")) {
		return nil
	}
	var chat struct {
		Messages []struct {
			Role  string
			Calls []struct {
				Function struct {
					Name      string
					Arguments string
				}
			} `json:"tool_calls"`
		}
	}
	if json.Unmarshal(body, &chat) != nil {
		return nil
	}
	w := &retrievalWindow{requested: map[string]bool{}, hits: map[string]int{}, classes: map[string]byte{}}
	for _, msg := range chat.Messages {
		if msg.Role != "assistant" {
			continue
		}
		for _, call := range msg.Calls {
			f := call.Function
			if !providers.IsRecoveryToolName(f.Name) || len(f.Arguments) > 16384 {
				continue
			}
			var args struct {
				Handle string `json:"recovery_handle"`
			}
			if json.Unmarshal([]byte(f.Arguments), &args) == nil && len(args.Handle) > 0 && len(args.Handle) <= 256 {
				w.requested[args.Handle] = true
			}
		}
	}
	return w
}
func (w *retrievalWindow) observe(i int, b rewritableBlock, h string) {
	if w == nil || b.kind != "tool_result" || !w.requested[h] {
		return
	}
	if _, seen := w.hits[h]; !seen {
		w.hits[h] = i
		w.classes[h] = resultClass(b.content)
	}
}
func resultClass(b []byte) byte {
	if isEditSensitiveToolBody(b) {
		return 'c'
	}
	v := bytes.TrimSpace(b)
	if len(v) > 0 && (v[0] == '{' || v[0] == '[') && json.Valid(v) {
		return 'j'
	}
	return 't'
}

// Protect modest outputs after two distinct recoveries in the preceding
// twelve blocks. The rolling window cools automatically. Existing prefix
// decisions always win, even when the window changes.
func (w *retrievalWindow) protect(i int, b rewritableBlock) bool {
	if w == nil || b.kind != "tool_result" || len(b.content) > 32768 || len(w.hits) < 2 {
		return false
	}
	cls := resultClass(b.content)
	n := 0
	for h, j := range w.hits {
		if j < i && i-j <= 12 && w.classes[h] == cls {
			n++
			if n == 2 {
				return true
			}
		}
	}
	return false
}
