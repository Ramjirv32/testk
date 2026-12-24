// Command setpassword sets a student's password (support operation).
// Usage: go run ./cmd/setpassword -email x@y.com -password 'NewPass1'
package main

import (
	"context"
	"flag"
	"log"
	"time"

	"gobackend/config"
	authsvc "gobackend/services/auth"
	"gobackend/services/authstate"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
)

func main() {
	email := flag.String("email", "", "account email")
	password := flag.String("password", "", "new password")
	flag.Parse()
	if *email == "" || *password == "" {
		log.Fatal("-email and -password are required")
	}
	if msg := authsvc.ValidatePasswordStrength(*password); msg != "" {
		log.Fatalf("weak password: %s", msg)
	}
	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	hash, err := authsvc.HashPassword(*password)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := config.UserCollection.UpdateOne(ctx, bson.M{"email": *email}, bson.M{
		"$set": bson.M{
			"password":             hash,
			"requirePasswordReset": false,
			"updated_at":           time.Now().UTC(),
		},
		"$inc": bson.M{"authVersion": 1},
	})
	if err != nil {
		log.Fatal(err)
	}
	if res.MatchedCount == 0 {
		log.Fatal("no account with that email")
	}
	var row struct {
		ID string `bson:"_id"`
	}
	if err := config.UserCollection.FindOne(ctx, bson.M{"email": *email}).Decode(&row); err == nil {
		authstate.Invalidate(ctx, row.ID)
	}
	log.Printf("password updated for %s", *email)
}
