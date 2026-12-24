package models

import "time"

type AdminType string

const (
	AdminTypeSuperAdmin        AdminType = "super_admin"
	AdminTypeGRETrainingAdmin  AdminType = "gre_training_admin"
	AdminTypeTestTrainingAdmin AdminType = "test_training_admin"
)

type PlatformAccess struct {
	GRE          bool `json:"gre" bson:"gre"`
	TestTraining bool `json:"testTraining" bson:"testTraining"`
}

type AdminPermissions struct {
	StorageManagement bool `json:"storageManagement" bson:"storageManagement"`
}

type User struct {
	ID                      string           `json:"id" bson:"_id,omitempty"`
	Name                    string           `json:"name" bson:"name"`
	Email                   string           `json:"email" bson:"email"`
	Password                string           `json:"-" bson:"password"`
	Role                    string           `json:"role" bson:"role"`
	AdminType               AdminType        `json:"adminType,omitempty" bson:"adminType,omitempty"`
	PlatformAccess          PlatformAccess   `json:"platformAccess,omitempty" bson:"platformAccess,omitempty"`
	Permissions             AdminPermissions `json:"permissions,omitempty" bson:"permissions,omitempty"`
	IsActive                bool             `json:"isActive" bson:"isActive,omitempty"`
	AuthVersion             int64            `json:"-" bson:"authVersion,omitempty"`
	RequirePasswordReset    bool             `json:"requirePasswordReset,omitempty" bson:"requirePasswordReset,omitempty"`
	CreatedBy               string           `json:"createdBy,omitempty" bson:"createdBy,omitempty"`
	UpdatedBy               string           `json:"updatedBy,omitempty" bson:"updatedBy,omitempty"`
	DateOfBirth             time.Time        `json:"date_of_birth" bson:"date_of_birth"`
	Age                     int              `json:"age" bson:"age"`
	StudentType             string           `json:"student_type" bson:"student_type"`
	Country                 string           `json:"country" bson:"country"`
	Phone                   string           `json:"phone" bson:"phone"`
	GREAccess               bool             `json:"gre_access" bson:"gre_access"`
	IELTSAccess             bool             `json:"ielts_access" bson:"ielts_access"`
	ToeflAccess             bool             `json:"toefl_access" bson:"toefl_access"`
	IsVerified              bool             `json:"is_verified" bson:"is_verified"`
	VerificationToken       string           `json:"-" bson:"verification_token"`
	VerificationTokenExpiry time.Time        `json:"-" bson:"verification_token_expiry"`
	ResetToken              string           `json:"-" bson:"reset_token"`
	ResetTokenExpiry        time.Time        `json:"-" bson:"reset_token_expiry"`
	CreatedAt               time.Time        `json:"created_at" bson:"created_at"`
	UpdatedAt               time.Time        `json:"updated_at" bson:"updated_at"`
	LastLogin               time.Time        `json:"last_login" bson:"last_login"`
	Disabled                bool             `json:"disabled,omitempty" bson:"is_disabled,omitempty"`
	DeletedAt               *time.Time       `json:"-" bson:"deleted_at,omitempty"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type SignupRequest struct {
	Name        string `json:"name" binding:"required"`
	Email       string `json:"email" binding:"required,email"`
	Password    string `json:"password" binding:"required,min=6"`
	DateOfBirth string `json:"date_of_birth" binding:"required"`
	Country     string `json:"country"`
	Phone       string `json:"phone"`
	GREAccess   bool   `json:"gre_access"`
	IELTSAccess bool   `json:"ielts_access"`
	ToeflAccess bool   `json:"toefl_access"`
}

type StudentDetails struct {
	ID          string    `json:"id" bson:"_id,omitempty"`
	UserID      string    `json:"user_id" bson:"user_id"`
	Email       string    `json:"email" bson:"email"`
	DateOfBirth time.Time `json:"date_of_birth" bson:"date_of_birth"`
	Age         int       `json:"age" bson:"age"`
	StudentType string    `json:"student_type" bson:"student_type"`
	Country     string    `json:"country" bson:"country"`
	Phone       string    `json:"phone" bson:"phone"`
	GREAccess   bool      `json:"gre_access" bson:"gre_access"`
	IELTSAccess bool      `json:"ielts_access" bson:"ielts_access"`
	ToeflAccess bool      `json:"toefl_access" bson:"toefl_access"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" bson:"updated_at"`
}

type VerifyEmailRequest struct {
	Token string `json:"token" binding:"required"`
}

type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}
