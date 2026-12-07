package dto

type CreatePostRequest struct {
	SkillID     int32  `json:"skill_id" validate:"required,gt=0"`
	Type        string `json:"type" validate:"required,post_type"`
	Description string `json:"description" validate:"required,min=1,max=2000"`
}

type UpdatePostRequest struct {
	Description string `json:"description" validate:"required,min=1,max=2000"`
}

type SearchPostsQuery struct {
	Query  string `json:"q" query:"q" validate:"required,min=1,max=100"`
	Limit  int32  `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
	Offset int32  `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}

type PostPageQuery struct {
	Limit  int32 `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
	Offset int32 `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}
