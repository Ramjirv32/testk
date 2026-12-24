package assessmentsvc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
)

// notifyDecision emails the student about an approval/rejection. It runs after
// the status update and never blocks the admin action: failures are logged and
// the admin can still see the decision in the panel.
func notifyDecision(collection, regID, label string, approved bool, reason string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var doc bson.M
		if err := config.TruDB.Collection(collection).FindOne(ctx, bson.M{"_id": regID}).Decode(&doc); err != nil {
			return
		}
		email := decisionString(doc["email"])
		name := decisionString(doc["name"])
		if name == "" {
			name = decisionString(doc["user_name"])
		}
		if name == "" || strings.Contains(name, "@") {
			var user struct {
				Name string `bson:"name"`
			}
			if err := config.UserCollection.FindOne(ctx, bson.M{"_id": decisionString(doc["user_id"])}).Decode(&user); err == nil && strings.TrimSpace(user.Name) != "" {
				name = user.Name
			}
		}
		if email == "" {
			return
		}
		svc := messaging.NewEmailService()
		if err := svc.SendTestDecisionEmail(email, name, label, approved, reason); err != nil {
			fmt.Printf("test decision email failed (%s/%s): %v\n", collection, regID, err)
		}
	}()
}

func decisionString(v interface{}) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	default:
		return ""
	}
}
