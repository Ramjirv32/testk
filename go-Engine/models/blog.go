package models

import "time"

// Blog and BlogCategory — port of the old admin BlogController/CategoryController.
type Blog struct {
	ID              string    `json:"id" bson:"_id,omitempty"`
	Title           string    `json:"title" bson:"title"`
	Slug            string    `json:"slug" bson:"slug"`
	Description     string    `json:"description" bson:"description"`
	Content         string    `json:"content" bson:"content"`
	Image           string    `json:"image,omitempty" bson:"image,omitempty"`
	Author          string    `json:"author,omitempty" bson:"author,omitempty"`
	MetaTitle       string    `json:"meta_title,omitempty" bson:"meta_title,omitempty"`
	MetaDescription string    `json:"meta_description,omitempty" bson:"meta_description,omitempty"`
	MetaKeywords    string    `json:"meta_keywords,omitempty" bson:"meta_keywords,omitempty"`
	CanonicalURL    string    `json:"canonical_url,omitempty" bson:"canonical_url,omitempty"`
	CategoryID      string    `json:"category_id,omitempty" bson:"category_id,omitempty"`
	Date            string    `json:"date,omitempty" bson:"date,omitempty"`
	Status          string    `json:"status" bson:"status"` // active, inactive
	CreatedAt       time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" bson:"updated_at"`
}

type BlogCategory struct {
	ID          string    `json:"id" bson:"_id,omitempty"`
	Name        string    `json:"name" bson:"name"`
	Slug        string    `json:"slug" bson:"slug"`
	Description string    `json:"description,omitempty" bson:"description,omitempty"`
	Image       string    `json:"image,omitempty" bson:"image,omitempty"`
	Status      string    `json:"status" bson:"status"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" bson:"updated_at"`
}

type BlogRequest struct {
	Title           string `json:"title"`
	Slug            string `json:"slug"`
	Description     string `json:"description"`
	Content         string `json:"content"`
	Image           string `json:"image"`
	Author          string `json:"author"`
	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
	MetaKeywords    string `json:"meta_keywords"`
	CanonicalURL    string `json:"canonical_url"`
	CategoryID      string `json:"category_id"`
	Date            string `json:"date"`
	Status          string `json:"status"`
}

type BlogCategoryRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Image       string `json:"image"`
	Status      string `json:"status"`
}
