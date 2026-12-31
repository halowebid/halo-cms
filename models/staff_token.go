package models

const (
	StaffTokenInvite        = "invite"
	StaffTokenPasswordReset = "password_reset"
)

type StaffInvitation struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	RoleID    string `json:"roleId,omitempty"`
	ExpiresAt string `json:"expiresAt"`
	UsedAt    string `json:"usedAt,omitempty"`
	CreatedBy string `json:"createdBy"`
	CreatedAt string `json:"createdAt"`
}
