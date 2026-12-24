// Package pagination holds small Mongo helpers shared by the admin list
// endpoints. Filtering and paging happen in the database so only one page of
// documents is ever transferred.
package pagination

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Find returns one page of T plus the total number of matching documents.
// A nil sort defaults to newest-first by created_at.
func Find[T any](coll *mongo.Collection, filter bson.M, sort bson.D, page, limit int) ([]T, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if sort == nil {
		sort = bson.D{{Key: "created_at", Value: -1}}
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}

	cur, err := coll.Find(ctx, filter,
		options.Find().
			SetSort(sort).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	items := make([]T, 0, limit)
	if err := cur.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
