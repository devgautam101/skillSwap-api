package dto

type FeedQuery struct {
	Cursor string `json:"cursor" query:"cursor" validate:"omitempty,max=256"`
	Limit  int32  `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
	SkillID int32 `json:"skill_id" query:"skill_id" validate:"omitempty,gt=0"`
	Type   string `json:"type" query:"type" validate:"omitempty,post_type"`
}

type MatchesQuery struct {
	Limit  int32 `json:"limit" query:"limit" validate:"omitempty,gte=1,lte=50"`
	Offset int32 `json:"offset" query:"offset" validate:"omitempty,gte=0"`
}
