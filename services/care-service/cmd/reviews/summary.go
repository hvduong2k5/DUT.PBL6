package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/reviews"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

type topic struct {
	Title   string      `json:"title"`
	Detail  string      `json:"detail"`
	People  int         `json:"people"`
	Sources []uuid.UUID `json:"sources"`
}
type summarizer struct {
	mu              sync.Mutex
	cache           map[[32]byte][]topic
	busy            map[[32]byte]time.Time
	slots           chan struct{}
	endpoint, token string
}

func newSummarizer() *summarizer {
	if os.Getenv("REVIEW_AI_URL") == "" {
		return nil
	}
	return &summarizer{cache: map[[32]byte][]topic{}, busy: map[[32]byte]time.Time{}, slots: make(chan struct{}, 2), endpoint: env("REVIEW_AI_URL"), token: env("REVIEW_AI_TOKEN")}
}

type sample struct {
	Text   string `json:"text"`
	Person int    `json:"person"`
}

// Key results by exact public revisions, so an edit, hide or removal
// invalidates the summary before the next read, even during inference.
func (a *summarizer) get(ctx context.Context, tx pgx.Tx, product uuid.UUID, sku string) []topic {
	return a.window(ctx, tx, product, sku, "", 0)
}
func (a *summarizer) window(ctx context.Context, tx pgx.Tx, product uuid.UUID, sku, period string, offset int) []topic {
	empty := []topic{}
	var rows pgx.Rows
	var err error
	if period == "" {
		rows, err = tx.Query(ctx, `SELECT id,principal_id,comment,version FROM product_reviews WHERE visibility='PUBLIC' AND comment<>'' AND product_id=$1 AND ($2='' OR sku_code=$2) ORDER BY created_at DESC,id LIMIT 100`, product, sku)
	} else {
		rows, err = tx.Query(ctx, `WITH bounds AS (SELECT date_trunc($1::text,now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AS d,
 CASE $1 WHEN 'day' THEN interval '1 day' WHEN 'week' THEN interval '1 week' ELSE interval '1 month' END AS step)
 SELECT id,principal_id,comment,version FROM product_reviews,bounds
 WHERE visibility='PUBLIC' AND comment<>'' AND ($2='' OR sku_code=$2)
 AND created_at >= (d-step*$3::int) AT TIME ZONE 'Asia/Ho_Chi_Minh'
 AND created_at < (d-step*($3::int-1)) AT TIME ZONE 'Asia/Ho_Chi_Minh'
 ORDER BY created_at DESC,id LIMIT 100`, period, sku, offset)
	}
	if err != nil {
		return empty
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	people := map[uuid.UUID]int{}
	input := []sample{}
	versions := []int64{}
	for rows.Next() {
		var id, owner uuid.UUID
		var comment string
		var v int64
		if rows.Scan(&id, &owner, &comment, &v) != nil {
			return empty
		}
		if people[owner] == 0 {
			people[owner] = len(people) + 1
		}
		input = append(input, sample{comment, people[owner]})
		ids = append(ids, id)
		versions = append(versions, v)
	}
	if rows.Err() != nil || len(ids) < 10 || len(ids) > 100 || len(people) < 5 {
		return empty
	}
	state, _ := json.Marshal([]any{product, sku, ids, versions})
	key := sha256.Sum256(state)
	a.mu.Lock()
	defer a.mu.Unlock()
	if t, ok := a.cache[key]; ok {
		return t
	}
	if time.Since(a.busy[key]) < time.Minute {
		return empty
	}
	select {
	case a.slots <- struct{}{}:
	default:
		return empty
	}
	a.busy[key] = time.Now()
	go a.fetch(key, input, ids, len(people))
	return empty
}
func (a *summarizer) fetch(key [32]byte, input []sample, ids []uuid.UUID, people int) {
	defer func() { <-a.slots }()
	raw, _ := json.Marshal(input)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", a.endpoint+"/summary", bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", a.token)
	cli := http.Client{CheckRedirect: client.CheckRedirect}
	res, err := cli.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	var items []struct {
		Title, Detail string
		Sources       []int
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&items) != nil {
		return
	}
	output := []topic{}
	for _, item := range items {
		if len(item.Title) > 120 || len(item.Detail) > 400 || !reviews.ValidText(item.Title+item.Detail) {
			continue
		}
		seen := map[int]bool{}
		sources := []uuid.UUID{}
		for _, i := range item.Sources {
			if i < 0 || i >= len(input) {
				return
			}
			if !seen[input[i].Person] {
				seen[input[i].Person] = true
				sources = append(sources, ids[i])
			}
		}
		if len(seen) >= 3 && len(seen)*10 >= people {
			output = append(output, topic{item.Title, item.Detail, len(seen), sources})
		}
		if len(output) == 4 {
			break
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.cache) >= 512 {
		clear(a.cache)
	}
	if len(a.busy) >= 1024 {
		clear(a.busy)
	}
	a.cache[key] = output
}
