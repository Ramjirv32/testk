package assessmentsvc

import (
	"context"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// historyFilter builds the Mongo filter shared by every assessment's
// registration history: one user, an optional status group, and an optional
// case-insensitive search across the visible row fields.
func historyFilter(userID, status, query string) bson.M {
	filter := bson.M{"user_id": userID}
	switch status {
	case "pending":
		filter["status"] = "pending"
	case "approved":
		filter["status"] = bson.M{"$in": []string{"approved", "in_progress"}}
	case "completed":
		filter["status"] = bson.M{"$in": []string{"completed", "terminated"}}
	case "rejected":
		filter["status"] = "rejected"
	}
	if query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}
		filter["$or"] = bson.A{
			bson.M{"status": rx},
			bson.M{"reason": rx},
			bson.M{"result_id": rx},
			bson.M{"email": rx},
			bson.M{"name": rx},
		}
	}
	return filter
}

// FindHistoryPage returns one page of registrations plus the total match count.
// Filtering, search and paging all happen in MongoDB so a user with thousands
// of attempts still loads only `limit` rows.
func FindHistoryPage[T any](coll *mongo.Collection, userID, status, query string, page, limit int) ([]*T, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := historyFilter(userID, status, query)
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(int64((page - 1) * limit)).
		SetLimit(int64(limit))

	cursor, err := coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*T
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// adminRegistrationFilter is the admin-side equivalent of historyFilter: every
// user, an optional exact status, and an optional search over identity fields.
func adminRegistrationFilter(status, query string) bson.M {
	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	if query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}
		filter["$or"] = bson.A{
			bson.M{"status": rx},
			bson.M{"reason": rx},
			bson.M{"email": rx},
			bson.M{"name": rx},
			bson.M{"user_id": rx},
		}
	}
	return filter
}

// FindAdminRegistrationsPage is FindHistoryPage without the user scope, used by
// the admin approval tables.
func FindAdminRegistrationsPage[T any](coll *mongo.Collection, status, query string, page, limit int) ([]*T, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := adminRegistrationFilter(status, query)
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cursor, err := coll.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*T
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// FindAdminResultsPage pages completed results for the admin report tables.
func FindAdminResultsPage[T any](coll *mongo.Collection, query string, page, limit int) ([]*T, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{"is_completed": true}
	if query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}
		filter["$or"] = bson.A{
			bson.M{"email": rx},
			bson.M{"name": rx},
			bson.M{"user_email": rx},
			bson.M{"user_name": rx},
			bson.M{"mbti_type": rx},
			bson.M{"top_category": rx},
		}
	}

	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cursor, err := coll.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "completed_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*T
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
