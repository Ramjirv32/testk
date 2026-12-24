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
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrAttendanceName     = errors.New("please enter an attendance name")
	ErrAttendanceExists   = errors.New("an attendance option with this name already exists")
	ErrAttendanceNotFound = errors.New("attendance option not found")
	ErrCollegeNotFound    = errors.New("college not found")
)

// attendanceSeed is the canonical study-mode list. Laravel's attendances table
// was an empty admin-managed master; seeding the common values makes the
// column usable on a fresh database without inventing per-college data.
var attendanceSeed = []models.Attendance{
	{Name: "Full Time", Description: "On-campus study with a full course load"},
	{Name: "Part Time", Description: "Study alongside work with a reduced course load"},
	{Name: "Online", Description: "Fully online delivery"},
	{Name: "Hybrid", Description: "Mix of on-campus and online delivery"},
}

func EnsureAttendanceMaster(ctx context.Context) error {
	n, err := config.AttendancesCollection.CountDocuments(ctx, bson.M{})
	if err != nil || n > 0 {
		return err
	}
	now := time.Now().UTC()
	docs := make([]interface{}, 0, len(attendanceSeed))
	for i, a := range attendanceSeed {
		docs = append(docs, models.Attendance{
			ID:          newID(),
			Name:        a.Name,
			Description: a.Description,
			Status:      "active",
			CreatedAt:   now.Add(time.Duration(i) * time.Millisecond),
			UpdatedAt:   now,
		})
	}
	_, err = config.AttendancesCollection.InsertMany(ctx, docs)
	return err
}

func ListAttendances(query string, page, limit int) ([]models.Attendance, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{{"name": rx}, {"description": rx}}
	}

	total, err := config.AttendancesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.AttendancesCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "name", Value: 1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	out := make([]models.Attendance, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func CreateAttendance(req models.AttendanceRequest) (*models.Attendance, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrAttendanceName
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exists, err := attendanceNameExists(ctx, name, "")
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAttendanceExists
	}

	now := time.Now().UTC()
	a := &models.Attendance{
		ID:          newID(),
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Status:      normaliseAttendanceStatus(req.Status),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err := config.AttendancesCollection.InsertOne(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func UpdateAttendance(id string, req models.AttendanceRequest) (*models.Attendance, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrAttendanceName
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var a models.Attendance
	if err := config.AttendancesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&a); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrAttendanceNotFound
		}
		return nil, err
	}

	exists, err := attendanceNameExists(ctx, name, id)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAttendanceExists
	}

	a.Name = name
	a.Description = strings.TrimSpace(req.Description)
	a.Status = normaliseAttendanceStatus(req.Status)
	a.UpdatedAt = time.Now().UTC()
	if _, err := config.AttendancesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": a}); err != nil {
		return nil, err
	}
	return &a, nil
}

func DeleteAttendance(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := config.AttendancesCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrAttendanceNotFound
	}

	// Keep the pivot rows consistent: drop the option from every college.
	_, err = config.CollegeAttendancesCollection.UpdateMany(ctx,
		bson.M{"attendance_ids": id},
		bson.M{"$pull": bson.M{"attendance_ids": id}},
	)
	return err
}

// SearchColleges powers the mapping picker. 6,372 colleges is far too many for
// a plain select, so the admin types a name and gets the top matches.
func SearchColleges(q string) ([]models.CollegeOption, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	term := strings.TrimSpace(q)
	if term == "" {
		return []models.CollegeOption{}, nil
	}

	filter := bson.M{"college_name": bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}}
	cur, err := config.CollegeCollection.Find(ctx, filter,
		options.Find().
			SetProjection(bson.M{"college_name": 1, "country": 1}).
			SetSort(bson.D{{Key: "college_name", Value: 1}}).
			SetLimit(20))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make([]models.CollegeOption, 0, 20)
	for cur.Next(ctx) {
		var doc struct {
			ID      interface{} `bson:"_id"`
			Name    string      `bson:"college_name"`
			Country string      `bson:"country"`
		}
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		if doc.Name == "" {
			continue
		}
		label := doc.Name
		if doc.Country != "" {
			label += " — " + doc.Country
		}
		out = append(out, models.CollegeOption{ID: idString(doc.ID), Name: label})
	}
	return out, cur.Err()
}

func GetCollegeAttendance(name string) (*models.CollegeAttendance, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	collegeID, collegeName, err := findCollege(ctx, name)
	if err != nil {
		return nil, err
	}

	var link models.CollegeAttendance
	err = config.CollegeAttendancesCollection.FindOne(ctx, bson.M{"_id": collegeID}).Decode(&link)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	link.CollegeID = collegeID
	link.CollegeName = collegeName
	if link.AttendanceIDs == nil {
		link.AttendanceIDs = []string{}
	}
	return &link, nil
}

func SetCollegeAttendance(req models.CollegeAttendanceRequest) (*models.CollegeAttendance, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	collegeID, collegeName, err := findCollege(ctx, req.CollegeName)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(req.AttendanceIDs))
	seen := map[string]bool{}
	for _, id := range req.AttendanceIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}

	if len(ids) > 0 {
		n, err := config.AttendancesCollection.CountDocuments(ctx, bson.M{"_id": bson.M{"$in": ids}})
		if err != nil {
			return nil, err
		}
		if int(n) != len(ids) {
			return nil, ErrAttendanceNotFound
		}
	}

	link := models.CollegeAttendance{
		CollegeID:     collegeID,
		CollegeName:   collegeName,
		AttendanceIDs: ids,
		UpdatedAt:     time.Now().UTC(),
	}
	_, err = config.CollegeAttendancesCollection.UpdateOne(ctx,
		bson.M{"_id": collegeID},
		bson.M{"$set": link},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		return nil, err
	}
	return &link, nil
}

// attendanceNamesForCollegeIDs returns the mapped attendance labels per
// college id. Missing entries mean "not mapped yet".
func attendanceNamesForCollegeIDs(ctx context.Context, ids []string) map[string][]string {
	if len(ids) == 0 {
		return map[string][]string{}
	}

	cur, err := config.CollegeAttendancesCollection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return map[string][]string{}
	}
	defer cur.Close(ctx)

	links := make([]models.CollegeAttendance, 0, len(ids))
	if err := cur.All(ctx, &links); err != nil {
		return map[string][]string{}
	}

	allIDs := make([]string, 0)
	for _, l := range links {
		allIDs = append(allIDs, l.AttendanceIDs...)
	}
	if len(allIDs) == 0 {
		return map[string][]string{}
	}

	ac, err := config.AttendancesCollection.Find(ctx, bson.M{"_id": bson.M{"$in": allIDs}})
	if err != nil {
		return map[string][]string{}
	}
	defer ac.Close(ctx)

	names := map[string]string{}
	for ac.Next(ctx) {
		var a models.Attendance
		if ac.Decode(&a) == nil {
			names[a.ID] = a.Name
		}
	}

	out := make(map[string][]string, len(links))
	for _, l := range links {
		labels := make([]string, 0, len(l.AttendanceIDs))
		for _, id := range l.AttendanceIDs {
			if n := names[id]; n != "" {
				labels = append(labels, n)
			}
		}
		if len(labels) > 0 {
			out[l.CollegeID] = labels
		}
	}
	return out
}

func findCollege(ctx context.Context, name string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", ErrCollegeNotFound
	}

	filter := bson.M{"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}}
	if oid, err := primitive.ObjectIDFromHex(name); err == nil {
		filter = bson.M{"$or": []bson.M{
			{"_id": oid},
			{"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}},
		}}
	}

	var doc struct {
		ID   interface{} `bson:"_id"`
		Name string      `bson:"college_name"`
	}
	err := config.CollegeCollection.FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"college_name": 1})).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return "", "", ErrCollegeNotFound
		}
		return "", "", err
	}
	return idString(doc.ID), doc.Name, nil
}

func attendanceNameExists(ctx context.Context, name, exceptID string) (bool, error) {
	filter := bson.M{"name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}}
	if exceptID != "" {
		filter["_id"] = bson.M{"$ne": exceptID}
	}
	n, err := config.AttendancesCollection.CountDocuments(ctx, filter)
	return n > 0, err
}

func normaliseAttendanceStatus(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), "inactive") {
		return "inactive"
	}
	return "active"
}

// AdminListCollegeMappings returns every college that has attendance types
// mapped, newest first, with the attendance names resolved for display.
func AdminListCollegeMappings(query string, page, limit int) ([]models.CollegeMappingRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		filter["college_name"] = bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
	}

	total, err := config.CollegeAttendancesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}

	cur, err := config.CollegeAttendancesCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "updated_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	links := make([]models.CollegeAttendance, 0)
	if err := cur.All(ctx, &links); err != nil {
		return nil, 0, err
	}

	ids := make([]string, 0)
	for _, l := range links {
		ids = append(ids, l.AttendanceIDs...)
	}
	names := map[string]string{}
	if len(ids) > 0 {
		ac, err := config.AttendancesCollection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
		if err == nil {
			for ac.Next(ctx) {
				var a models.Attendance
				if ac.Decode(&a) == nil {
					names[a.ID] = a.Name
				}
			}
			ac.Close(ctx)
		}
	}

	rows := make([]models.CollegeMappingRow, 0, len(links))
	for _, l := range links {
		resolved := make([]string, 0, len(l.AttendanceIDs))
		for _, id := range l.AttendanceIDs {
			if n := names[id]; n != "" {
				resolved = append(resolved, n)
			} else {
				resolved = append(resolved, id)
			}
		}
		rows = append(rows, models.CollegeMappingRow{
			CollegeID: l.CollegeID, CollegeName: l.CollegeName,
			AttendanceIDs: l.AttendanceIDs, AttendanceNames: resolved,
			UpdatedAt: l.UpdatedAt,
		})
	}
	return rows, total, nil
}
