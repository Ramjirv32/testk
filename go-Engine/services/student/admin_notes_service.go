package studentsvc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// StudentNote is an internal admin note. It is never shown to the student.
type StudentNote struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	UserID    string    `json:"user_id" bson:"user_id"`
	Note      string    `json:"note" bson:"note"`
	CreatedBy string    `json:"created_by" bson:"created_by"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}

var ErrNoteEmpty = errors.New("note cannot be empty")
var ErrNoteTooLong = errors.New("note is too long (maximum 5000 characters)")

func notesCollection() *mongo.Collection { return config.TruDB.Collection("student_notes") }

func ListStudentNotes(userID string) ([]StudentNote, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cur, err := notesCollection().Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(200))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]StudentNote, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func AddStudentNote(userID, note, by string) (*StudentNote, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, ErrNoteEmpty
	}
	if len(note) > 5000 {
		return nil, ErrNoteTooLong
	}
	n := &StudentNote{
		ID:        primitive.NewObjectID().Hex(),
		UserID:    userID,
		Note:      note,
		CreatedBy: by,
		CreatedAt: time.Now().UTC(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := notesCollection().InsertOne(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

func DeleteStudentNote(userID, noteID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := notesCollection().DeleteOne(ctx, bson.M{"_id": noteID, "user_id": userID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		if oid, convErr := primitive.ObjectIDFromHex(noteID); convErr == nil {
			res, err = notesCollection().DeleteOne(ctx, bson.M{"_id": oid, "user_id": userID})
			if err != nil {
				return err
			}
		}
	}
	if res.DeletedCount == 0 {
		return errors.New("note not found")
	}
	return nil
}

// EmailStudent sends an admin-authored message to the student's address.
// ErrStudentEmailContent marks a rejected admin email because the content is
// missing or too long — a client error, not an SMTP failure.
var ErrStudentEmailContent = errors.New("invalid email content")

func EmailStudent(userID, subject, message string) error {
	subject = strings.TrimSpace(subject)
	message = strings.TrimSpace(message)
	if subject == "" || message == "" {
		return fmt.Errorf("%w: subject and message are required", ErrStudentEmailContent)
	}
	if len(subject) > 200 || len(message) > 10000 {
		return fmt.Errorf("%w: subject or message is too long", ErrStudentEmailContent)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrStudentNotFound
		}
		return err
	}
	if user.Email == "" {
		return errors.New("this student has no email address")
	}
	return messaging.NewEmailService().SendCustomStudentEmail(user.Email, user.Name, subject, message)
}

// ResendVerification rotates the verification token and emails the link again.
func ResendVerification(userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var user models.User
	if err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrStudentNotFound
		}
		return err
	}
	if user.IsVerified {
		return errors.New("this student is already verified")
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	token := hex.EncodeToString(buf)
	if _, err := config.UserCollection.UpdateOne(ctx, bson.M{"_id": userID},
		bson.M{"$set": bson.M{
			"verification_token":        token,
			"verification_token_expiry": time.Now().UTC().Add(48 * time.Hour),
			"updated_at":                time.Now().UTC(),
		}}); err != nil {
		return err
	}
	return messaging.NewEmailService().SendVerificationEmail(user.Email, token)
}
