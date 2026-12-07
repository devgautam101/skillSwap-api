package dto

type CreateSkillRequestDTO struct {
	SkillID int32   `json:"skill_id" validate:"required,gt=0"`
	PostID  string  `json:"post_id" validate:"omitempty,uuid4"`
	Message *string `json:"message" validate:"omitempty,max=1000"`
}

type RequestPageQuery struct {
	Limit  int32 `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
	Offset int32 `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}

type CreateRatingDTO struct {
	RequestID string  `json:"request_id" validate:"required,uuid4"`
	RateeID   string  `json:"ratee_id" validate:"required,uuid4"`
	Score     int16   `json:"score" validate:"required,gte=1,lte=5"`
	Comment   *string `json:"comment" validate:"omitempty,max=1000"`
}
