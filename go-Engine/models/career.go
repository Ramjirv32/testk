package models

import "time"

type CareerOption struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type CareerQuestion struct {
	ID      int            `json:"id"`
	Options []CareerOption `json:"options"`
}

type CareerCategory struct {
	Code          string   `json:"code"`
	Definition    string   `json:"definition"`
	Subcategories []string `json:"subcategories,omitempty"`
}

type CareerSurveyResponse struct {
	ID            string            `json:"id" bson:"_id,omitempty"`
	UserID        string            `json:"user_id" bson:"user_id"`
	Answers       map[string]string `json:"answers" bson:"answers"`
	Results       map[string]int    `json:"results" bson:"results"`
	TopCategories []CareerCategory  `json:"top_categories" bson:"top_categories"`
	CreatedAt     time.Time         `json:"created_at" bson:"created_at"`
	ViewedAt      *time.Time        `json:"viewed_at,omitempty" bson:"viewed_at,omitempty"`
	ViewedBy      string            `json:"viewed_by,omitempty" bson:"viewed_by,omitempty"`
}

type CareerSubmitRequest struct {
	Answers map[string]string `json:"answers"`
}
