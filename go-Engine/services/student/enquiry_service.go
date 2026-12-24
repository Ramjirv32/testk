package studentsvc

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrEnquiryName    = errors.New("please enter your name")
	ErrEnquiryEmail   = errors.New("please enter a valid email address")
	ErrEnquiryMessage = errors.New("please enter a message")
)

// CreateEnquiry stores a Get In Touch / university enquiry.
func CreateEnquiry(userID, userEmail string, req models.EnquiryRequest) (*models.Enquiry, error) {
	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		email = strings.TrimSpace(strings.ToLower(userEmail))
	}
	phone := strings.TrimSpace(req.PhoneNumber)
	if phone == "" {
		phone = strings.TrimSpace(req.Phone)
	}
	subject := strings.TrimSpace(req.Subject)
	about := strings.TrimSpace(req.EnquireAbout)
	if about == "" {
		about = subject
	}

	if name == "" {
		return nil, ErrEnquiryName
	}
	if email == "" || !strings.Contains(email, "@") {
		return nil, ErrEnquiryEmail
	}
	if strings.TrimSpace(req.Message) == "" {
		return nil, ErrEnquiryMessage
	}

	enquiry := &models.Enquiry{
		ID:           newID(),
		UserID:       userID,
		Name:         name,
		Email:        email,
		PhoneNumber:  phone,
		Subject:      subject,
		Message:      strings.TrimSpace(req.Message),
		EnquireAbout: about,
		UniversityID: strings.TrimSpace(req.UniversityID),
		Status:       "new",
		CreatedAt:    time.Now().UTC(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := config.EnquiriesCollection.InsertOne(ctx, enquiry); err != nil {
		return nil, err
	}

	// Notify the team so a new enquiry is never missed. Delivery is best-effort.
	if adminEmail := strings.TrimSpace(os.Getenv("ADMIN_EMAIL")); adminEmail != "" {
		subject := enquiry.Subject
		if subject == "" {
			subject = enquiry.EnquireAbout
		}
		if subject == "" {
			subject = "Website enquiry"
		}
		go func() {
			svc := messaging.NewEmailService()
			_ = svc.SendAdminNewEnquiryEmail(adminEmail, enquiry.Name, enquiry.Email, enquiry.PhoneNumber, subject, enquiry.Message)
		}()
	}
	return enquiry, nil
}

// ListEnquiriesForUser returns the student's own enquiries, newest first, so
// the dashboard can show the admin's replies.
func ListEnquiriesForUser(userID string) ([]models.Enquiry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cur, err := config.EnquiriesCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(100))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make([]models.Enquiry, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListEnquiriesPaged returns one page of the student's enquiries plus the total
// matching the filters.
func ListEnquiriesPaged(userID string, q ListQuery) ([]models.Enquiry, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{"user_id": userID}
	if clause := q.createdAtClause(); clause != nil {
		filter["created_at"] = clause
	}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	if q.Q != "" {
		rx := contains(q.Q)
		filter["$or"] = []bson.M{
			{"subject": rx},
			{"message": rx},
			{"enquire_about": rx},
			{"university_id": rx},
			{"admin_reply": rx},
		}
	}

	total, err := config.EnquiriesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	cur, err := config.EnquiriesCollection.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(q.Skip()).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	out := make([]models.Enquiry, 0, q.PageSize)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
