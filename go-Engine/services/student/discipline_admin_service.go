package studentsvc

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrDisciplineName     = errors.New("please enter a discipline name")
	ErrDisciplineExists   = errors.New("a discipline with this name already exists")
	ErrDisciplineNotFound = errors.New("discipline not found")
)

func AdminListDisciplines(query string, page, limit int) ([]models.Discipline, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{{"name": rx}, {"keywords": rx}}
	}

	total, err := config.DisciplinesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.DisciplinesCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "name", Value: 1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := make([]models.Discipline, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func CreateDiscipline(name string, keywords []string, status int) (*models.Discipline, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrDisciplineName
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if n, _ := config.DisciplinesCollection.CountDocuments(ctx, bson.M{"name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}}); n > 0 {
		return nil, ErrDisciplineExists
	}
	row := &models.Discipline{
		ID: newID(), Name: name, Keywords: keywords, Status: status,
	}
	if _, err := config.DisciplinesCollection.InsertOne(ctx, row); err != nil {
		return nil, err
	}
	return row, nil
}

func UpdateDiscipline(id, name string, keywords []string, status int) (*models.Discipline, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrDisciplineName
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var row models.Discipline
	if err := config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&row); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrDisciplineNotFound
		}
		return nil, err
	}
	if n, _ := config.DisciplinesCollection.CountDocuments(ctx, bson.M{"name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}, "_id": bson.M{"$ne": id}}); n > 0 {
		return nil, ErrDisciplineExists
	}
	row.Name = name
	row.Keywords = keywords
	row.Status = status
	_, err := config.DisciplinesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": row})
	return &row, err
}

func DeleteDiscipline(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := config.DisciplinesCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrDisciplineNotFound
	}
	return nil
}
