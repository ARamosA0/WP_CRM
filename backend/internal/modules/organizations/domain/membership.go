package domain

import "github.com/google/uuid"

// Role is what a user may do in an organization.
type Role string

// The roles. Their values are stored, so they must not change.
const (
	// RoleOwner sees everything, configures and assigns.
	RoleOwner Role = "owner"
	// RoleSeller attends their own customers and the unassigned ones.
	RoleSeller Role = "seller"
)

// Membership links a user to an organization with a role.
type Membership struct {
	OrganizationID, UserID uuid.UUID
	Role                   Role
	// Available is the seller's own "disponible" switch.
	Available bool
	// InRotation says whether the owner includes the user in the automatic
	// assignment of new sales.
	InRotation bool
}
