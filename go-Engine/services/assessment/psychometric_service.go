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
	psychometricRegistrationCollection *mongo.Collection
	psychometricResultCollection       *mongo.Collection
)

func init() {

}

func NewPsychometricService() *PsychometricService {
	if psychometricRegistrationCollection == nil {
		psychometricRegistrationCollection = config.TruDB.Collection("psychometric_registrations")
	}
	if psychometricResultCollection == nil {
		psychometricResultCollection = config.TruDB.Collection("psychometric_results")
	}
	return &PsychometricService{}
}

type PsychometricService struct{}

func (s *PsychometricService) GetPsychometricQuestions() []models.PsychometricQuestion {
	return []models.PsychometricQuestion{
		{QuestionID: 1, Question: "I enjoy solving puzzles or figuring out how things work", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 2, Question: "I can easily stay focused when I am working on a task", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 3, Question: "I am confident in my ability to learn new things", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 4, Question: "I handle stress well when things don't go as planned", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 5, Question: "I enjoy being creative and coming up with new ideas", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 6, Question: "I find it easy to work with others in a group", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 7, Question: "I am good at understanding how other people feel", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 8, Question: "I am comfortable leading a team or a group project", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 9, Question: "I am patient when I have to wait for something", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 10, Question: "I am organized and keep my things in order", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 11, Question: "I like to explore new places and experiences", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 12, Question: "I can easily adapt to new situations or changes", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 13, Question: "I am good at managing my time and completing tasks on time", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 14, Question: "I feel confident when speaking in front of a class or group", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
		{QuestionID: 15, Question: "I always try to do my best in everything I do", Options: []string{"Strongly Agree", "Agree", "Neutral", "Disagree", "Strongly Disagree"}},
	}
}

func (s *PsychometricService) GetPsychometricQuestionsForAttempt(userID, attemptID string) ([]models.PsychometricQuestion, error) {
	registration, err := s.GetRegistrationByID(userID, attemptID)
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		return nil, errors.New("approved attempt not found")
	}
	return s.GetPsychometricQuestions(), nil
}

func (s *PsychometricService) RegisterForTest(userID, email string, req models.PsychometricRegistrationRequest) error {
	ctx := context.Background()

	// Reconcile stale states first so an expired approval never blocks re-registration.
	FinalizeExpiredForUser("psychometric", userID)

	var existing models.PsychometricRegistration
	err := psychometricRegistrationCollection.FindOne(ctx, bson.M{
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

	registration := models.PsychometricRegistration{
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
	_, err = psychometricRegistrationCollection.InsertOne(ctx, registration)
	return err
}

func (s *PsychometricService) GetUserRegistrationsPaged(userID, status, query string, page, limit int) ([]*models.PsychometricRegistration, int64, error) {
	FinalizeExpiredForUser("psychometric", userID)
	return FindHistoryPage[models.PsychometricRegistration](psychometricRegistrationCollection, userID, status, query, page, limit)
}

func (s *PsychometricService) GetUserRegistrations(userID string) ([]*models.PsychometricRegistration, error) {
	FinalizeExpiredForUser("psychometric", userID)
	ctx := context.Background()
	var registrations []*models.PsychometricRegistration
	cursor, err := psychometricRegistrationCollection.Find(ctx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}
	return registrations, nil
}

func (s *PsychometricService) GetRegistrationByID(userID, attemptID string) (*models.PsychometricRegistration, error) {
	var registration models.PsychometricRegistration
	err := psychometricRegistrationCollection.FindOne(context.Background(), bson.M{"user_id": userID, "_id": attemptID}).Decode(&registration)
	return &registration, err
}

func (s *PsychometricService) GetUserRegistration(userID string) (*models.PsychometricRegistration, error) {
	registrations, err := s.GetUserRegistrations(userID)
	if err != nil {
		return nil, err
	}
	if len(registrations) == 0 {
		return nil, mongo.ErrNoDocuments
	}
	return registrations[0], nil
}

func (s *PsychometricService) GetAllRegistrations(status string) ([]models.PsychometricRegistration, error) {
	ctx := context.Background()
	var registrations []models.PsychometricRegistration

	filter := bson.M{}
	if status == "approved" {
		filter["status"] = bson.M{"$in": []string{"approved", "in_progress"}}
	} else if status != "" {
		filter["status"] = status
	}

	cursor, err := psychometricRegistrationCollection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}

	return registrations, nil
}

func (s *PsychometricService) ApproveRegistration(registrationID, adminEmail string) error {
	ctx := context.Background()

	var registration models.PsychometricRegistration
	err := psychometricRegistrationCollection.FindOne(ctx, bson.M{"_id": registrationID}).Decode(&registration)
	if err != nil {
		return fmt.Errorf("failed to find registration: %v", err)
	}

	_, err = psychometricRegistrationCollection.UpdateOne(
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

	if err == nil {
		realtime.BroadcastPsychometricApproval(registration.UserID)
		notifyDecision("psychometric_registrations", registrationID, "Psychometric Test", true, "")
	}

	return err
}

func (s *PsychometricService) RejectRegistration(registrationID, reason string) error {
	ctx := context.Background()

	_, err := psychometricRegistrationCollection.UpdateOne(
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
		notifyDecision("psychometric_registrations", registrationID, "Psychometric Test", false, reason)
	}
	return err
}

func (s *PsychometricService) SubmitTest(userID, email string, req models.PsychometricSubmitRequest) (*models.PsychometricResult, error) {
	ctx := context.Background()

	var registration models.PsychometricRegistration
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if req.AttemptID != "" {
		filter["_id"] = req.AttemptID
	}
	err := psychometricRegistrationCollection.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&registration)

	if err != nil {
		return nil, NewUserError("you must have an approved registration to take the test")
	}

	questions := s.GetPsychometricQuestions()
	questionMap := make(map[int]models.PsychometricQuestion)
	for _, q := range questions {
		questionMap[q.QuestionID] = q
	}

	var answers []models.PsychometricAnswer
	totalScore := 0
	maxScore := len(questions) * 5

	submitPairs := make([][2]int, 0, len(req.Answers))
	for _, a := range req.Answers {
		submitPairs = append(submitPairs, [2]int{a.QuestionID, a.SelectedOption})
	}
	if err := ValidateSubmitAnswers("psychometric", submitPairs); err != nil {
		return nil, err
	}
	if !req.AutoSubmit {
		if len(req.Answers) < len(questions) {
			return nil, NewUserError(fmt.Sprintf("answer all %d questions before submitting the Psychometric test (%d/%d answered)", len(questions), len(req.Answers), len(questions)))
		}
	} else if len(req.Answers) == 0 {
		return nil, NewUserError("no answers were recorded before the timer expired")
	}

	// Atomically claim the attempt so a concurrent double-submit cannot score twice.
	if err := claimAttempt(psychometricRegistrationCollection, registration.ID); err != nil {
		return nil, err
	}

	for _, ans := range req.Answers {
		question, exists := questionMap[ans.QuestionID]
		if !exists {
			return nil, fmt.Errorf("invalid question ID: %d", ans.QuestionID)
		}

		score := 6 - ans.SelectedOption
		if score < 1 {
			score = 1
		} else if score > 5 {
			score = 5
		}

		answers = append(answers, models.PsychometricAnswer{
			QuestionID:     ans.QuestionID,
			Question:       question.Question,
			SelectedOption: ans.SelectedOption,
			Score:          score,
		})

		totalScore += score
	}

	percentage := float64(totalScore) / float64(maxScore) * 100

	interpretation := s.getInterpretation(totalScore, percentage)
	answeredCount := len(answers)
	incomplete := answeredCount < len(questions)
	if incomplete {
		interpretation = fmt.Sprintf("%s Provisional result: %d/%d questions answered before time expired.", interpretation, answeredCount, len(questions))
	}

	resultID := primitive.NewObjectID().Hex()
	certificateURL := fmt.Sprintf("/api/certificates/psychometric/%s", resultID)

	result := models.PsychometricResult{
		ID:             resultID,
		UserID:         userID,
		AttemptID:      registration.ID,
		Email:          email,
		Name:           registration.Name,
		Age:            registration.Age,
		StudentType:    registration.StudentType,
		Answers:        answers,
		TotalScore:     totalScore,
		MaxScore:       maxScore,
		Percentage:     percentage,
		Interpretation: interpretation,
		Incomplete:     incomplete,
		AnsweredCount:  answeredCount,
		CertificateURL: certificateURL,
		TotalTimeSpent: req.TotalTimeSpent,
		IsCompleted:    true,
		CompletedAt:    time.Now(),
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	_, err = psychometricResultCollection.InsertOne(ctx, result)
	if err != nil {
		releaseAttemptClaim(psychometricRegistrationCollection, registration.ID)
		return nil, err
	}
	_, err = psychometricRegistrationCollection.UpdateOne(ctx, bson.M{"_id": registration.ID}, bson.M{"$set": bson.M{"status": "completed", "result_id": result.ID, "updated_at": time.Now()}})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (s *PsychometricService) getInterpretation(totalScore int, percentage float64) string {
	if totalScore >= 60 {
		return "Highly developed cognitive, emotional, and behavioural skills. Shows strong adaptability, creativity, and social awareness."
	} else if totalScore >= 45 {
		return "Moderately developed traits. The individual has good strengths but can improve consistency in emotional regulation or focus."
	} else if totalScore >= 30 {
		return "Average range. Indicates balanced tendencies but may need support in maintaining confidence or concentration."
	}
	return "Needs improvement. Suggests challenges in emotional control, confidence, attention, or social interaction. Additional guidance or structured coaching may help."
}

func (s *PsychometricService) GetUserResults(userID string) ([]*models.PsychometricResult, error) {
	ctx := context.Background()
	var results []*models.PsychometricResult
	cursor, err := psychometricResultCollection.Find(ctx, bson.M{"user_id": userID, "is_completed": true}, options.Find().SetSort(bson.D{{Key: "completed_at", Value: -1}}))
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
func (s *PsychometricService) ListAllRegistrationsPaged(status, query string, page, limit int) ([]*models.PsychometricRegistration, int64, error) {
	return FindAdminRegistrationsPage[models.PsychometricRegistration](psychometricRegistrationCollection, status, query, page, limit)
}

// ListAllResultsPaged powers the admin results table.
func (s *PsychometricService) ListAllResultsPaged(query string, page, limit int) ([]*models.PsychometricResult, int64, error) {
	return FindAdminResultsPage[models.PsychometricResult](psychometricResultCollection, query, page, limit)
}

func (s *PsychometricService) GetAllResults() ([]models.PsychometricResult, error) {
	ctx := context.Background()
	var results []models.PsychometricResult

	cursor, err := psychometricResultCollection.Find(ctx, bson.M{"is_completed": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	return results, nil
}

func (s *PsychometricService) GetResultByID(resultID string) (*models.PsychometricResult, error) {
	ctx := context.Background()
	var result models.PsychometricResult

	err := psychometricResultCollection.FindOne(ctx, bson.M{
		"_id":          resultID,
		"is_completed": true,
	}).Decode(&result)

	if err != nil {
		return nil, err
	}

	return &result, nil
}
