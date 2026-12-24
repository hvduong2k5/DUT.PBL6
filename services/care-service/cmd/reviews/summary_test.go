package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestSummaryRequestAndDistinctEvidence(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/summary" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Internal-Token") != "test" {
			t.Error("invalid summary request")
			w.WriteHeader(422)
			return
		}
		_, _ = w.Write([]byte(`[{"title":"Mè đen","detail":"hơi đắng","sources":[0,1,2,3]},{"title":"Ít người","detail":"không đủ","sources":[0,1,2]}]`))
	}))
	defer api.Close()
	t.Setenv("REVIEW_AI_URL", api.URL)
	t.Setenv("REVIEW_AI_TOKEN", "test")
	a := newSummarizer()
	a.slots <- struct{}{}
	key := [32]byte{1}
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	a.fetch(key, []sample{{"a", 1}, {"b", 1}, {"c", 2}, {"d", 3}}, ids, 5)
	topics := a.cache[key]
	if len(topics) != 1 || topics[0].Title != "Mè đen" || topics[0].People != 3 || len(topics[0].Sources) != 3 {
		t.Fatal("expected one topic with three independent authors")
	}
}
