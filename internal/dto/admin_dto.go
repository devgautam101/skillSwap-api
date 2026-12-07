package dto

type AdminCreateCategoryRequest struct {
	Name string `json:"name" validate:"required,min=2,max=80"`
}

type AdminListUsersQuery struct {
	Search string `json:"search" query:"search" validate:"omitempty,max=100"`
	Status string `json:"status" query:"status" validate:"omitempty,account_status"`
	Role   string `json:"role" query:"role" validate:"omitempty,user_role"`
	Limit  int32  `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=100"`
	Offset int32  `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}

type AdminUpdateUserRequest struct {
	Role            *string `json:"role" validate:"omitempty,user_role"`
	Status          *string `json:"status" validate:"omitempty,account_status"`
	IsEmailVerified *bool   `json:"is_email_verified"`
	FullName        *string `json:"full_name" validate:"omitempty,min=2,max=100"`
	City            *string `json:"city" validate:"omitempty,max=100"`
	Country         *string `json:"country" validate:"omitempty,max=100"`
}

type AdminAdjustCreditsRequest struct {
	Delta int32  `json:"delta" validate:"required,ne=0,gte=-1000,lte=1000"`
	Note  string `json:"note" validate:"required,min=3,max=255"`
}

type AdminPaginationQuery struct {
	Limit  int32 `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=100"`
	Offset int32 `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}

type AdminLeaderboardQuery struct {
	Limit int32 `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
}
