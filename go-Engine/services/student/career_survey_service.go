package studentsvc

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

//go:embed career_questions.json
var careerQuestionsJSON []byte

//go:embed career_categories.json
var careerCategoriesJSON []byte

var (
	careerQuestions  []models.CareerQuestion
	careerCategories map[string]models.CareerCategory
)

func init() {
	_ = json.Unmarshal(careerQuestionsJSON, &careerQuestions)
	_ = json.Unmarshal(careerCategoriesJSON, &careerCategories)
}

var (
	ErrCareerAnswers = errors.New("please answer all 86 questions")
	ErrCareerValue   = errors.New("each answer must be a category letter A–R")
)

func CareerMeta() map[string]interface{} {
	defs := make([]models.CareerCategory, 0, len(careerCategories))
	for code, c := range careerCategories {
		defs = append(defs, models.CareerCategory{Code: code, Definition: c.Definition})
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Code < defs[j].Code })
	return map[string]interface{}{
		"questions":  careerQuestions,
		"categories": defs,
		"total":      len(careerQuestions),
	}
}

func SubmitCareerSurvey(userID string, answers map[string]string) (*models.CareerSurveyResponse, error) {
	if len(answers) != len(careerQuestions) {
		return nil, ErrCareerAnswers
	}
	counts := map[string]int{}
	for _, q := range careerQuestions {
		key := "q" + itoa(q.ID)
		value := answers[key]
		if len(value) != 1 || value[0] < 'A' || value[0] > 'R' {
			return nil, ErrCareerValue
		}
		counts[value]++
	}
	for code := range careerCategories {
		if _, ok := counts[code]; !ok {
			counts[code] = 0
		}
	}

	type pair struct {
		code  string
		count int
	}
	ranked := make([]pair, 0, len(counts))
	for code, count := range counts {
		ranked = append(ranked, pair{code, count})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count == ranked[j].count {
			return ranked[i].code < ranked[j].code
		}
		return ranked[i].count > ranked[j].count
	})

	top := make([]models.CareerCategory, 0, 3)
	for i := 0; i < 3 && i < len(ranked); i++ {
		c := careerCategories[ranked[i].code]
		top = append(top, models.CareerCategory{
			Code: ranked[i].code, Definition: c.Definition, Subcategories: c.Subcategories,
		})
	}

	row := &models.CareerSurveyResponse{
		ID: newID(), UserID: userID, Answers: answers,
		Results: counts, TopCategories: top, CreatedAt: time.Now().UTC(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := config.CareerSurveyCollection.InsertOne(ctx, row); err != nil {
		return nil, err
	}
	return row, nil
}

func CareerSurveyLatest(userID string) (*models.CareerSurveyResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var row models.CareerSurveyResponse
	err := config.CareerSurveyCollection.FindOne(ctx, bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&row)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func CareerSurveyGet(userID, id string) (*models.CareerSurveyResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var row models.CareerSurveyResponse
	if err := config.CareerSurveyCollection.FindOne(ctx, bson.M{"_id": id, "user_id": userID}).Decode(&row); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [6]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
