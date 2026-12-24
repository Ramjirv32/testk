package assessmentsvc

import (
	"context"
	"errors"
	"fmt"
	"gobackend/config"
	"gobackend/models"
	"time"

	authsvc "gobackend/services/auth"
	"gobackend/services/realtime"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	behavioralRegistrationCollection *mongo.Collection
	behavioralResultCollection       *mongo.Collection
)

type BehavioralTestService struct{}

func NewBehavioralTestService() *BehavioralTestService {
	if behavioralRegistrationCollection == nil {
		behavioralRegistrationCollection = config.TruDB.Collection("behavioral_registrations")
	}
	if behavioralResultCollection == nil {
		behavioralResultCollection = config.TruDB.Collection("behavioral_test_results")
	}
	return &BehavioralTestService{}
}

func (s *BehavioralTestService) GetBehavioralQuestions() []models.TestQuestion {
	return []models.TestQuestion{
		{QuestionID: 1, Question: "I enjoy solving puzzles or figuring out how things work.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 2, Question: "I find it easy to express my feelings.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 3, Question: "I like working with others rather than working alone.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 4, Question: "I stay calm even when things don't go as planned.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 5, Question: "I enjoy learning new things and exploring different subjects.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 6, Question: "I can focus on a task for a long period without getting distracted.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 7, Question: "I try to understand how others feel in different situations.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 8, Question: "I enjoy creative activities like drawing, writing, or music.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 9, Question: "When I face a problem, I look for multiple solutions.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 10, Question: "I adjust easily when my routine changes.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 11, Question: "I follow instructions carefully and pay attention to details.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 12, Question: "I like participating in group discussions or sharing ideas.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 13, Question: "I finish my tasks on time and rarely procrastinate.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 14, Question: "I remain confident even when I make mistakes.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 15, Question: "I enjoy taking up new challenges.", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
	}
}

func (s *BehavioralTestService) GetBehavioralQuestionsForAttempt(userID, attemptID string) ([]models.TestQuestion, error) {
	registration, err := s.GetRegistrationByID(userID, attemptID)
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		return nil, errors.New("approved attempt not found")
	}
	return s.GetBehavioralQuestions(), nil
}

func (s *BehavioralTestService) RegisterForTest(userID, email string) error {
	ctx := context.Background()

	// Reconcile stale states first so an expired approval never blocks re-registration.
	FinalizeExpiredForUser("behavioral", userID)

	var existing models.PsychometricRegistration
	err := behavioralRegistrationCollection.FindOne(ctx, bson.M{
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

	if authsvc.EffectiveAge(user) > 15 {
		return errors.New("behavioral test is only available for students aged 15 and below")
	}

	var profile models.StudentProfile
	profileCollection := config.TruDB.Collection("student_profiles")
	err = profileCollection.FindOne(ctx, bson.M{"user_id": userID}).Decode(&profile)

	name := email
	if err == nil && profile.FullName != "" {
		name = profile.FullName
	}

	studentType := user.StudentType
	if studentType == "" {
		studentType = "school"
	}

	registration := models.PsychometricRegistration{
		ID:          primitive.NewObjectID().Hex(),
		UserID:      userID,
		Email:       email,
		Name:        name,
		Age:         authsvc.EffectiveAge(user),
		StudentType: studentType,
		Status:      "pending",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	registration.AttemptID = registration.ID
	_, err = behavioralRegistrationCollection.InsertOne(ctx, registration)
	return err
}

func (s *BehavioralTestService) GetUserRegistrationsPaged(userID, status, query string, page, limit int) ([]*models.PsychometricRegistration, int64, error) {
	FinalizeExpiredForUser("behavioral", userID)
	return FindHistoryPage[models.PsychometricRegistration](behavioralRegistrationCollection, userID, status, query, page, limit)
}

func (s *BehavioralTestService) GetUserRegistrations(userID string) ([]*models.PsychometricRegistration, error) {
	FinalizeExpiredForUser("behavioral", userID)
	ctx := context.Background()
	var registrations []*models.PsychometricRegistration
	cursor, err := behavioralRegistrationCollection.Find(ctx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}
	return registrations, nil
}

func (s *BehavioralTestService) GetRegistrationByID(userID, attemptID string) (*models.PsychometricRegistration, error) {
	var registration models.PsychometricRegistration
	err := behavioralRegistrationCollection.FindOne(context.Background(), bson.M{"user_id": userID, "_id": attemptID}).Decode(&registration)
	return &registration, err
}

func (s *BehavioralTestService) GetUserRegistration(userID string) (*models.PsychometricRegistration, error) {
	registrations, err := s.GetUserRegistrations(userID)
	if err != nil {
		return nil, err
	}
	if len(registrations) == 0 {
		return nil, mongo.ErrNoDocuments
	}
	return registrations[0], nil
}

func (s *BehavioralTestService) GetAllRegistrations(status string) ([]models.PsychometricRegistration, error) {
	ctx := context.Background()
	var registrations []models.PsychometricRegistration

	filter := bson.M{}
	if status == "approved" {
		filter["status"] = bson.M{"$in": []string{"approved", "in_progress"}}
	} else if status != "" {
		filter["status"] = status
	}

	cursor, err := behavioralRegistrationCollection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}

	return registrations, nil
}

func (s *BehavioralTestService) ApproveRegistration(registrationID, adminEmail string) error {
	ctx := context.Background()

	var registration models.PsychometricRegistration
	err := behavioralRegistrationCollection.FindOne(ctx, bson.M{"_id": registrationID}).Decode(&registration)
	if err != nil {
		return err
	}

	_, err = behavioralRegistrationCollection.UpdateOne(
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

	realtime.BroadcastBehavioralApproval(registration.UserID)
	notifyDecision("behavioral_registrations", registrationID, "Behavioral Test", true, "")
	return nil
}

func (s *BehavioralTestService) RejectRegistration(registrationID, reason string) error {
	ctx := context.Background()

	_, err := behavioralRegistrationCollection.UpdateOne(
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
		notifyDecision("behavioral_registrations", registrationID, "Behavioral Test", false, reason)
	}
	return err
}

func (s *BehavioralTestService) SubmitTest(userID, email string, req models.BehavioralSubmitRequest) (*models.BehavioralTestResult, error) {
	ctx := context.Background()

	var registration models.PsychometricRegistration
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if req.AttemptID != "" {
		filter["_id"] = req.AttemptID
	}
	err := behavioralRegistrationCollection.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&registration)

	if err != nil {
		return nil, NewUserError("you must have an approved registration to take the test")
	}

	questions := s.GetBehavioralQuestions()
	questionMap := make(map[int]models.TestQuestion)
	for _, q := range questions {
		questionMap[q.QuestionID] = q
	}

	submitPairs := make([][2]int, 0, len(req.Answers))
	for _, a := range req.Answers {
		submitPairs = append(submitPairs, [2]int{a.QuestionID, a.SelectedOption})
	}
	if err := ValidateSubmitAnswers("behavioral", submitPairs); err != nil {
		return nil, err
	}
	if !req.AutoSubmit {
		if len(req.Answers) < len(questions) {
			return nil, NewUserError(fmt.Sprintf("answer all %d questions before submitting the Behavioral test (%d/%d answered)", len(questions), len(req.Answers), len(questions)))
		}
	} else if len(req.Answers) == 0 {
		return nil, NewUserError("no answers were recorded before the timer expired")
	}

	// Atomically claim the attempt so a concurrent double-submit cannot score twice.
	if err := claimAttempt(behavioralRegistrationCollection, registration.ID); err != nil {
		return nil, err
	}

	totalScore := 0
	var userAnswers []models.UserAnswer

	for _, answer := range req.Answers {
		question, exists := questionMap[answer.QuestionID]
		if !exists {
			return nil, fmt.Errorf("invalid question ID: %d", answer.QuestionID)
		}

		score := 6 - answer.SelectedOption

		totalScore += score

		userAnswers = append(userAnswers, models.UserAnswer{
			QuestionID:     answer.QuestionID,
			Question:       question.Question,
			SelectedOption: answer.SelectedOption,
			CorrectOption:  -1,
			IsCorrect:      true,
		})
	}

	maxScore := 75
	percentage := (float64(totalScore) / float64(maxScore)) * 100
	interpretation := s.getInterpretation(totalScore)
	answeredCount := len(userAnswers)
	incomplete := answeredCount < len(questions)
	if incomplete {
		interpretation = fmt.Sprintf("%s Provisional result: %d/%d questions answered before time expired.", interpretation, answeredCount, len(questions))
	}

	result := models.BehavioralTestResult{
		ID:             primitive.NewObjectID(),
		UserID:         userID,
		AttemptID:      registration.ID,
		UserName:       registration.Name,
		UserEmail:      email,
		Age:            registration.Age,
		StudentType:    registration.StudentType,
		TotalScore:     totalScore,
		MaxScore:       maxScore,
		Percentage:     percentage,
		Interpretation: interpretation,
		Incomplete:     incomplete,
		AnsweredCount:  answeredCount,
		Answers:        userAnswers,
		TotalTimeSpent: req.TotalTimeSpent,
		IsCompleted:    true,
		CompletedAt:    time.Now(),
	}

	_, err = behavioralResultCollection.InsertOne(ctx, result)
	if err != nil {
		releaseAttemptClaim(behavioralRegistrationCollection, registration.ID)
		return nil, err
	}
	_, err = behavioralRegistrationCollection.UpdateOne(ctx, bson.M{"_id": registration.ID}, bson.M{"$set": bson.M{"status": "completed", "result_id": behavioralResultID(&result), "updated_at": time.Now()}})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (s *BehavioralTestService) getInterpretation(score int) string {
	if score >= 60 {
		return "Highly developed cognitive, emotional, and behavioural skills. Shows strong adaptability, creativity, and social awareness."
	} else if score >= 45 {
		return "Moderately developed traits. You have good strengths but can improve consistency in emotional regulation or focus."
	} else if score >= 30 {
		return "Average range. Indicates balanced tendencies but may need support in maintaining confidence or concentration."
	} else {
		return "Needs improvement. Suggests challenges in emotional control, confidence, attention, or social interaction. Additional guidance or structured coaching may help."
	}
}

func (s *BehavioralTestService) GetUserResults(userID string) ([]*models.BehavioralTestResult, error) {
	ctx := context.Background()
	var results []*models.BehavioralTestResult
	cursor, err := behavioralResultCollection.Find(ctx, bson.M{"user_id": userID, "is_completed": true}, options.Find().SetSort(bson.D{{Key: "completed_at", Value: -1}}))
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
func (s *BehavioralTestService) ListAllRegistrationsPaged(status, query string, page, limit int) ([]*models.PsychometricRegistration, int64, error) {
	return FindAdminRegistrationsPage[models.PsychometricRegistration](behavioralRegistrationCollection, status, query, page, limit)
}

// ListAllResultsPaged powers the admin results table.
func (s *BehavioralTestService) ListAllResultsPaged(query string, page, limit int) ([]*models.BehavioralTestResult, int64, error) {
	return FindAdminResultsPage[models.BehavioralTestResult](behavioralResultCollection, query, page, limit)
}

func (s *BehavioralTestService) GetAllResults() ([]models.BehavioralTestResult, error) {
	ctx := context.Background()
	var results []models.BehavioralTestResult

	cursor, err := behavioralResultCollection.Find(ctx, bson.M{"is_completed": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	return results, nil
}

func (s *BehavioralTestService) GetResultByID(resultID string) (*models.BehavioralTestResult, error) {
	ctx := context.Background()
	var result models.BehavioralTestResult

	objID, err := primitive.ObjectIDFromHex(resultID)
	if err != nil {
		return nil, errors.New("invalid result ID format")
	}

	err = behavioralResultCollection.FindOne(ctx, bson.M{"_id": objID}).Decode(&result)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, errors.New("test result not found")
		}
		return nil, err
	}

	return &result, nil
}
