package studentsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrEnquiryNotFound = errors.New("enquiry not found")

// AdminListEnquiries mirrors EnquireDetailsController::index and
// universityEnquireDetails: contact enquiries are the rows without a
// university, university enquiries are the rows with one.
func AdminListEnquiries(kind, query, status string, page, limit int) ([]models.AdminEnquiryRow, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	empty := bson.M{"$or": []bson.M{
		{"university_id": bson.M{"$exists": false}},
		{"university_id": ""},
		{"university_id": nil},
	}}
	filter := empty
	if kind == "university" {
		filter = bson.M{"university_id": bson.M{"$nin": []interface{}{"", nil}}}
	}
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" {
		filter["status"] = st
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexpQuote(term), "$options": "i"}
		filter["$and"] = []bson.M{{"$or": []bson.M{
			{"name": rx}, {"email": rx}, {"subject": rx}, {"message": rx}, {"phone_number": rx},
		}}}
	}

	total, err := config.EnquiriesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.EnquiriesCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	enquiries := make([]models.Enquiry, 0)
	if err := cur.All(ctx, &enquiries); err != nil {
		return nil, 0, err
	}

	userIDs := make([]string, 0, len(enquiries))
	universityIDs := make([]primitive.ObjectID, 0, len(enquiries))
	universityNames := make([]string, 0, len(enquiries))
	for _, e := range enquiries {
		if e.UserID != "" {
			userIDs = append(userIDs, e.UserID)
		}
		if e.UniversityID != "" {
			if oid, err := primitive.ObjectIDFromHex(e.UniversityID); err == nil {
				universityIDs = append(universityIDs, oid)
			} else {
				universityNames = append(universityNames, e.UniversityID)
			}
		}
	}

	users := map[string]string{}
	if len(userIDs) > 0 {
		uc, err := config.UserCollection.Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
		if err == nil {
			defer uc.Close(ctx)
			for uc.Next(ctx) {
				var u struct {
					ID    string `bson:"_id"`
					Name  string `bson:"name"`
					Email string `bson:"email"`
				}
				if uc.Decode(&u) == nil {
					label := u.Name
					if label == "" {
						label = u.Email
					}
					users[u.ID] = label
				}
			}
		}
	}

	colleges := map[string]string{}
	if len(universityIDs) > 0 || len(universityNames) > 0 {
		or := make([]bson.M, 0, 2)
		if len(universityIDs) > 0 {
			or = append(or, bson.M{"_id": bson.M{"$in": universityIDs}})
		}
		for _, name := range universityNames {
			or = append(or, bson.M{"college_name": bson.M{"$regex": "^" + regexpQuote(name) + "$", "$options": "i"}})
		}
		cc, err := config.CollegeCollection.Find(ctx, bson.M{"$or": or}, options.Find().SetProjection(bson.M{"college_name": 1}))
		if err == nil {
			defer cc.Close(ctx)
			for cc.Next(ctx) {
				var c struct {
					ID   interface{} `bson:"_id"`
					Name string      `bson:"college_name"`
				}
				if cc.Decode(&c) == nil {
					colleges[idString(c.ID)] = c.Name
				}
			}
		}
	}

	rows := make([]models.AdminEnquiryRow, 0, len(enquiries))
	for _, e := range enquiries {
		univName := colleges[e.UniversityID]
		if univName == "" {
			univName = e.UniversityID
		}
		rows = append(rows, models.AdminEnquiryRow{
			ID:             e.ID,
			Name:           e.Name,
			Email:          e.Email,
			PhoneNumber:    e.PhoneNumber,
			Subject:        e.Subject,
			Message:        e.Message,
			EnquireAbout:   e.EnquireAbout,
			Status:         e.Status,
			UniversityID:   e.UniversityID,
			UniversityName: univName,
			RegisteredUser: users[e.UserID],
			CreatedAt:      e.CreatedAt,
			AdminReply:     e.AdminReply,
			RepliedAt:      e.RepliedAt,
			RepliedBy:      e.RepliedBy,
		})
	}
	return rows, total, nil
}

func DeleteEnquiry(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := config.EnquiriesCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		// Legacy rows may carry an ObjectID _id instead of a string.
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			res, err = config.EnquiriesCollection.DeleteOne(ctx, bson.M{"_id": oid})
			if err != nil {
				return err
			}
		}
	}
	if res.DeletedCount == 0 {
		return ErrEnquiryNotFound
	}
	return nil
}

var ErrEnquiryStatus = errors.New("invalid enquiry status")

// UpdateEnquiryStatus moves an enquiry through new → read → replied → closed.
func UpdateEnquiryStatus(id, status string) error {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "new", "read", "replied", "closed":
	default:
		return ErrEnquiryStatus
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := config.EnquiriesCollection.UpdateOne(ctx, bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": status, "updated_at": time.Now().UTC()}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			res, err = config.EnquiriesCollection.UpdateOne(ctx, bson.M{"_id": oid},
				bson.M{"$set": bson.M{"status": status, "updated_at": time.Now().UTC()}})
			if err != nil {
				return err
			}
		}
	}
	if res.MatchedCount == 0 {
		return ErrEnquiryNotFound
	}

	return nil
}

// AdminReplyEnquiry stores the admin's reply and marks the enquiry replied.
// The reply is persisted on the document; delivery by email depends on SMTP.
func AdminReplyEnquiry(id, reply, by string) error {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return errors.New("reply cannot be empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var enquiry models.Enquiry
	_ = config.EnquiriesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&enquiry)
	if enquiry.ID == "" {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			_ = config.EnquiriesCollection.FindOne(ctx, bson.M{"_id": oid}).Decode(&enquiry)
		}
	}

	now := time.Now().UTC()
	update := bson.M{"$set": bson.M{
		"admin_reply": reply,
		"replied_at":  now,
		"replied_by":  by,
		"status":      "replied",
		"updated_at":  now,
	}}
	res, err := config.EnquiriesCollection.UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			res, err = config.EnquiriesCollection.UpdateOne(ctx, bson.M{"_id": oid}, update)
			if err != nil {
				return err
			}
		}
	}
	if res.MatchedCount == 0 {
		return ErrEnquiryNotFound
	}

	if enquiry.Email != "" {
		subject := enquiry.Subject
		if subject == "" {
			subject = enquiry.EnquireAbout
		}
		go func() {
			svc := messaging.NewEmailService()
			if err := svc.SendEnquiryReplyEmail(enquiry.Email, enquiry.Name, subject, reply); err != nil {
				fmt.Printf("enquiry reply email failed: %v\n", err)
			}
		}()
	}
	return nil
}
