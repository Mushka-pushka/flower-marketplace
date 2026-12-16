package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

type fakeAddresses struct {
	existing  []models.DeliveryAddress
	listErr   error
	createErr error
	updateErr error
	getErr    error
	deleteErr error
	defaultEr error

	created *models.DeliveryAddress
	updated *models.DeliveryAddress
}

func (f *fakeAddresses) CreateAddress(_ context.Context, a *models.DeliveryAddress) error {
	f.created = a
	return f.createErr
}

func (f *fakeAddresses) GetAddressesByUserID(context.Context, uuid.UUID) ([]models.DeliveryAddress, error) {
	return f.existing, f.listErr
}

func (f *fakeAddresses) GetAddressByID(_ context.Context, _, id uuid.UUID) (*models.DeliveryAddress, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return &models.DeliveryAddress{ID: id, Name: "from storage"}, nil
}

func (f *fakeAddresses) UpdateAddress(_ context.Context, a *models.DeliveryAddress) error {
	f.updated = a
	return f.updateErr
}

func (f *fakeAddresses) DeleteAddress(context.Context, uuid.UUID, uuid.UUID) error {
	return f.deleteErr
}
func (f *fakeAddresses) SetDefaultAddress(context.Context, uuid.UUID, uuid.UUID) error {
	return f.defaultEr
}

func validCreateAddress() *models.CreateAddressRequest {
	return &models.CreateAddressRequest{
		Name: " Дом ", Address: "ул. Ленина, 1", Entrance: "2", Floor: "3", Intercom: "45", Comment: "позвоните",
	}
}

func validUpdateAddress() *models.UpdateAddressRequest {
	return &models.UpdateAddressRequest{
		Name: "Работа", Address: "пр. Мира, 5", Entrance: "1", Floor: "7", Intercom: "12", Comment: "",
	}
}

func TestAddressService_Create(t *testing.T) {
	ctx := context.Background()
	user := uuid.New()

	t.Run("the first address becomes the default", func(t *testing.T) {
		repo := &fakeAddresses{}
		got, err := NewAddressService(repo).Create(ctx, user, validCreateAddress())
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if !got.IsDefault || got.UserID != user || got.Name != "Дом" || got.ID == uuid.Nil || got.CreatedAt.IsZero() || !got.CreatedAt.Equal(got.UpdatedAt) {
			t.Fatalf("unexpected address: %+v", got)
		}
		if repo.created != got {
			t.Fatal("the saved address must be returned")
		}
	})

	t.Run("later addresses keep the requested flag", func(t *testing.T) {
		repo := &fakeAddresses{existing: make([]models.DeliveryAddress, 2)}
		got, err := NewAddressService(repo).Create(ctx, user, validCreateAddress())
		if err != nil || got.IsDefault {
			t.Fatalf("got %+v %v", got, err)
		}

		req := validCreateAddress()
		req.IsDefault = true
		got, err = NewAddressService(repo).Create(ctx, user, req)
		if err != nil || !got.IsDefault {
			t.Fatalf("got %+v %v", got, err)
		}
	})

	t.Run("the limit of addresses", func(t *testing.T) {
		repo := &fakeAddresses{existing: make([]models.DeliveryAddress, maxAddressesPerUser)}
		_, err := NewAddressService(repo).Create(ctx, user, validCreateAddress())
		if !errors.Is(err, ErrInvalidInput) || repo.created != nil {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("storage errors", func(t *testing.T) {
		if _, err := NewAddressService(&fakeAddresses{listErr: errBoom}).Create(ctx, user, validCreateAddress()); !errors.Is(err, errBoom) {
			t.Fatalf("list: %v", err)
		}
		if _, err := NewAddressService(&fakeAddresses{createErr: errBoom}).Create(ctx, user, validCreateAddress()); !errors.Is(err, errBoom) {
			t.Fatalf("create: %v", err)
		}
	})
}

func TestAddressService_Validation(t *testing.T) {
	ctx := context.Background()
	tooLong := func(n int) string { return strings.Repeat("я", n+1) }

	tests := []struct {
		name   string
		mutate func(name, address, entrance, floor, intercom, comment *string)
	}{
		{"empty name", func(n, _, _, _, _, _ *string) { *n = "  " }},
		{"name too long", func(n, _, _, _, _, _ *string) { *n = tooLong(maxAddressName) }},
		{"empty address", func(_, a, _, _, _, _ *string) { *a = "" }},
		{"address too long", func(_, a, _, _, _, _ *string) { *a = tooLong(maxAddressText) }},
		{"entrance too long", func(_, _, e, _, _, _ *string) { *e = tooLong(maxEntranceLength) }},
		{"floor too long", func(_, _, _, f, _, _ *string) { *f = tooLong(maxFloorLength) }},
		{"intercom too long", func(_, _, _, _, i, _ *string) { *i = tooLong(maxIntercomLength) }},
		{"comment too long", func(_, _, _, _, _, c *string) { *c = tooLong(maxAddressComment) }},
	}
	for _, tt := range tests {
		t.Run("create/"+tt.name, func(t *testing.T) {
			req := validCreateAddress()
			tt.mutate(&req.Name, &req.Address, &req.Entrance, &req.Floor, &req.Intercom, &req.Comment)
			repo := &fakeAddresses{}
			if _, err := NewAddressService(repo).Create(ctx, uuid.New(), req); !errors.Is(err, ErrInvalidInput) || repo.created != nil {
				t.Fatalf("got %v", err)
			}
		})
		t.Run("update/"+tt.name, func(t *testing.T) {
			req := validUpdateAddress()
			tt.mutate(&req.Name, &req.Address, &req.Entrance, &req.Floor, &req.Intercom, &req.Comment)
			repo := &fakeAddresses{}
			if _, err := NewAddressService(repo).Update(ctx, uuid.New(), uuid.New(), req); !errors.Is(err, ErrInvalidInput) || repo.updated != nil {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestAddressService_Update(t *testing.T) {
	ctx := context.Background()
	user, id := uuid.New(), uuid.New()

	t.Run("returns the stored address", func(t *testing.T) {
		repo := &fakeAddresses{}
		got, err := NewAddressService(repo).Update(ctx, user, id, validUpdateAddress())
		if err != nil || got.ID != id || got.Name != "from storage" {
			t.Fatalf("got %+v %v", got, err)
		}
		if repo.updated == nil || repo.updated.UserID != user || repo.updated.ID != id || repo.updated.Name != "Работа" || repo.updated.UpdatedAt.IsZero() {
			t.Fatalf("saved: %+v", repo.updated)
		}
	})

	t.Run("storage errors", func(t *testing.T) {
		if _, err := NewAddressService(&fakeAddresses{updateErr: errBoom}).Update(ctx, user, id, validUpdateAddress()); !errors.Is(err, errBoom) {
			t.Fatalf("update: %v", err)
		}
		if _, err := NewAddressService(&fakeAddresses{getErr: errBoom}).Update(ctx, user, id, validUpdateAddress()); !errors.Is(err, errBoom) {
			t.Fatalf("get: %v", err)
		}
	})
}

func TestAddressService_ListDeleteSetDefault(t *testing.T) {
	ctx := context.Background()
	user, id := uuid.New(), uuid.New()

	svc := NewAddressService(&fakeAddresses{existing: make([]models.DeliveryAddress, 3)})
	if list, err := svc.List(ctx, user); err != nil || len(list) != 3 {
		t.Fatalf("List: %v %v", list, err)
	}
	if err := svc.Delete(ctx, user, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := svc.SetDefault(ctx, user, id); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	failing := NewAddressService(&fakeAddresses{listErr: errBoom, deleteErr: errBoom, defaultEr: errBoom})
	if _, err := failing.List(ctx, user); !errors.Is(err, errBoom) {
		t.Fatalf("List: %v", err)
	}
	if err := failing.Delete(ctx, user, id); !errors.Is(err, errBoom) {
		t.Fatalf("Delete: %v", err)
	}
	if err := failing.SetDefault(ctx, user, id); !errors.Is(err, errBoom) {
		t.Fatalf("SetDefault: %v", err)
	}
}
