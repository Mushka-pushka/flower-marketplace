package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

const (
	maxAddressesPerUser = 20
	maxAddressName      = 100
	maxAddressText      = 255
	maxEntranceLength   = 10 // matches VARCHAR(10) in the database
	maxFloorLength      = 10
	maxIntercomLength   = 20
	maxAddressComment   = 255
)

// AddressService implements delivery addresses of a user.
type AddressService struct {
	addresses *repository.AddressRepository
}

// NewAddressService creates a new AddressService.
func NewAddressService(addresses *repository.AddressRepository) *AddressService {
	return &AddressService{addresses: addresses}
}

// Create saves a new address. The first address of a user becomes the default one.
func (s *AddressService) Create(ctx context.Context, userID uuid.UUID, req *models.CreateAddressRequest) (*models.DeliveryAddress, error) {
	address := &models.DeliveryAddress{ID: uuid.New(), UserID: userID, IsDefault: req.IsDefault}
	if err := fillAddress(address, req.Name, req.Address, req.Entrance, req.Floor, req.Intercom, req.Comment); err != nil {
		return nil, err
	}

	existing, err := s.addresses.GetAddressesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= maxAddressesPerUser {
		return nil, invalidInput("too many saved addresses")
	}
	if len(existing) == 0 {
		address.IsDefault = true
	}

	now := time.Now()
	address.CreatedAt, address.UpdatedAt = now, now
	if err := s.addresses.CreateAddress(ctx, address); err != nil {
		return nil, err
	}
	return address, nil
}

// List returns the user's addresses, the default one first.
func (s *AddressService) List(ctx context.Context, userID uuid.UUID) ([]models.DeliveryAddress, error) {
	return s.addresses.GetAddressesByUserID(ctx, userID)
}

// Update replaces all fields of the user's address.
func (s *AddressService) Update(ctx context.Context, userID, id uuid.UUID, req *models.UpdateAddressRequest) (*models.DeliveryAddress, error) {
	address := &models.DeliveryAddress{ID: id, UserID: userID, IsDefault: req.IsDefault, UpdatedAt: time.Now()}
	if err := fillAddress(address, req.Name, req.Address, req.Entrance, req.Floor, req.Intercom, req.Comment); err != nil {
		return nil, err
	}
	if err := s.addresses.UpdateAddress(ctx, address); err != nil {
		return nil, err
	}
	return s.addresses.GetAddressByID(ctx, userID, id)
}

// Delete removes the user's address.
func (s *AddressService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.addresses.DeleteAddress(ctx, userID, id)
}

// SetDefault makes the user's address the default one.
func (s *AddressService) SetDefault(ctx context.Context, userID, id uuid.UUID) error {
	return s.addresses.SetDefaultAddress(ctx, userID, id)
}

// fillAddress validates the editable fields and stores them in the address.
func fillAddress(a *models.DeliveryAddress, name, address, entrance, floor, intercom, comment string) error {
	var err error
	if a.Name, err = requireText("name", name, maxAddressName); err != nil {
		return err
	}
	if a.Address, err = requireText("address", address, maxAddressText); err != nil {
		return err
	}
	if a.Entrance, err = limitText("entrance", entrance, maxEntranceLength); err != nil {
		return err
	}
	if a.Floor, err = limitText("floor", floor, maxFloorLength); err != nil {
		return err
	}
	if a.Intercom, err = limitText("intercom", intercom, maxIntercomLength); err != nil {
		return err
	}
	a.Comment, err = limitText("comment", comment, maxAddressComment)
	return err
}
