package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/reviews"
)

type product struct {
	ID       uuid.UUID `json:"product_id"`
	Slug     string    `json:"slug"`
	Name     string    `json:"name"`
	Variants []struct {
		SKU string `json:"sku_code"`
	} `json:"variants"`
}

type catalog struct {
	base     string
	mu       sync.RWMutex
	skus     map[string]string
	products map[uuid.UUID]string
}

var client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *catalog) get(ctx context.Context, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+"/api/v1/products"+path, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return domain.ErrNotFound
	}
	if res.StatusCode != 200 {
		return domain.ErrDependencyUnavailable
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(target)
}

// The discovery index supplies slugs only. Check current public D2C_WEB detail on each access.
func (c *catalog) refresh(ctx context.Context) error {
	skus := map[string]string{}
	products := map[uuid.UUID]string{}
	for page := 1; page <= 100; page++ {
		var list struct {
			Items []product
			Pages int `json:"total_pages"`
		}
		if err := c.get(ctx, fmt.Sprintf("?page=%d&page_size=20", page), &list); err != nil {
			return err
		}
		for _, p := range list.Items {
			if p.Slug == "" || p.ID == uuid.Nil {
				continue
			}
			var detail product
			if c.get(ctx, "/"+url.PathEscape(p.Slug), &detail) != nil || detail.ID != p.ID {
				continue
			}
			products[p.ID] = p.Slug
			for _, v := range detail.Variants {
				skus[v.SKU] = p.Slug
			}
		}
		if page >= list.Pages {
			break
		}
	}
	if len(skus) == 0 {
		return domain.ErrDependencyUnavailable
	}
	c.mu.Lock()
	c.skus, c.products = skus, products
	c.mu.Unlock()
	return nil
}
func (c *catalog) detail(ctx context.Context, id uuid.UUID, sku string) (product, error) {
	c.mu.RLock()
	slug := c.products[id]
	if id == uuid.Nil {
		slug = c.skus[sku]
	}
	c.mu.RUnlock()
	var p product
	if slug == "" {
		return p, domain.ErrNotFound
	}
	if err := c.get(ctx, "/"+url.PathEscape(slug), &p); err != nil {
		return p, err
	}
	if id != uuid.Nil && p.ID != id {
		return p, domain.ErrNotFound
	}
	for _, v := range p.Variants {
		if sku == "" || v.SKU == sku {
			return p, nil
		}
	}
	return p, domain.ErrNotFound
}
func (c *catalog) VariantBySKU(ctx context.Context, sku string) (reviews.Variant, error) {
	p, err := c.detail(ctx, uuid.Nil, sku)
	return reviews.Variant{ProductID: p.ID, SKU: sku}, err
}
func (c *catalog) IsListed(ctx context.Context, id uuid.UUID, sku string) (bool, error) {
	_, err := c.detail(ctx, id, sku)
	if err == domain.ErrNotFound {
		return false, nil
	}
	return err == nil, err
}
