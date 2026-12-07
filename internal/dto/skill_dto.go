package dto

type SuggestSkillRequest struct {
	CategoryID int16  `json:"category_id" validate:"required,gte=1"`
	Name       string `json:"name" validate:"required,min=2,max=80"`
}

type UpsertOfferedSkillRequest struct {
	SkillID         int32   `json:"skill_id" validate:"required,gt=0"`
	Level           string  `json:"level" validate:"required,skill_level"`
	YearsExperience *int16  `json:"years_experience" validate:"omitempty,gte=0,lte=80"`
	Description     *string `json:"description" validate:"omitempty,max=500"`
}

type UpsertWantedSkillRequest struct {
	SkillID int32   `json:"skill_id" validate:"required,gt=0"`
	Note    *string `json:"note" validate:"omitempty,max=500"`
}

type AutocompleteQuery struct {
	Query string `query:"q" validate:"required,min=1,max=50"`
}
