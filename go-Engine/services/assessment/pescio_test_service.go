package assessmentsvc

import (
	"context"
	"errors"
	"fmt"
	"gobackend/config"
	"gobackend/models"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	authsvc "gobackend/services/auth"
	"gobackend/services/realtime"
)

var (
	pescioRegistrationCollection *mongo.Collection
	pescioResultCollection       *mongo.Collection
)

func NewPESCIOService() *PESCIOService {
	if pescioRegistrationCollection == nil {
		pescioRegistrationCollection = config.TruDB.Collection("pescio_registrations")
	}
	if pescioResultCollection == nil {
		pescioResultCollection = config.TruDB.Collection("pescio_results")
	}
	return &PESCIOService{}
}

type PESCIOService struct{}

func (s *PESCIOService) GetPESCIOQuestions() []models.PescioTestQuestion {
	return []models.PescioTestQuestion{

		{QuestionID: 1, Question: "I like working out how to get things done efficiently", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 2, Question: "I like repairing and fixing machines", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 3, Question: "I like producing designs from my own ideas", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 4, Question: "I like being physically active", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 5, Question: "I like managing a team of people", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 6, Question: "I like working out problems", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},

		{QuestionID: 7, Question: "I like working with people", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 8, Question: "I like getting the details right", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 9, Question: "I like to be different", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 10, Question: "I like exploring new ideas for research purposes", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 11, Question: "I like helping people learn new skills", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 12, Question: "I like making or building things with my hands", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},

		{QuestionID: 13, Question: "I like gathering information", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 14, Question: "I like learning new things", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 15, Question: "I like using my imagination in my work", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 16, Question: "I like persuading people to do or to buy something", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 17, Question: "I like organising things, people and events", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 18, Question: "I like providing care for people in some way", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},

		{QuestionID: 19, Question: "I like making decisions", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 20, Question: "I like carrying out research projects", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 21, Question: "I like briefing a sales team about a new product", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 22, Question: "I like making lists", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 23, Question: "I like expressing myself in music, painting or writing", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 24, Question: "I like working with community groups", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},

		{QuestionID: 25, Question: "I like questioning established theories", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 26, Question: "I like taking calculated risks", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 27, Question: "I like designing or servicing equipment", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 28, Question: "I like analysing statistical data", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 29, Question: "I like working outside in the fresh air", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 30, Question: "I like listening to people's problems", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},

		{QuestionID: 31, Question: "I like analysing a company's annual accounts", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 32, Question: "I like selling something I have created", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 33, Question: "I like writing letters, reports and articles", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 34, Question: "I like using hand/machine tools to make things", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 35, Question: "I like being involved in a community arts project", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
		{QuestionID: 36, Question: "I like giving advice on grants or benefits", Options: []string{"Strongly Disagree", "Disagree", "Neutral", "Agree", "Strongly Agree"}},
	}
}

func (s *PESCIOService) GetPESCIOQuestionsForAttempt(userID, attemptID string) ([]models.PescioTestQuestion, error) {
	registration, err := s.GetRegistrationByID(userID, attemptID)
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		return nil, errors.New("approved attempt not found")
	}
	return s.GetPESCIOQuestions(), nil
}

func (s *PESCIOService) RegisterForTest(userID, email string) error {
	ctx := context.Background()

	// Reconcile stale states first so an expired approval never blocks re-registration.
	FinalizeExpiredForUser("pescio", userID)

	var existing models.PescioTestRegistration
	err := pescioRegistrationCollection.FindOne(ctx, bson.M{
		"user_id": userID,
		"status":  bson.M{"$in": []string{"pending", "approved", "in_progress"}},
	}).Decode(&existing)

	if err == nil {
		return NewUserError("you already have a pending or approved registration")
	}

	user, err := authsvc.GetUserByID(userID)
	if err != nil {
		return errors.New("failed to fetch user details")
	}

	var profile models.StudentProfile
	profileCollection := config.TruDB.Collection("student_profiles")
	err = profileCollection.FindOne(ctx, bson.M{"user_id": userID}).Decode(&profile)

	name := email
	if err == nil && profile.FullName != "" {
		name = profile.FullName
	}

	age := authsvc.EffectiveAge(user)
	studentType := user.StudentType

	if studentType == "" {
		if age < 16 {
			studentType = "school"
		} else if age < 18 {
			studentType = "high_school"
		} else {
			studentType = "university"
		}
	}

	registration := models.PescioTestRegistration{
		ID:          primitive.NewObjectID().Hex(),
		UserID:      userID,
		Email:       email,
		Name:        name,
		Age:         age,
		StudentType: studentType,
		Status:      "pending",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	registration.AttemptID = registration.ID
	_, err = pescioRegistrationCollection.InsertOne(ctx, registration)
	return err
}

func (s *PESCIOService) GetUserRegistrationsPaged(userID, status, query string, page, limit int) ([]*models.PescioTestRegistration, int64, error) {
	FinalizeExpiredForUser("pescio", userID)
	return FindHistoryPage[models.PescioTestRegistration](pescioRegistrationCollection, userID, status, query, page, limit)
}

func (s *PESCIOService) GetUserRegistrations(userID string) ([]*models.PescioTestRegistration, error) {
	FinalizeExpiredForUser("pescio", userID)
	ctx := context.Background()
	var registrations []*models.PescioTestRegistration
	cursor, err := pescioRegistrationCollection.Find(ctx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}
	return registrations, nil
}

func (s *PESCIOService) GetRegistrationByID(userID, attemptID string) (*models.PescioTestRegistration, error) {
	var registration models.PescioTestRegistration
	err := pescioRegistrationCollection.FindOne(context.Background(), bson.M{"user_id": userID, "_id": attemptID}).Decode(&registration)
	return &registration, err
}

func (s *PESCIOService) GetUserRegistration(userID string) (*models.PescioTestRegistration, error) {
	registrations, err := s.GetUserRegistrations(userID)
	if err != nil {
		return nil, err
	}
	if len(registrations) == 0 {
		return nil, mongo.ErrNoDocuments
	}
	return registrations[0], nil
}

func (s *PESCIOService) GetAllRegistrations(status string) ([]models.PescioTestRegistration, error) {
	ctx := context.Background()
	var registrations []models.PescioTestRegistration

	filter := bson.M{}
	if status == "approved" {
		filter["status"] = bson.M{"$in": []string{"approved", "in_progress"}}
	} else if status != "" {
		filter["status"] = status
	}

	cursor, err := pescioRegistrationCollection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}

	return registrations, nil
}

func (s *PESCIOService) ApproveRegistration(registrationID, adminEmail string) error {
	ctx := context.Background()

	var registration models.PescioTestRegistration
	err := pescioRegistrationCollection.FindOne(ctx, bson.M{"_id": registrationID}).Decode(&registration)
	if err != nil {
		return err
	}

	_, err = pescioRegistrationCollection.UpdateOne(
		ctx,
		bson.M{"_id": registrationID},
		bson.M{
			"$set": bson.M{
				"status":      "approved",
				"approved_at": time.Now(),
				"approved_by": adminEmail,
				"updated_at":  time.Now(),
			},
		},
	)

	if err != nil {
		return err
	}

	realtime.BroadcastPESCIOApproval(registration.UserID)

	notifyDecision("pescio_registrations", registrationID, "PESCIO Test", true, "")
	return nil
}

func (s *PESCIOService) RejectRegistration(registrationID, reason string) error {
	ctx := context.Background()

	_, err := pescioRegistrationCollection.UpdateOne(
		ctx,
		bson.M{"_id": registrationID},
		bson.M{
			"$set": bson.M{
				"status":     "rejected",
				"reason":     reason,
				"updated_at": time.Now(),
			},
		},
	)

	if err == nil {
		notifyDecision("pescio_registrations", registrationID, "PESCIO Test", false, reason)
	}
	return err
}

func (s *PESCIOService) SubmitTest(userID, email string, req models.PescioTestSubmitRequest) (*models.PescioTestResult, error) {
	ctx := context.Background()

	var registration models.PescioTestRegistration
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if req.AttemptID != "" {
		filter["_id"] = req.AttemptID
	}
	err := pescioRegistrationCollection.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&registration)

	if err != nil {
		return nil, NewUserError("you must have an approved registration to take the test")
	}

	questions := s.GetPESCIOQuestions()
	questionMap := make(map[int]models.PescioTestQuestion)
	for _, q := range questions {
		questionMap[q.QuestionID] = q
	}

	practicalQs := []int{2, 4, 12, 27, 29, 34}
	enterprisingQs := []int{5, 16, 19, 21, 26, 32}
	socialQs := []int{7, 11, 18, 24, 30, 35, 36}
	// Content-verified: detail-orientation, organizing, list-making and
	// account analysis are ORGANISATIONAL behaviours; imagination, original
	// design, nonconformity and artistic expression are CREATIVE ones. These
	// two lists were previously swapped, inverting both scales.
	creativeQs := []int{3, 9, 15, 23}
	investigativeQs := []int{6, 10, 13, 14, 20, 25, 28}
	organisationalQs := []int{1, 8, 17, 22, 31, 33}

	categoryScores := map[string]int{
		"P": 0,
		"E": 0,
		"S": 0,
		"C": 0,
		"I": 0,
		"O": 0,
	}

	var answers []models.PescioTestAnswer
	totalScore := 0

	submitPairs := make([][2]int, 0, len(req.Answers))
	for _, a := range req.Answers {
		submitPairs = append(submitPairs, [2]int{a.QuestionID, a.SelectedOption})
	}
	if err := ValidateSubmitAnswers("pescio", submitPairs); err != nil {
		return nil, err
	}
	if !req.AutoSubmit {
		if len(req.Answers) < len(questions) {
			return nil, NewUserError(fmt.Sprintf("answer all %d questions before submitting the PESCIO test (%d/%d answered)", len(questions), len(req.Answers), len(questions)))
		}
	} else if len(req.Answers) == 0 {
		return nil, NewUserError("no answers were recorded before the timer expired")
	}

	// Atomically claim the attempt so a concurrent double-submit cannot score twice.
	if err := claimAttempt(pescioRegistrationCollection, registration.ID); err != nil {
		return nil, err
	}

	for _, ans := range req.Answers {
		question, exists := questionMap[ans.QuestionID]
		if !exists {
			return nil, fmt.Errorf("invalid question ID: %d", ans.QuestionID)
		}

		score := ans.SelectedOption + 1

		answers = append(answers, models.PescioTestAnswer{
			QuestionID:     ans.QuestionID,
			Question:       question.Question,
			SelectedOption: ans.SelectedOption,
			Score:          score,
		})

		totalScore += score

		qid := ans.QuestionID
		if containsInt(practicalQs, qid) {
			categoryScores["P"] += score
		} else if containsInt(enterprisingQs, qid) {
			categoryScores["E"] += score
		} else if containsInt(socialQs, qid) {
			categoryScores["S"] += score
		} else if containsInt(creativeQs, qid) {
			categoryScores["C"] += score
		} else if containsInt(investigativeQs, qid) {
			categoryScores["I"] += score
		} else if containsInt(organisationalQs, qid) {
			categoryScores["O"] += score
		}
	}

	interpretation, topCategory := s.getPESCIOInterpretation(categoryScores, map[string]int{
		"P": len(practicalQs), "E": len(enterprisingQs), "S": len(socialQs),
		"C": len(creativeQs), "I": len(investigativeQs), "O": len(organisationalQs),
	})
	answeredCount := len(answers)
	incomplete := answeredCount < len(questions)
	if incomplete {
		interpretation = fmt.Sprintf("%s Provisional result: %d/%d questions answered before time expired.", interpretation, answeredCount, len(questions))
	}

	// MaxScore is derived from the real question bank so the percentage always
	// matches the actual instrument, even if questions are added later.
	maxScore := len(questions) * 5
	if maxScore <= 0 {
		maxScore = 1
	}
	percentage := float64(totalScore) / float64(maxScore) * 100

	result := models.PescioTestResult{
		ID:                  primitive.NewObjectID().Hex(),
		UserID:              userID,
		AttemptID:           registration.ID,
		Email:               email,
		Name:                registration.Name,
		Age:                 registration.Age,
		StudentType:         registration.StudentType,
		Answers:             answers,
		TotalScore:          totalScore,
		MaxScore:            maxScore,
		Percentage:          percentage,
		TopCategory:         topCategory,
		Interpretation:      interpretation,
		Incomplete:          incomplete,
		AnsweredCount:       answeredCount,
		PracticalScore:      categoryScores["P"],
		EnterprisingScore:   categoryScores["E"],
		SocialScore:         categoryScores["S"],
		CreativeScore:       categoryScores["C"],
		InvestigativeScore:  categoryScores["I"],
		OrganisationalScore: categoryScores["O"],
		TotalTimeSpent:      req.TotalTimeSpent,
		IsCompleted:         true,
		CompletedAt:         time.Now(),
		CreatedAt:           time.Now(),
		UpdatedAt:           time.Now(),
	}

	_, err = pescioResultCollection.InsertOne(ctx, result)
	if err != nil {
		releaseAttemptClaim(pescioRegistrationCollection, registration.ID)
		return nil, err
	}
	_, err = pescioRegistrationCollection.UpdateOne(ctx, bson.M{"_id": registration.ID}, bson.M{"$set": bson.M{"status": "completed", "result_id": result.ID, "updated_at": time.Now()}})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func containsInt(slice []int, val int) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}

func (s *PESCIOService) getPESCIOInterpretation(categoryScores, categoryCounts map[string]int) (string, string) {
	type CategoryScore struct {
		Category string
		Score    int
		Pct      float64
		Name     string
		Desc     string
	}

	// Rank by percentage of the category maximum, not raw score: categories
	// hold different numbers of questions (Creative 4 vs Social 7), so raw
	// ranking structurally buries small categories no matter how strongly the
	// student endorses them.
	pct := func(cat string) float64 {
		max := categoryCounts[cat] * 5
		if max <= 0 {
			return 0
		}
		return float64(categoryScores[cat]) / float64(max) * 100
	}

	categories := []CategoryScore{
		{"P", categoryScores["P"], pct("P"), "Practical", "You enjoy working with tools, machines, or hands-on activities. You prefer solving manual, mechanical, or electronic problems."},
		{"E", categoryScores["E"], pct("E"), "Enterprising", "You enjoy organizing projects, taking risks, and influencing others. You are ambitious, outgoing, and energetic."},
		{"S", categoryScores["S"], pct("S"), "Social", "You enjoy working with people, being friendly, helpful, and sensitive to others. You like training, informing, and helping people."},
		{"C", categoryScores["C"], pct("C"), "Creative", "You enjoy developing skills in art, music, drama, or writing. You are talented, expressive, and want to use your creative abilities."},
		{"I", categoryScores["I"], pct("I"), "Investigative", "You enjoy intellectual challenges and using your thinking skills. You are curious, logical, and interested in solving problems."},
		{"O", categoryScores["O"], pct("O"), "Organisational", "You enjoy working with data and systems. You are good with details, accurate, and prefer structured work environments."},
	}

	for i := 0; i < len(categories); i++ {
		for j := i + 1; j < len(categories); j++ {
			if categories[j].Pct > categories[i].Pct {
				categories[i], categories[j] = categories[j], categories[i]
			}
		}
	}

	interpretation := "Your top interest areas are:\n\n"
	interpretation += fmt.Sprintf("1. %s (%.0f%%): %s\n\n", categories[0].Name, categories[0].Pct, categories[0].Desc)
	interpretation += fmt.Sprintf("2. %s (%.0f%%): %s\n\n", categories[1].Name, categories[1].Pct, categories[1].Desc)
	interpretation += fmt.Sprintf("3. %s (%.0f%%): %s\n\n", categories[2].Name, categories[2].Pct, categories[2].Desc)
	interpretation += "These interests can help guide your career choices and educational path."

	return interpretation, categories[0].Name
}

func (s *PESCIOService) GetUserResults(userID string) ([]*models.PescioTestResult, error) {
	ctx := context.Background()
	var results []*models.PescioTestResult
	cursor, err := pescioResultCollection.Find(ctx, bson.M{"user_id": userID, "is_completed": true}, options.Find().SetSort(bson.D{{Key: "completed_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &results); err != nil {
		return nil, err
	}
	return results, nil
}

// ListAllRegistrationsPaged powers the admin approval table: status filter,
// identity search and paging all run in MongoDB.
func (s *PESCIOService) ListAllRegistrationsPaged(status, query string, page, limit int) ([]*models.PescioTestRegistration, int64, error) {
	return FindAdminRegistrationsPage[models.PescioTestRegistration](pescioRegistrationCollection, status, query, page, limit)
}

// ListAllResultsPaged powers the admin results table.
func (s *PESCIOService) ListAllResultsPaged(query string, page, limit int) ([]*models.PescioTestResult, int64, error) {
	return FindAdminResultsPage[models.PescioTestResult](pescioResultCollection, query, page, limit)
}

func (s *PESCIOService) GetAllResults() ([]models.PescioTestResult, error) {
	ctx := context.Background()
	var results []models.PescioTestResult

	cursor, err := pescioResultCollection.Find(ctx, bson.M{"is_completed": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	return results, nil
}

func (s *PESCIOService) GetResultByID(resultID string) (*models.PescioTestResult, error) {
	ctx := context.Background()
	var result models.PescioTestResult

	err := pescioResultCollection.FindOne(ctx, bson.M{"_id": resultID}).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
