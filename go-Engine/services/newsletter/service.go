package newsletter

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrInvalidEmail = errors.New("please enter a valid email address")
	ErrNotFound     = errors.New("subscriber not found")
)

var emailRe = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,24}$`)

// Subscribe stores an email idempotently. A repeat signup reports success so
// the form never leaks whether an address is already on the list.
func Subscribe(email, source, ip string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 || !emailRe.MatchString(email) {
		return ErrInvalidEmail
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	_, err := config.NewsletterCollection.UpdateOne(ctx,
		bson.M{"email": email},
		bson.M{
			"$setOnInsert": bson.M{
				"_id":        primitive.NewObjectID().Hex(),
				"email":      email,
				"source":     strings.TrimSpace(source),
				"ip":         ip,
				"created_at": time.Now().UTC(),
			},
		},
		options.Update().SetUpsert(true).SetCollation(&options.Collation{Locale: "en", Strength: 2}))
	if err != nil && mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

func List(query string, page, limit int) ([]models.NewsletterSubscriber, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		filter["email"] = bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
	}
	total, err := config.NewsletterCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	cur, err := config.NewsletterCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := make([]models.NewsletterSubscriber, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func Delete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := config.NewsletterCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			res, err = config.NewsletterCollection.DeleteOne(ctx, bson.M{"_id": oid})
			if err != nil {
				return err
			}
		}
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}
