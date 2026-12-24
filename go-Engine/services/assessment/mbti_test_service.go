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
	mbtiRegistrationCollection *mongo.Collection
	mbtiResultCollection       *mongo.Collection
)

func NewMBTIService() *MBTIService {
	if mbtiRegistrationCollection == nil {
		mbtiRegistrationCollection = config.TruDB.Collection("mbti_registrations")
	}
	if mbtiResultCollection == nil {
		mbtiResultCollection = config.TruDB.Collection("mbti_results")
	}
	return &MBTIService{}
}

type MBTIService struct{}

type mbtiKey struct {
	dimension       string
	firstPoleOption int
}

// mbtiScoringKey maps every question id to the MBTI dimension pair it feeds
// and which (1-based) answer index counts toward the FIRST letter of the pair
// (E, S, T or J). This is content-verified against each question's wording —
// reverse-worded items (21, 23, 24, 26, 55) flip the pole, so a uniform
// mapping is impossible. Without this table every score was zero and every
// student received "INFP".
func mbtiScoringKey() map[int]mbtiKey {
	key := map[int]mbtiKey{}
	add := func(dim string, firstPole int, ids ...int) {
		for _, id := range ids {
			key[id] = mbtiKey{dim, firstPole}
		}
	}
	// E/I block (1–14): first option is the extraverted choice throughout.
	add("EI", 1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14)
	// S/N block (15–28): first option is sensing, except the reverse-keyed items.
	add("SN", 1, 15, 16, 17, 18, 19, 20, 22, 25, 27, 28)
	add("SN", 2, 21, 23, 24, 26) // Yes/No reversal: first option is intuitive
	// T/F block (29–42): first option is the thinking choice throughout.
	add("TF", 1, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42)
	// J/P block (43–56): first option is judging, except the multitasking item.
	add("JP", 1, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 56)
	add("JP", 2, 55) // "I like having many projects ongoing at once" — Yes is perceiving
	// Review items 57–70: dimensions in rotation.
	add("EI", 1, 57, 61, 65, 68, 69)
	add("SN", 1, 58, 62, 66, 70)
	add("TF", 1, 59, 63, 67)
	add("JP", 1, 60, 64)
	return key
}

func (s *MBTIService) GetMBTIQuestions() []models.MBTITestQuestion {
	return []models.MBTITestQuestion{
		{QuestionID: 1, Question: "At a party, you:", Options: []string{"Interact with many others, including strangers", "Interact with a few, known to you"}},
		{QuestionID: 2, Question: "You find it bores you to spend extensive time alone:", Options: []string{"True", "False"}},
		{QuestionID: 3, Question: "You find that you are a talkative person:", Options: []string{"Yes", "No"}},
		{QuestionID: 4, Question: "You prefer one-on-one conversations to group activities:", Options: []string{"No", "Yes"}},
		{QuestionID: 5, Question: "You feel comfortable just walking up to someone at a party and striking up a conversation:", Options: []string{"Yes", "No"}},
		{QuestionID: 6, Question: "You are energized by social interaction:", Options: []string{"Yes", "No"}},
		{QuestionID: 7, Question: "You prefer to be the center of attention rather than staying on the sideline:", Options: []string{"Yes", "No"}},
		{QuestionID: 8, Question: "You would be content to spend a Friday night by yourself:", Options: []string{"No", "Yes"}},
		{QuestionID: 9, Question: "You speak in a controlled manner with deliberate pauses:", Options: []string{"No", "Yes"}},
		{QuestionID: 10, Question: "You act quickly sometimes without thinking:", Options: []string{"Yes", "No"}},
		{QuestionID: 11, Question: "You would prefer to do something by yourself or with a small group:", Options: []string{"No", "Yes"}},
		{QuestionID: 12, Question: "You enjoy animated discussions:", Options: []string{"Yes", "No"}},
		{QuestionID: 13, Question: "You are comfortable with being the center of attention:", Options: []string{"Yes", "No"}},
		{QuestionID: 14, Question: "You feel drained after social interaction:", Options: []string{"No", "Yes"}},

		{QuestionID: 15, Question: "Is it worse to:", Options: []string{"Have your head in the clouds", "Be stuck in the mud"}},
		{QuestionID: 16, Question: "You prefer to be given explicit instructions on how to do something rather than asked to figure it out yourself:", Options: []string{"Yes", "No"}},
		{QuestionID: 17, Question: "Are you more interested in a practical idea that you can do something with right away:", Options: []string{"Yes", "No"}},
		{QuestionID: 18, Question: "When taking a trip, you would prefer to plan every detail in advance:", Options: []string{"Yes", "No"}},
		{QuestionID: 19, Question: "You like to think about using different methods to solve familiar problems rather than doing what is known to work:", Options: []string{"No", "Yes"}},
		{QuestionID: 20, Question: "You think that ideals are more important than facts:", Options: []string{"No", "Yes"}},
		{QuestionID: 21, Question: "You like to think of possible scenarios when making decisions:", Options: []string{"Yes", "No"}},
		{QuestionID: 22, Question: "You are practical and realistic:", Options: []string{"Yes", "No"}},
		{QuestionID: 23, Question: "Your head is always full of new ideas:", Options: []string{"Yes", "No"}},
		{QuestionID: 24, Question: "You trust your gut instincts rather than relying solely on facts and data:", Options: []string{"Yes", "No"}},
		{QuestionID: 25, Question: "You are comfortable seeing things as they are without needing to understand the deeper meaning:", Options: []string{"Yes", "No"}},
		{QuestionID: 26, Question: "You like to think about abstract concepts and theories:", Options: []string{"Yes", "No"}},
		{QuestionID: 27, Question: "You find it hard to imagine the future clearly:", Options: []string{"Yes", "No"}},
		{QuestionID: 28, Question: "You focus more on what is real and what you can actually see or touch:", Options: []string{"Yes", "No"}},

		{QuestionID: 29, Question: "You make decisions mostly based on logic and objective analysis:", Options: []string{"Yes", "No"}},
		{QuestionID: 30, Question: "You find it difficult to comfort people who are distressed:", Options: []string{"Yes", "No"}},
		{QuestionID: 31, Question: "You are easily hurt by criticism:", Options: []string{"No", "Yes"}},
		{QuestionID: 32, Question: "You believe it is more important to maintain harmony in your relationships than to always be honest:", Options: []string{"No", "Yes"}},
		{QuestionID: 33, Question: "You prioritize being tactful over being truthful:", Options: []string{"No", "Yes"}},
		{QuestionID: 34, Question: "You care more about the people involved than the objective facts of the situation:", Options: []string{"No", "Yes"}},
		{QuestionID: 35, Question: "You are not bothered much by emotional movies or books:", Options: []string{"Yes", "No"}},
		{QuestionID: 36, Question: "You believe that fairness should be based on equal treatment for all, regardless of individual circumstances:", Options: []string{"Yes", "No"}},
		{QuestionID: 37, Question: "You are a person who is very empathetic and often takes on the emotions of those around you:", Options: []string{"No", "Yes"}},
		{QuestionID: 38, Question: "You find it hard to understand people who become emotional over sentimental things:", Options: []string{"Yes", "No"}},
		{QuestionID: 39, Question: "You find that you often think of what other people need or want before thinking of your own needs:", Options: []string{"No", "Yes"}},
		{QuestionID: 40, Question: "Your heart often rules your head:", Options: []string{"No", "Yes"}},
		{QuestionID: 41, Question: "You usually have a more important reason for doing something than just helping someone else on a whim:", Options: []string{"Yes", "No"}},
		{QuestionID: 42, Question: "You believe the most important thing is to fulfill your duties and obligations:", Options: []string{"Yes", "No"}},

		{QuestionID: 43, Question: "You are more of a spontaneous person than a structured person:", Options: []string{"No", "Yes"}},
		{QuestionID: 44, Question: "You find it hard to adapt quickly when circumstances change unexpectedly:", Options: []string{"Yes", "No"}},
		{QuestionID: 45, Question: "Your workspace is usually:", Options: []string{"Organized and clean", "Cluttered and chaotic"}},
		{QuestionID: 46, Question: "You prefer to have a plan before starting a new project or trip:", Options: []string{"Yes", "No"}},
		{QuestionID: 47, Question: "You tend to procrastinate:", Options: []string{"No", "Yes"}},
		{QuestionID: 48, Question: "You prefer to be spontaneous and go with the flow:", Options: []string{"No", "Yes"}},
		{QuestionID: 49, Question: "You find it stressful to keep many projects in progress at the same time:", Options: []string{"Yes", "No"}},
		{QuestionID: 50, Question: "You try to be on time to places and appointments:", Options: []string{"Yes", "No"}},
		{QuestionID: 51, Question: "You prefer to let the music play and enjoy the mood rather than analyzing the composition and technique:", Options: []string{"No", "Yes"}},
		{QuestionID: 52, Question: "You enjoy having a set schedule and routine:", Options: []string{"Yes", "No"}},
		{QuestionID: 53, Question: "You are more of a planner than an improviser:", Options: []string{"Yes", "No"}},
		{QuestionID: 54, Question: "You make to-do lists and prioritize them by importance:", Options: []string{"Yes", "No"}},
		{QuestionID: 55, Question: "You like having many projects ongoing at once over working on a single project at a time:", Options: []string{"Yes", "No"}},
		{QuestionID: 56, Question: "You tend to finish things or tidy up before moving on to something else:", Options: []string{"Yes", "No"}},

		{QuestionID: 57, Question: "You would rather go to a party with a friend than go alone:", Options: []string{"Yes", "No"}},
		{QuestionID: 58, Question: "You focus more on the overall picture rather than specific details:", Options: []string{"Yes", "No"}},
		{QuestionID: 59, Question: "You are less concerned with how other people feel and more concerned with the truth:", Options: []string{"Yes", "No"}},
		{QuestionID: 60, Question: "You like to keep your options open rather than locking into a firm plan:", Options: []string{"Yes", "No"}},
		{QuestionID: 61, Question: "You find it easy to introduce yourself to new people:", Options: []string{"Yes", "No"}},
		{QuestionID: 62, Question: "You are more concerned with what is real and actual than what could be:", Options: []string{"Yes", "No"}},
		{QuestionID: 63, Question: "You make decisions based on established principles rather than circumstances:", Options: []string{"Yes", "No"}},
		{QuestionID: 64, Question: "You like things to be settled and decided:", Options: []string{"Yes", "No"}},
		{QuestionID: 65, Question: "You spend time reflecting internally more than externally participating:", Options: []string{"No", "Yes"}},
		{QuestionID: 66, Question: "You take the straightforward, literal meaning of words over reading between the lines:", Options: []string{"Yes", "No"}},
		{QuestionID: 67, Question: "You are more guided by your heart than your head in decisions:", Options: []string{"No", "Yes"}},
		{QuestionID: 68, Question: "You prefer to keep moving and doing things rather than sitting still:", Options: []string{"Yes", "No"}},
		{QuestionID: 69, Question: "You get energized through social interaction and group activities:", Options: []string{"Yes", "No"}},
		{QuestionID: 70, Question: "You think too little about what things could mean compared to what they actually are:", Options: []string{"No", "Yes"}},
	}
}

func (s *MBTIService) GetMBTIQuestionsForAttempt(userID, attemptID string) ([]models.MBTITestQuestion, error) {
	registration, err := s.GetRegistrationByID(userID, attemptID)
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		return nil, errors.New("approved attempt not found")
	}
	return s.GetMBTIQuestions(), nil
}

func (s *MBTIService) RegisterForTest(userID, email string, req models.MBTITestRegistrationRequest) error {
	ctx := context.Background()

	// Reconcile stale states first so an expired approval never blocks re-registration.
	FinalizeExpiredForUser("mbti", userID)

	var existing models.MBTITestRegistration
	err := mbtiRegistrationCollection.FindOne(ctx, bson.M{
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

	if authsvc.EffectiveAge(user) < 18 {
		return errors.New("you must be at least 18 years old to take the MBTI test")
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
		studentType = "university"
	}

	registration := models.MBTITestRegistration{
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
	_, err = mbtiRegistrationCollection.InsertOne(ctx, registration)
	return err
}

func (s *MBTIService) GetUserRegistrationsPaged(userID, status, query string, page, limit int) ([]*models.MBTITestRegistration, int64, error) {
	FinalizeExpiredForUser("mbti", userID)
	return FindHistoryPage[models.MBTITestRegistration](mbtiRegistrationCollection, userID, status, query, page, limit)
}

func (s *MBTIService) GetUserRegistrations(userID string) ([]*models.MBTITestRegistration, error) {
	FinalizeExpiredForUser("mbti", userID)
	ctx := context.Background()
	var registrations []*models.MBTITestRegistration
	cursor, err := mbtiRegistrationCollection.Find(ctx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}
	return registrations, nil
}

func (s *MBTIService) GetRegistrationByID(userID, attemptID string) (*models.MBTITestRegistration, error) {
	var registration models.MBTITestRegistration
	err := mbtiRegistrationCollection.FindOne(context.Background(), bson.M{"user_id": userID, "_id": attemptID}).Decode(&registration)
	return &registration, err
}

func (s *MBTIService) GetUserRegistration(userID string) (*models.MBTITestRegistration, error) {
	registrations, err := s.GetUserRegistrations(userID)
	if err != nil {
		return nil, err
	}
	if len(registrations) == 0 {
		return nil, mongo.ErrNoDocuments
	}
	return registrations[0], nil
}

func (s *MBTIService) GetAllRegistrations(status string) ([]models.MBTITestRegistration, error) {
	ctx := context.Background()
	var registrations []models.MBTITestRegistration

	filter := bson.M{}
	if status == "approved" {
		filter["status"] = bson.M{"$in": []string{"approved", "in_progress"}}
	} else if status != "" {
		filter["status"] = status
	}

	cursor, err := mbtiRegistrationCollection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &registrations); err != nil {
		return nil, err
	}

	return registrations, nil
}

func (s *MBTIService) ApproveRegistration(registrationID, adminEmail string) error {
	ctx := context.Background()

	var registration models.MBTITestRegistration
	err := mbtiRegistrationCollection.FindOne(ctx, bson.M{"_id": registrationID}).Decode(&registration)
	if err != nil {
		return err
	}

	_, err = mbtiRegistrationCollection.UpdateOne(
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

	realtime.BroadcastMBTIApproval(registration.UserID)

	notifyDecision("mbti_registrations", registrationID, "MBTI Test", true, "")
	return nil
}

func (s *MBTIService) RejectRegistration(registrationID, reason string) error {
	ctx := context.Background()

	_, err := mbtiRegistrationCollection.UpdateOne(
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
		notifyDecision("mbti_registrations", registrationID, "MBTI Test", false, reason)
	}
	return err
}

// validateMBTICoverage requires every MBTI item to be answered before a type
// is generated. MBTI is a forced-choice inventory, so 5/70 answers cannot
// produce a trustworthy four-letter type. The attempt is not claimed when this
// fails; saved progress remains resumable.
func validateMBTICoverage(questionIDs []int, key map[int]mbtiKey) error {
	total := len(key)
	seen := map[int]bool{}
	for _, qid := range questionIDs {
		if _, ok := key[qid]; ok {
			seen[qid] = true
		}
	}
	if len(seen) < total {
		return NewUserError(fmt.Sprintf(
			"answer all %d questions before submitting the MBTI test (%d/%d answered)",
			total, len(seen), total))
	}
	return nil
}

func (s *MBTIService) SubmitTest(userID, email string, req models.MBTITestSubmitRequest) (*models.MBTITestResult, error) {
	ctx := context.Background()

	var registration models.MBTITestRegistration
	filter := bson.M{"user_id": userID, "status": bson.M{"$in": []string{"approved", "in_progress"}}}
	if req.AttemptID != "" {
		filter["_id"] = req.AttemptID
	}
	err := mbtiRegistrationCollection.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&registration)

	if err != nil {
		return nil, NewUserError("you must have an approved registration to take the test")
	}

	questions := s.GetMBTIQuestions()
	questionMap := make(map[int]models.MBTITestQuestion)
	for _, q := range questions {
		questionMap[q.QuestionID] = q
	}

	eiScore := 0
	snScore := 0
	tfScore := 0
	jpScore := 0

	key := mbtiScoringKey()

	var answers []models.MBTITestAnswer

	submitPairs := make([][2]int, 0, len(req.Answers))
	questionIDs := make([]int, 0, len(req.Answers))
	for _, a := range req.Answers {
		submitPairs = append(submitPairs, [2]int{a.QuestionID, a.SelectedOption})
		questionIDs = append(questionIDs, a.QuestionID)
	}
	if err := ValidateSubmitAnswers("mbti", submitPairs); err != nil {
		return nil, err
	}
	// A zero-answer (or dimension-incomplete) submission must never fall back
	// to the default INFP type. Every dimension needs at least one answer.
	if !req.AutoSubmit {
		if err := validateMBTICoverage(questionIDs, key); err != nil {
			return nil, err
		}
	} else if len(questionIDs) == 0 {
		// A timer auto-submit with nothing recorded cannot produce a type.
		return nil, NewUserError("no answers were recorded before the timer expired")
	}

	// Atomically claim the attempt so a concurrent double-submit cannot score twice.
	if err := claimAttempt(mbtiRegistrationCollection, registration.ID); err != nil {
		return nil, err
	}

	for _, ans := range req.Answers {
		question, exists := questionMap[ans.QuestionID]
		if !exists {
			// Release the claim on every post-claim error path, otherwise the
			// registration stays "submitting" forever and the student is stuck.
			releaseAttemptClaim(mbtiRegistrationCollection, registration.ID)
			return nil, fmt.Errorf("invalid question ID: %d", ans.QuestionID)
		}

		answers = append(answers, models.MBTITestAnswer{
			QuestionID:     ans.QuestionID,
			Question:       question.Question,
			SelectedOption: ans.SelectedOption,
			// MBTI is a personality inventory: no option is "correct". A negative
			// marker tells the result UI this answer is not graded, so it must not
			// render a ✓/✗ verdict (previously the zero-value 0 made every answer
			// look wrong and the report read "0 / N correct").
			CorrectOption: -1,
			IsCorrect:     true,
		})

		// Count toward the first letter of the dimension pair when the student
		// picked the first-pole option, otherwise toward the second letter.
		// Untagged question ids (should never happen) are ignored, not
		// miscounted.
		k, tagged := key[ans.QuestionID]
		if tagged {
			score := 1
			if ans.SelectedOption != k.firstPoleOption {
				score = -1
			}
			switch k.dimension {
			case "EI":
				eiScore += score
			case "SN":
				snScore += score
			case "TF":
				tfScore += score
			case "JP":
				jpScore += score
			}
		}
	}

	e_i := "I"
	if eiScore > 0 {
		e_i = "E"
	}

	s_n := "N"
	if snScore > 0 {
		s_n = "S"
	}

	t_f := "F"
	if tfScore > 0 {
		t_f = "T"
	}

	j_p := "P"
	if jpScore > 0 {
		j_p = "J"
	}

	personalityType := fmt.Sprintf("%s%s%s%s", e_i, s_n, t_f, j_p)
	interpretation := s.getMBTIInterpretation(personalityType)
	answeredCount := len(answers)
	incomplete := answeredCount < len(questions)
	if incomplete {
		interpretation = fmt.Sprintf("%s Provisional result: %d/%d questions answered before time expired.", interpretation, answeredCount, len(questions))
	}
	result := models.MBTITestResult{
		ID:                       primitive.NewObjectID().Hex(),
		UserID:                   userID,
		AttemptID:                registration.ID,
		Email:                    email,
		Name:                     registration.Name,
		Age:                      registration.Age,
		StudentType:              registration.StudentType,
		Answers:                  answers,
		MBTIType:                 personalityType,
		ExtroversionIntroversion: eiScore,
		SensingIntuition:         snScore,
		ThinkingFeeling:          tfScore,
		JudgingPerceiving:        jpScore,
		Interpretation:           interpretation,
		TotalTimeSpent:           req.TotalTimeSpent,
		Incomplete:               incomplete,
		AnsweredCount:            answeredCount,
		IsCompleted:              true,
		CompletedAt:              time.Now(),
		CreatedAt:                time.Now(),
		UpdatedAt:                time.Now(),
	}

	_, err = mbtiResultCollection.InsertOne(ctx, result)
	if err != nil {
		releaseAttemptClaim(mbtiRegistrationCollection, registration.ID)
		return nil, err
	}
	_, err = mbtiRegistrationCollection.UpdateOne(ctx, bson.M{"_id": registration.ID}, bson.M{"$set": bson.M{"status": "completed", "result_id": result.ID, "updated_at": time.Now()}})
	if err != nil {
		releaseAttemptClaim(mbtiRegistrationCollection, registration.ID)
		return nil, err
	}

	return &result, nil
}

func (s *MBTIService) getMBTIInterpretation(personalityType string) string {
	interpretations := map[string]string{
		"ISTJ": "The Logistician - Responsible and fact-oriented, with natural leadership in a structured environment.",
		"ISFJ": "The Defender - Dedicated and supportive, with strong organizational skills and loyalty.",
		"INFJ": "The Advocate - Insightful and principled, driven by a vision for a better future.",
		"INTJ": "The Architect - Strategic and independent, with a drive to improve systems and ideas.",
		"ISTP": "The Virtuoso - Logical and practical, focused on understanding how things work.",
		"ISFP": "The Adventurer - Artistic and sensitive, with a strong personal value system.",
		"INFP": "The Mediator - Idealistic and creative, deeply interested in understanding people and possibilities.",
		"INTP": "The Logician - Analytical and innovative, driven by curiosity and intellectual pursuits.",
		"ESTP": "The Entrepreneur - Energetic and pragmatic, with a natural ability to navigate challenges.",
		"ESFP": "The Entertainer - Outgoing and spontaneous, with a talent for bringing excitement to any situation.",
		"ENFP": "The Campaigner - Enthusiastic and imaginative, with a passion for new ideas and possibilities.",
		"ENTP": "The Debater - Intelligent and curious, with a love of debate and strategic thinking.",
		"ESTJ": "The Executive - Efficient and organized, with natural leadership and dedication to duty.",
		"ESFJ": "The Consul - Conscientious and responsible, with a focus on group harmony and tradition.",
		"ENFJ": "The Protagonist - Natural leaders with charisma and a strong drive to help others succeed.",
		"ENTJ": "The Commander - Strategic and commanding, with a natural gift for long-term planning.",
	}

	if interpretation, exists := interpretations[personalityType]; exists {
		return interpretation
	}

	return "Your personality type provides unique strengths and perspectives valuable in various aspects of life and career."
}

func (s *MBTIService) GetUserResults(userID string) ([]*models.MBTITestResult, error) {
	ctx := context.Background()
	var results []*models.MBTITestResult
	cursor, err := mbtiResultCollection.Find(ctx, bson.M{"user_id": userID, "is_completed": true}, options.Find().SetSort(bson.D{{Key: "completed_at", Value: -1}}))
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
func (s *MBTIService) ListAllRegistrationsPaged(status, query string, page, limit int) ([]*models.MBTITestRegistration, int64, error) {
	return FindAdminRegistrationsPage[models.MBTITestRegistration](mbtiRegistrationCollection, status, query, page, limit)
}

// ListAllResultsPaged powers the admin results table.
func (s *MBTIService) ListAllResultsPaged(query string, page, limit int) ([]*models.MBTITestResult, int64, error) {
	return FindAdminResultsPage[models.MBTITestResult](mbtiResultCollection, query, page, limit)
}

func (s *MBTIService) GetAllResults() ([]models.MBTITestResult, error) {
	ctx := context.Background()
	var results []models.MBTITestResult

	cursor, err := mbtiResultCollection.Find(ctx, bson.M{"is_completed": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err = cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	return results, nil
}

func (s *MBTIService) GetResultByID(resultID string) (*models.MBTITestResult, error) {
	ctx := context.Background()
	var result models.MBTITestResult

	err := mbtiResultCollection.FindOne(ctx, bson.M{"_id": resultID}).Decode(&result)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, errors.New("result not found")
		}
		return nil, err
	}

	return &result, nil
}
