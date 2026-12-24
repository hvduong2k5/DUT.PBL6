package reviews

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type Action string

const (
	Edit    Action = "EDIT"
	Reply   Action = "REPLY"
	Hide    Action = "HIDE"
	Restore Action = "RESTORE"
)

type Change struct {
	ID      uuid.UUID
	Version int64
	Action  Action
	Stars   int
	Text    string
}

type Staff struct {
	Principal         uuid.UUID
	CanReplyGlobal    bool
	CanModerateGlobal bool
}

func (s Service) Edit(ctx context.Context, actor Author, key string, in Change) (Receipt, error) {
	if actor.Principal == uuid.Nil || !actor.CanReview {
		return Receipt{}, domain.ErrForbidden
	}
	if in.Action != Edit || in.Stars < 1 || in.Stars > 5 {
		return Receipt{}, domain.ErrInvalidArgument
	}
	return s.change(ctx, actor.Principal, key, in)
}

func (s Service) Respond(ctx context.Context, actor Staff, key string, in Change) (Receipt, error) {
	if actor.Principal == uuid.Nil {
		return Receipt{}, domain.ErrForbidden
	}
	switch in.Action {
	case Reply:
		if !actor.CanReplyGlobal {
			return Receipt{}, domain.ErrForbidden
		}
	case Hide, Restore:
		if !actor.CanModerateGlobal {
			return Receipt{}, domain.ErrForbidden
		}
	default:
		return Receipt{}, domain.ErrInvalidArgument
	}
	if in.Stars != 0 || strings.TrimSpace(in.Text) == "" {
		return Receipt{}, domain.ErrInvalidArgument
	}
	return s.change(ctx, actor.Principal, key, in)
}

func (s Service) change(ctx context.Context, actor uuid.UUID, key string, in Change) (Receipt, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.ID == uuid.Nil || in.Version < 1 || !keyPattern.MatchString(key) || !ValidText(in.Text) {
		return Receipt{}, domain.ErrInvalidArgument
	}
	if s.Store == nil {
		return Receipt{}, domain.ErrDependencyUnavailable
	}
	return s.Store.ChangeReview(ctx, actor, key, in)
}
