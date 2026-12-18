package gateway

import (
	"bytes"
	"testing"
)

func TestRetrievalWindow(t *testing.T) {
	body := []byte(`{"messages":[{"role":"assistant","tool_calls":[{"function":{"name":"caveman_caveman_retrieve","arguments":"{\"recovery_handle\":\"a\"}"}},{"function":{"name":"caveman_retrieve","arguments":"{\"recovery_handle\":\"b\",\"query\":\"needle\"}"}}]},{"role":"user","tool_calls":[{"function":{"name":"caveman_retrieve","arguments":"{\"recovery_handle\":\"c\"}"}}]}]}`)
	w := newRetrievalWindow(body)
	b := rewritableBlock{kind: "tool_result", content: []byte("example text")}
	w.observe(0, b, "a")
	w.observe(1, b, "a")
	w.observe(2, b, "c")
	if w.protect(3, b) {
		t.Fatal("duplicate or user content counted")
	}
	w.observe(3, b, "b")
	if !w.protect(4, b) || w.protect(13, b) || w.protect(3, b) {
		t.Fatal("window boundaries")
	}
	for _, other := range []rewritableBlock{{kind: "history", content: b.content}, {kind: "tool_result", content: []byte(`{"x":1}`)}, {kind: "tool_result", content: bytes.Repeat([]byte("x"), 32769)}} {
		if w.protect(4, other) {
			t.Fatal("scope")
		}
	}
	if newRetrievalWindow(nil).protect(4, b) || newRetrievalWindow([]byte("recovery_handle")).protect(4, b) {
		t.Fatal("malformed history")
	}
}
