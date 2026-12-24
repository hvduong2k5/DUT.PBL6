package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
	"github.com/omamx/care-service/internal/repository/postgres"
)

type linkCommand struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
	Code    string    `json:"code"`
}

// Reserve exactly one target before crossing the two Care databases. After an
// uncertain result any authorized staff member can resume the same operation.
func (s *server) link(ctx context.Context, actor uuid.UUID, key string, in linkCommand) (any, error) {
	if s.support == nil {
		return nil, domain.ErrDependencyUnavailable
	}
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if in.ID == uuid.Nil || in.Version < 1 || len(in.Code) > 40 {
		return nil, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var owner, order, line, ticket, creator uuid.UUID
	var sku, code, visibility string
	var version int64
	var existing, linked bool
	err = tx.QueryRow(ctx, `SELECT principal_id,order_id,order_line_id,sku_code,version,visibility FROM product_reviews WHERE id=$1 FOR UPDATE`, in.ID).Scan(&owner, &order, &line, &sku, &version, &visibility)
	if err != nil {
		return nil, err
	}
	var used bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM review_ticket_links WHERE actor_id=$1 AND command_key=$2 AND (review_id<>$3 OR review_version<>$4 OR CASE WHEN existing THEN ticket_code ELSE '' END<>$5))`, actor, key, in.ID, in.Version, in.Code).Scan(&used)
	if err != nil {
		return nil, err
	}
	if used {
		return nil, domain.ErrIdempotencyConflict
	}
	err = tx.QueryRow(ctx, `SELECT ticket_id,ticket_code,actor_id,existing,linked_at IS NOT NULL FROM review_ticket_links WHERE review_id=$1`, in.ID).Scan(&ticket, &code, &creator, &existing, &linked)
	if err == pgx.ErrNoRows {
		if version != in.Version || visibility != "PUBLIC" {
			return nil, domain.ErrConflict
		}
		creator = actor
		existing = in.Code != ""
		if existing {
			err = s.support.QueryRow(ctx, `SELECT id,code FROM support_tickets WHERE code=$1 AND customer_id=$2 AND order_id=$3`, in.Code, owner, order.String()).Scan(&ticket, &code)
			if err != nil {
				return nil, err
			}
		} else {
			lines, e := s.service.Orders.DeliveredLines(ctx, order, owner)
			if e != nil {
				return nil, e
			}
			verified := false
			for _, v := range lines {
				if v.ID == line && v.SKU == sku {
					verified = true
				}
			}
			if !verified {
				return nil, denied
			}
			ticket = idgen.New()
			code = idgen.TicketCode(ticket)
		}
		tag, e := tx.Exec(ctx, `INSERT INTO review_ticket_links(review_id,ticket_id,ticket_code,actor_id,review_version,command_key,existing) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, in.ID, ticket, code, creator, version, key, existing)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() != 1 {
			return nil, domain.ErrConflict
		}
	} else if err != nil {
		return nil, err
	} else if in.Code != "" && in.Code != code {
		return nil, domain.ErrConflict
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if !linked {
		var already bool
		err = s.support.QueryRow(ctx, `SELECT EXISTS(SELECT FROM support_tickets WHERE id=$1 AND customer_id=$2 AND order_id=$3 AND code=$4)`, ticket, owner, order.String(), code).Scan(&already)
		if err != nil {
			return nil, err
		}
		if !already {
			if existing {
				return nil, domain.ErrNotFound
			}
			now := time.Now().UTC()
			record := domain.CreateTicketRecord{
				Ticket:         domain.SupportTicket{ID: ticket, Code: code, CustomerID: owner, Subject: "Hỗ trợ sau đánh giá · " + sku, Category: domain.TicketCategoryProductQuality, Priority: domain.TicketPriorityNormal, Status: domain.TicketStatusNew, OrderID: order.String(), Version: 1, CreatedAt: now, UpdatedAt: now, FirstResponseDueAt: now.Add(4 * time.Hour), ResolutionDueAt: now.Add(48 * time.Hour)},
				FirstMessage:   domain.TicketMessage{ID: idgen.New(), TicketID: ticket, SenderID: creator, SenderType: "SYSTEM", Direction: "OUTBOUND", Content: "Gói Huế đã mở yêu cầu hỗ trợ từ đánh giá sản phẩm của bạn. Bạn có thể bổ sung thông tin tại đây.", CreatedAt: now},
				IdempotencyKey: "review-" + in.ID.String(), RequestHash: fmt.Sprintf("%x", sha256.Sum256(ticket[:])), IdempotencyExpiry: now.Add(24 * time.Hour)}
			_, _, e := postgres.NewTicketRepository(s.support, s.ticketTopic).Create(ctx, record)
			if e != nil {
				if s.support.QueryRow(ctx, "SELECT id FROM support_tickets WHERE id=$1 AND customer_id=$2 AND order_id=$3", ticket, owner, order.String()).Scan(&ticket) != nil {
					return nil, e
				}
			}
		}
		if _, err = s.db.Exec(ctx, `UPDATE review_ticket_links SET linked_at=COALESCE(linked_at,now()) WHERE review_id=$1`, in.ID); err != nil {
			return nil, err
		}
	}
	return data{"ticketId": ticket, "code": code}, nil
}
