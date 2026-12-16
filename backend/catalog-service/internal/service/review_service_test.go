package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

type fakeReviews struct {
	purchaseErr error
	createErr   error
	listErr     error
	updateErr   error
	deleteErr   error
	replyErr    error
	detailsErr  error
	productID   uuid.UUID

	created  *models.Review
	statuses []string
	orderArg *uuid.UUID
	limit    int
	offset   int
	reply    string
}

func (f *fakeReviews) CreateReview(_ context.Context, r *models.Review) error {
	f.created = r
	return f.createErr
}

func (f *fakeReviews) GetReviewsByProductID(_ context.Context, _ uuid.UUID, limit, offset int) ([]models.ReviewWithUser, error) {
	f.limit, f.offset = limit, offset
	return []models.ReviewWithUser{{}}, f.listErr
}

func (f *fakeReviews) GetReviewsByUserID(context.Context, uuid.UUID) ([]models.ReviewWithUser, error) {
	return []models.ReviewWithUser{{}, {}}, f.listErr
}

func (f *fakeReviews) GetReviewsByShopID(_ context.Context, _ uuid.UUID, limit, offset int) ([]models.ReviewWithUser, int64, error) {
	f.limit, f.offset = limit, offset
	return []models.ReviewWithUser{{}}, 42, f.listErr
}

func (f *fakeReviews) GetReviewWithDetails(context.Context, uuid.UUID) (*models.ReviewWithUser, error) {
	if f.detailsErr != nil {
		return nil, f.detailsErr
	}
	return &models.ReviewWithUser{}, nil
}

func (f *fakeReviews) UpdateReview(context.Context, uuid.UUID, uuid.UUID, int, string) (uuid.UUID, error) {
	return f.productID, f.updateErr
}

func (f *fakeReviews) DeleteReview(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return f.productID, f.deleteErr
}

func (f *fakeReviews) SetReply(_ context.Context, _, _ uuid.UUID, text string) error {
	f.reply = text
	return f.replyErr
}

func (f *fakeReviews) DeleteReply(context.Context, uuid.UUID, uuid.UUID) error { return f.replyErr }

func (f *fakeReviews) FindPurchaseOrder(_ context.Context, _, _ uuid.UUID, orderID *uuid.UUID, statuses []string) (uuid.UUID, error) {
	f.orderArg, f.statuses = orderID, statuses
	return uuid.New(), f.purchaseErr
}

func newReviewEnv() (*ReviewService, *fakeReviews, *fakeProducts) {
	reviews := &fakeReviews{productID: uuid.New()}
	products := &fakeProducts{shop: uuid.New(), product: &models.Product{ID: uuid.New()}}
	return NewReviewService(reviews, products), reviews, products
}

func TestCreateReview(t *testing.T) {
	ctx := context.Background()
	user, product := uuid.New(), uuid.New()

	t.Run("success", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		order := uuid.New()
		got, err := svc.CreateReview(ctx, user, product, &models.CreateReviewRequest{Rating: 5, Comment: " Супер ", OrderID: &order})
		if err != nil || got == nil {
			t.Fatalf("got %v %v", got, err)
		}
		r := reviews.created
		if r.Rating != 5 || r.Comment != "Супер" || r.UserID != user || r.ProductID != product || !r.IsApproved || r.OrderID == nil {
			t.Fatalf("unexpected review: %+v", r)
		}
		if reviews.orderArg == nil || *reviews.orderArg != order || len(reviews.statuses) != len(reviewableOrderStatuses) {
			t.Fatalf("purchase lookup: %v %v", reviews.orderArg, reviews.statuses)
		}
		if len(products.recalculated) != 1 || products.recalculated[0] != product {
			t.Fatalf("recalculated %v", products.recalculated)
		}
	})

	t.Run("a failed rating recalculation does not fail the review", func(t *testing.T) {
		svc, _, products := newReviewEnv()
		products.recalc = func(context.Context, uuid.UUID) error { return errBoom }
		if _, err := svc.CreateReview(ctx, user, product, &models.CreateReviewRequest{Rating: 4, Comment: "ok"}); err != nil {
			t.Fatalf("got %v", err)
		}
	})

	tests := []struct {
		name  string
		setup func(r *fakeReviews, p *fakeProducts)
		req   models.CreateReviewRequest
		want  error
	}{
		{"rating too low", nil, models.CreateReviewRequest{Rating: 0, Comment: "ok"}, ErrInvalidInput},
		{"rating too high", nil, models.CreateReviewRequest{Rating: 6, Comment: "ok"}, ErrInvalidInput},
		{"empty comment", nil, models.CreateReviewRequest{Rating: 5, Comment: " "}, ErrInvalidInput},
		{"comment too long", nil, models.CreateReviewRequest{Rating: 5, Comment: strings.Repeat("я", maxReviewLength+1)}, ErrInvalidInput},
		{"product not found", func(_ *fakeReviews, p *fakeProducts) { p.product = nil }, models.CreateReviewRequest{Rating: 5, Comment: "ok"}, ErrProductNotFound},
		{"no purchase", func(r *fakeReviews, _ *fakeProducts) { r.purchaseErr = repository.ErrPurchaseNotFound }, models.CreateReviewRequest{Rating: 5, Comment: "ok"}, ErrNoPurchase},
		{"purchase lookup failure", func(r *fakeReviews, _ *fakeProducts) { r.purchaseErr = errBoom }, models.CreateReviewRequest{Rating: 5, Comment: "ok"}, errBoom},
		{"already reviewed", func(r *fakeReviews, _ *fakeProducts) { r.createErr = repository.ErrReviewExists }, models.CreateReviewRequest{Rating: 5, Comment: "ok"}, ErrReviewExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, reviews, products := newReviewEnv()
			if tt.setup != nil {
				tt.setup(reviews, products)
			}
			req := tt.req
			if _, err := svc.CreateReview(ctx, user, product, &req); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if len(products.recalculated) != 0 {
				t.Fatal("the rating must not change")
			}
		})
	}
}

func TestListReviews(t *testing.T) {
	ctx := context.Background()

	t.Run("product reviews use normalized paging", func(t *testing.T) {
		svc, reviews, _ := newReviewEnv()
		if _, err := svc.ListProductReviews(ctx, uuid.New(), 0, -5); err != nil || reviews.limit != defaultReviewsLimit || reviews.offset != 0 {
			t.Fatalf("got %v %d %d", err, reviews.limit, reviews.offset)
		}
		if _, err := svc.ListProductReviews(ctx, uuid.New(), 1000, 10); err != nil || reviews.limit != maxReviewsLimit || reviews.offset != 10 {
			t.Fatalf("got %v %d %d", err, reviews.limit, reviews.offset)
		}
	})

	t.Run("my reviews", func(t *testing.T) {
		svc, reviews, _ := newReviewEnv()
		if got, err := svc.ListMyReviews(ctx, uuid.New()); err != nil || len(got) != 2 {
			t.Fatalf("got %v %v", got, err)
		}
		reviews.listErr = errBoom
		if _, err := svc.ListMyReviews(ctx, uuid.New()); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("shop reviews", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		got, total, err := svc.ListShopReviews(ctx, uuid.New(), 500, -1)
		if err != nil || len(got) != 1 || total != 42 || reviews.limit != maxReviewsLimit || reviews.offset != 0 {
			t.Fatalf("got %v %d %v", got, total, err)
		}
		products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		if _, _, err := svc.ListShopReviews(ctx, uuid.New(), 10, 0); !errors.Is(err, ErrShopNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("exported paging helper", func(t *testing.T) {
		if limit, offset := NormalizeReviewPage(0, -1); limit != defaultReviewsLimit || offset != 0 {
			t.Fatalf("got %d %d", limit, offset)
		}
	})
}

func TestUpdateAndDeleteReview(t *testing.T) {
	ctx := context.Background()
	user, review := uuid.New(), uuid.New()

	t.Run("update recalculates the rating", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		got, err := svc.UpdateReview(ctx, user, review, &models.UpdateReviewRequest{Rating: 3, Comment: " ok "})
		if err != nil || got == nil || len(products.recalculated) != 1 || products.recalculated[0] != reviews.productID {
			t.Fatalf("got %v %v, recalculated %v", got, err, products.recalculated)
		}
	})

	t.Run("update validation and storage errors", func(t *testing.T) {
		svc, reviews, _ := newReviewEnv()
		if _, err := svc.UpdateReview(ctx, user, review, &models.UpdateReviewRequest{Rating: 9, Comment: "ok"}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("rating: %v", err)
		}
		if _, err := svc.UpdateReview(ctx, user, review, &models.UpdateReviewRequest{Rating: 5, Comment: ""}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("comment: %v", err)
		}
		reviews.updateErr = repository.ErrReviewNotFound
		if _, err := svc.UpdateReview(ctx, user, review, &models.UpdateReviewRequest{Rating: 5, Comment: "ok"}); !errors.Is(err, ErrReviewNotFound) {
			t.Fatalf("storage: %v", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		if err := svc.DeleteReview(ctx, user, review); err != nil || len(products.recalculated) != 1 {
			t.Fatalf("got %v", err)
		}
		reviews.deleteErr = errBoom
		if err := svc.DeleteReview(ctx, user, review); !errors.Is(err, errBoom) || len(products.recalculated) != 1 {
			t.Fatalf("got %v", err)
		}
	})
}

func TestReplies(t *testing.T) {
	ctx := context.Background()
	seller, review := uuid.New(), uuid.New()

	t.Run("set reply", func(t *testing.T) {
		svc, reviews, _ := newReviewEnv()
		if got, err := svc.SetReply(ctx, seller, review, " Спасибо! "); err != nil || got == nil || reviews.reply != "Спасибо!" {
			t.Fatalf("got %v %v %q", got, err, reviews.reply)
		}
	})

	t.Run("set reply errors", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		for _, text := range []string{"", strings.Repeat("я", maxReplyLength+1)} {
			if _, err := svc.SetReply(ctx, seller, review, text); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("text %d chars: %v", len(text), err)
			}
		}
		reviews.replyErr = repository.ErrReviewNotFound
		if _, err := svc.SetReply(ctx, seller, review, "ok"); !errors.Is(err, ErrReviewNotFound) {
			t.Fatalf("storage: %v", err)
		}
		products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, errBoom }
		if _, err := svc.SetReply(ctx, seller, review, "ok"); !errors.Is(err, errBoom) {
			t.Fatalf("shop: %v", err)
		}
	})

	t.Run("delete reply", func(t *testing.T) {
		svc, reviews, products := newReviewEnv()
		if err := svc.DeleteReply(ctx, seller, review); err != nil {
			t.Fatalf("got %v", err)
		}
		reviews.replyErr = errBoom
		if err := svc.DeleteReply(ctx, seller, review); !errors.Is(err, errBoom) {
			t.Fatalf("storage: %v", err)
		}
		products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		if err := svc.DeleteReply(ctx, seller, review); !errors.Is(err, ErrShopNotFound) {
			t.Fatalf("shop: %v", err)
		}
	})
}
