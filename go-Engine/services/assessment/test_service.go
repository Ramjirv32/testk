package assessmentsvc

import (
	"context"
	"gobackend/config"
	"gobackend/models"
	"gobackend/services/pagination"
	"math"
	"regexp"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func GetUserTestResult(userID string, testType models.TestType) (*models.TestResult, error) {
	var collection *mongo.Collection
	if testType == models.MVTITest {
		collection = config.MBTIResultsCollection
	} else {
		collection = config.CognitiveResultsCollection
	}

	var result models.TestResult
	err := collection.FindOne(context.TODO(), bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.D{{Key: "completed_at", Value: -1}, {Key: "created_at", Value: -1}})).Decode(&result)
	if err != nil {
		return nil, err
	}
	normalizeLegacyCognitiveResult(&result, testType)

	return &result, nil
}

func GetAllTestResults(testType models.TestType) ([]models.TestResult, error) {
	var collection *mongo.Collection
	if testType == models.MVTITest {
		collection = config.MBTIResultsCollection
	} else {
		collection = config.CognitiveResultsCollection
	}

	var results []models.TestResult
	cursor, err := collection.Find(context.TODO(), bson.M{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(context.TODO())

	if err = cursor.All(context.TODO(), &results); err != nil {
		return nil, err
	}
	for i := range results {
		normalizeLegacyCognitiveResult(&results[i], testType)
	}

	return results, nil
}

// GetTestResultsPage pages the MVTI/cognitive admin report with an optional
// identity search, newest first.
func GetTestResultsPage(testType models.TestType, query string, page, limit int) ([]models.TestResult, int64, error) {
	var collection *mongo.Collection
	if testType == models.MVTITest {
		collection = config.MBTIResultsCollection
	} else {
		collection = config.CognitiveResultsCollection
	}

	filter := bson.M{}
	if query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}
		filter["$or"] = []bson.M{{"email": rx}, {"name": rx}, {"mbti_type": rx}}
	}
	items, total, err := pagination.Find[models.TestResult](collection, filter,
		bson.D{{Key: "completed_at", Value: -1}}, page, limit)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		normalizeLegacyCognitiveResult(&items[i], testType)
	}
	return items, total, nil
}

func CheckTestCompletion(userID string, testType models.TestType) (bool, error) {
	var collection *mongo.Collection
	if testType == models.MVTITest {
		collection = config.MBTIResultsCollection
	} else {
		collection = config.CognitiveResultsCollection
	}

	count, err := collection.CountDocuments(context.TODO(), bson.M{"user_id": userID, "is_completed": true})
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func GetTestResultByID(resultID string, testType models.TestType) (*models.TestResult, error) {
	var collection *mongo.Collection
	if testType == models.MVTITest {
		collection = config.MBTIResultsCollection
	} else {
		collection = config.CognitiveResultsCollection
	}

	var result models.TestResult
	err := collection.FindOne(context.TODO(), bson.M{"_id": resultID}).Decode(&result)
	if err != nil {
		return nil, err
	}
	normalizeLegacyCognitiveResult(&result, testType)

	return &result, nil
}

// normalizeLegacyCognitiveResult repairs rows written before max_score was
// populated. Cognitive total_score is a percentage out of 100 in that legacy
// shape, so 78/0 becomes 78/100.
func normalizeLegacyCognitiveResult(result *models.TestResult, testType models.TestType) {
	if result == nil || testType != models.CognitiveTest {
		return
	}
	if result.MaxScore <= 0 {
		result.MaxScore = 100
		if result.Percentage <= 0 {
			result.Percentage = math.Round(float64(result.TotalScore))
		}
	}
	if result.Percentage <= 0 && result.MaxScore > 0 {
		result.Percentage = math.Round(float64(result.TotalScore) / float64(result.MaxScore) * 100)
	}
}
