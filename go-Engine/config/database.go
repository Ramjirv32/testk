package config

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	Client *mongo.Client
	TruDB  *mongo.Database
	// AchievableDB is a read-only handle on the TRU Achievable (GRE/IELTS)
	// database. The student portal reads scores from it and never writes.
	AchievableDB      *mongo.Database
	CollegeCollection *mongo.Collection
	// FindFitCollection is the canonical catalog used by Find Your Fit. It is
	// built from my_colleges (the 3,822-college registry) + the curated
	// college_details rows + the current QS edition. college_details stays the
	// admin/curation collection.
	FindFitCollection               *mongo.Collection
	CollegeSectionHistoryCollection *mongo.Collection
	CatalogSectionHistoryCollection *mongo.Collection
	MyCollegesCollection            *mongo.Collection
	MyCollegeYearsCollection        *mongo.Collection
	ScrapeJobsCollection            *mongo.Collection
	MyCollegeSchedulesCollection    *mongo.Collection
	MyCollegeBulkRunsCollection     *mongo.Collection
	UserCollection                  *mongo.Collection
	SearchAnalyticsCollection       *mongo.Collection
	MinorStudentsCollection         *mongo.Collection
	MajorStudentsCollection         *mongo.Collection
	MBTIResultsCollection           *mongo.Collection
	CognitiveResultsCollection      *mongo.Collection
	TestSessionsCollection          *mongo.Collection
	StudentProfilesCollection       *mongo.Collection
	QSScraperSettingsCollection     *mongo.Collection
	QSRankingsCollection            *mongo.Collection
	QSUniversityProfilesCollection  *mongo.Collection
	QSUniversityDirectoryCollection *mongo.Collection
	PipelineRunsCollection          *mongo.Collection
	PipelineTasksCollection         *mongo.Collection
	CollegesRegistryCollection      *mongo.Collection

	// Student portal (find-your-fit survey, subscriptions, enquiries).
	StudentSurveysCollection      *mongo.Collection
	DisciplinesCollection         *mongo.Collection
	CountriesCollection           *mongo.Collection
	RecommendationRunsCollection  *mongo.Collection
	SubscriptionDetailsCollection *mongo.Collection
	UserSubscriptionsCollection   *mongo.Collection
	EnquiriesCollection           *mongo.Collection

	// Attendance master data and its college mapping (port of Laravel's
	// attendances + university_attendances pivot).
	AttendancesCollection        *mongo.Collection
	CollegeAttendancesCollection *mongo.Collection

	// Billing and survey feedback.
	SubscriptionOrdersCollection *mongo.Collection
	SurveyRatingsCollection      *mongo.Collection

	// Blog CMS.
	BlogsCollection          *mongo.Collection
	BlogCategoriesCollection *mongo.Collection

	CareerSurveyCollection *mongo.Collection

	// Billing documents (invoices, receipts, credit notes) and their settings.
	InvoicesCollection        *mongo.Collection
	CreditNotesCollection     *mongo.Collection
	BillingSettingsCollection *mongo.Collection
	CountersCollection        *mongo.Collection
	NotificationsCollection   *mongo.Collection
	AuditLogCollection        *mongo.Collection
	CertificatesCollection    *mongo.Collection
	NewsletterCollection      *mongo.Collection
	AIChatSessionsCollection  *mongo.Collection
)

func ConnectDatabase() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		return fmt.Errorf("MONGO_URI environment variable not set")
	}

	var err error
	Client, err = mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return err
	}

	dbName := os.Getenv("MONGO_DB_NAME")
	if dbName == "" {
		dbName = "tru-main"
	}
	TruDB = Client.Database(dbName)
	CollegeCollection = TruDB.Collection("college_details")
	AIChatSessionsCollection = TruDB.Collection("ai_chat_sessions")
	FindFitCollection = TruDB.Collection("findfit_colleges")
	CollegeSectionHistoryCollection = TruDB.Collection("college_section_history")
	CatalogSectionHistoryCollection = TruDB.Collection("catalog_section_history")
	MyCollegesCollection = TruDB.Collection("my_colleges")
	MyCollegeYearsCollection = TruDB.Collection("my_college_years")
	ScrapeJobsCollection = TruDB.Collection("scrape_jobs")
	MyCollegeSchedulesCollection = TruDB.Collection("my_college_schedules")
	MyCollegeBulkRunsCollection = TruDB.Collection("my_college_bulk_runs")

	// TRU Achievable (the GRE/IELTS app) keeps its users and test attempts on
	// the same Mongo server but in its own database. Only reads happen here.
	achievableDBName := os.Getenv("ACHIEVABLE_DB_NAME")
	if achievableDBName == "" {
		achievableDBName = "gre_db"
	}
	AchievableDB = Client.Database(achievableDBName)

	// Create case-insensitive index on college_name to speed up queries
	indexModel := mongo.IndexModel{
		Keys: bson.D{{Key: "college_name", Value: 1}},
		Options: options.Index().SetCollation(&options.Collation{
			Locale:   "en",
			Strength: 2,
		}),
	}
	if _, err := CollegeCollection.Indexes().CreateOne(ctx, indexModel); err != nil {
		log.Printf(" Warning: Failed to create case-insensitive index on college_name: %v", err)
	} else {
		log.Println(" Case-insensitive index on college_name created/verified")
	}

	// College identity + slug uniqueness must exist on a fresh deployment too,
	// not only on the long-lived database where they were created by hand. Both
	// are best-effort: a legacy database with duplicates still boots and logs
	// the conflict instead of failing startup.
	collegeUniqueIndexes := []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "college_name", Value: 1}, {Key: "country", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_college_name_country").
				SetCollation(&options.Collation{Locale: "en", Strength: 2}),
		},
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_college_slug"),
		},
	}
	for _, model := range collegeUniqueIndexes {
		if _, err := CollegeCollection.Indexes().CreateOne(ctx, model); err != nil {
			log.Printf(" Warning: failed to create college unique index: %v", err)
		}
	}

	// The All colleges tab lists college_details by country then name; this
	// keeps that query fast as the profile collection grows.
	_, _ = CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "country", Value: 1}, {Key: "college_name", Value: 1}},
		Options: options.Index().SetName("college_country_name"),
	})

	// TRU AI chat & onboarding indexes for fast country top-ranked lookups,
	// slug fallbacks, short-name matching, and logged-in session history.
	for _, model := range []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "country", Value: 1}, {Key: "approval_status", Value: 1}, {Key: "qs_rank_order", Value: 1}},
			Options: options.Index().SetName("college_country_approval_rank"),
		},
		{
			Keys:    bson.D{{Key: "qs_rank_order", Value: 1}},
			Options: options.Index().SetName("college_qs_rank_order").SetSparse(true),
		},
		{
			Keys:    bson.D{{Key: "college_slug", Value: 1}},
			Options: options.Index().SetName("college_slug_alt").SetSparse(true),
		},
		{
			Keys:    bson.D{{Key: "short_name", Value: 1}},
			Options: options.Index().SetName("college_short_name").SetSparse(true),
		},
	} {
		if _, err := CollegeCollection.Indexes().CreateOne(ctx, model); err != nil {
			log.Printf(" Warning: failed to create TRU AI college index: %v", err)
		}
	}
	if _, err := AIChatSessionsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "updated_at", Value: -1}},
		Options: options.Index().SetName("aichat_user_updated"),
	}); err != nil {
		log.Printf(" Warning: failed to create ai_chat_sessions index: %v", err)
	}

	// Find Your Fit catalog indexes. The catalog is rebuilt from my_colleges +
	// QS every year; these indexes keep country/rank queries fast at 3,800+
	// documents.
	findFitIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "college_name", Value: 1}}, Options: options.Index().SetCollation(&options.Collation{Locale: "en", Strength: 2})},
		{Keys: bson.D{{Key: "country", Value: 1}, {Key: "qs_rank_order", Value: 1}}, Options: options.Index().SetName("findfit_country_rank")},
		{Keys: bson.D{{Key: "qs_rank_order", Value: 1}}, Options: options.Index().SetName("findfit_qs_rank")},
		{Keys: bson.D{{Key: "college_slug", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true).SetName("findfit_slug")},
		{Keys: bson.D{{Key: "qs_key", Value: 1}}, Options: options.Index().SetSparse(true).SetName("findfit_qs_key")},
		{Keys: bson.D{{Key: "disciplines", Value: 1}}, Options: options.Index().SetName("findfit_disciplines")},
	}
	for _, model := range findFitIndexes {
		if _, err := FindFitCollection.Indexes().CreateOne(ctx, model); err != nil {
			log.Printf(" Warning: failed to create findfit index: %v", err)
		}
	}

	UserCollection = TruDB.Collection("users")
	// Email is the login key; a case-insensitive unique index stops two
	// concurrent signups from creating duplicate accounts. Creation is
	// best-effort so an old database with duplicates still boots.
	_, _ = UserCollection.Indexes().CreateOne(context.Background(), mongo.IndexModel{
		Keys: bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_user_email").
			SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	})
	SearchAnalyticsCollection = TruDB.Collection("search_analytics")
	MinorStudentsCollection = TruDB.Collection("minor_students")
	MajorStudentsCollection = TruDB.Collection("major_students")
	MBTIResultsCollection = TruDB.Collection("mbti_results")
	CognitiveResultsCollection = TruDB.Collection("cognitive_results")
	TestSessionsCollection = TruDB.Collection("test_sessions")
	StudentProfilesCollection = TruDB.Collection("student_profiles")
	QSScraperSettingsCollection = TruDB.Collection("qs_scraper_settings")
	QSRankingsCollection = TruDB.Collection("qs_rankings")
	QSUniversityProfilesCollection = TruDB.Collection("qs_university_profiles")
	QSUniversityDirectoryCollection = TruDB.Collection("qs_university_directory")
	PipelineRunsCollection = TruDB.Collection("pipeline_runs")
	PipelineTasksCollection = TruDB.Collection("pipeline_tasks")
	CollegesRegistryCollection = TruDB.Collection("colleges_registry")

	StudentSurveysCollection = TruDB.Collection("student_surveys")
	DisciplinesCollection = TruDB.Collection("disciplines")
	CountriesCollection = TruDB.Collection("countries")
	RecommendationRunsCollection = TruDB.Collection("recommendation_runs")
	SubscriptionDetailsCollection = TruDB.Collection("subscription_details")
	UserSubscriptionsCollection = TruDB.Collection("user_subscriptions")
	EnquiriesCollection = TruDB.Collection("enquiries")
	AttendancesCollection = TruDB.Collection("attendances")
	CollegeAttendancesCollection = TruDB.Collection("college_attendances")
	SubscriptionOrdersCollection = TruDB.Collection("subscription_orders")
	SurveyRatingsCollection = TruDB.Collection("survey_ratings")
	BlogsCollection = TruDB.Collection("blogs")
	BlogCategoriesCollection = TruDB.Collection("blog_categories")
	CareerSurveyCollection = TruDB.Collection("career_survey_responses")

	InvoicesCollection = TruDB.Collection("invoices")
	CreditNotesCollection = TruDB.Collection("credit_notes")
	BillingSettingsCollection = TruDB.Collection("billing_settings")
	CountersCollection = TruDB.Collection("counters")
	NotificationsCollection = TruDB.Collection("notifications")
	AuditLogCollection = TruDB.Collection("audit_logs")
	CertificatesCollection = TruDB.Collection("certificates")
	NewsletterCollection = TruDB.Collection("newsletter_subscribers")
	_, _ = NewsletterCollection.Indexes().CreateOne(context.Background(), mongo.IndexModel{
		Keys: bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_newsletter_email").
			SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	})

	studentIndexes := []struct {
		collection *mongo.Collection
		model      mongo.IndexModel
	}{
		{StudentSurveysCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_surveys_recent")}},
		{UserSubscriptionsCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_subscriptions_recent")}},
		// Expiry sweeps walk {status, plan_end_date}; without this every
		// dashboard read did a full collection scan plus a write.
		{UserSubscriptionsCollection, mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "plan_end_date", Value: 1}}, Options: options.Index().SetName("user_subscriptions_expiry")}},
		{DisciplinesCollection, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetName("discipline_name")}},
		{AttendancesCollection, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetUnique(true).SetName("attendance_name")}},
		{CollegeAttendancesCollection, mongo.IndexModel{Keys: bson.D{{Key: "college_name", Value: 1}}, Options: options.Index().SetName("college_attendance_name")}},
		{SubscriptionOrdersCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_orders_recent")}},
		{SubscriptionOrdersCollection, mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("order_status_recent")}},
		{SurveyRatingsCollection, mongo.IndexModel{Keys: bson.D{{Key: "survey_id", Value: 1}, {Key: "user_id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("survey_rating_identity")}},
		{BlogsCollection, mongo.IndexModel{Keys: bson.D{{Key: "slug", Value: 1}}, Options: options.Index().SetUnique(true).SetName("blog_slug")}},
		{BlogCategoriesCollection, mongo.IndexModel{Keys: bson.D{{Key: "slug", Value: 1}}, Options: options.Index().SetUnique(true).SetName("blog_category_slug")}},
		// A student's own certificate list.
		{CertificatesCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "issued_at", Value: -1}}, Options: options.Index().SetName("certificates_by_user")}},
		// Admin audit views read newest-first; the 180-day TTL keeps the
		// collection from growing without bound.
		{RecommendationRunsCollection, mongo.IndexModel{Keys: bson.D{{Key: "created_at", Value: -1}}, Options: options.Index().SetName("recommendation_runs_recent").SetExpireAfterSeconds(180 * 24 * 3600)}},
		{RecommendationRunsCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("recommendation_runs_by_user")}},
		// Country name lookups (the survey stores names, and imports can send
		// different casing).
		{CountriesCollection, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetName("country_name").SetCollation(&options.Collation{Locale: "en", Strength: 2})}},
	}
	for _, ix := range studentIndexes {
		if _, err := ix.collection.Indexes().CreateOne(ctx, ix.model); err != nil {
			log.Printf(" Warning: failed to create index on %s: %v", ix.collection.Name(), err)
		}
	}

	pipelineIndexes := []struct {
		collection *mongo.Collection
		model      mongo.IndexModel
	}{
		{PipelineRunsCollection, mongo.IndexModel{Keys: bson.D{{Key: "college_slug", Value: 1}, {Key: "year", Value: 1}, {Key: "pipeline_version", Value: 1}, {Key: "generation", Value: 1}}, Options: options.Index().SetUnique(true).SetName("pipeline_run_identity")}},
		{PipelineRunsCollection, mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "updated_at", Value: 1}}, Options: options.Index().SetName("pipeline_run_status")}},
		{PipelineTasksCollection, mongo.IndexModel{Keys: bson.D{{Key: "pipeline_id", Value: 1}, {Key: "task_type", Value: 1}, {Key: "mode_or_portal", Value: 1}}, Options: options.Index().SetUnique(true).SetName("pipeline_task_identity")}},
		{PipelineTasksCollection, mongo.IndexModel{Keys: bson.D{{Key: "publish_status", Value: 1}, {Key: "next_attempt_at", Value: 1}, {Key: "publish_lease_expires_at", Value: 1}}, Options: options.Index().SetName("pipeline_task_dispatch")}},
		{PipelineTasksCollection, mongo.IndexModel{Keys: bson.D{{Key: "dlq_status", Value: 1}, {Key: "dlq_lease_expires_at", Value: 1}}, Options: options.Index().SetName("pipeline_task_dlq_dispatch")}},
	}
	for _, index := range pipelineIndexes {
		if _, err := index.collection.Indexes().CreateOne(ctx, index.model); err != nil {
			return fmt.Errorf("create pipeline index: %w", err)
		}
	}

	// QS ranking and directory indexes. Without these the list endpoints sort
	// the whole collection in memory and the name lookups scan every document.
	qsIndexes := []struct {
		name       string
		collection *mongo.Collection
		keys       bson.D
	}{
		{"qs_rankings_year_name", QSRankingsCollection, bson.D{{Key: "ranking_year", Value: 1}, {Key: "name", Value: 1}}},
		{"qs_rankings_year_rank", QSRankingsCollection, bson.D{{Key: "ranking_year", Value: 1}, {Key: "rank_order", Value: 1}, {Key: "name", Value: 1}}},
		{"qs_rankings_year_country", QSRankingsCollection, bson.D{{Key: "ranking_year", Value: 1}, {Key: "country", Value: 1}}},
		{"qs_directory_name", QSUniversityDirectoryCollection, bson.D{{Key: "name", Value: 1}}},
		{"qs_directory_country_name", QSUniversityDirectoryCollection, bson.D{{Key: "country", Value: 1}, {Key: "name", Value: 1}}},
		{"qs_profiles_key", QSUniversityProfilesCollection, bson.D{{Key: "key", Value: 1}}},
		{"qs_profiles_name", QSUniversityProfilesCollection, bson.D{{Key: "college_name", Value: 1}}},
	}
	for _, index := range qsIndexes {
		model := mongo.IndexModel{Keys: index.keys, Options: options.Index().SetName(index.name)}
		if _, err := index.collection.Indexes().CreateOne(ctx, model); err != nil {
			log.Printf(" Warning: failed to create QS index %s: %v", index.name, err)
		}
	}

	// Colleges Registry indexes: Unique constraint on college_slug prevents duplicate colleges
	registryIndexes := []struct {
		name   string
		keys   bson.D
		unique bool
	}{
		{"colleges_registry_slug_unique", bson.D{{Key: "college_slug", Value: 1}}, true},
		{"colleges_registry_name", bson.D{{Key: "name", Value: 1}}, false},
		{"colleges_registry_country", bson.D{{Key: "country", Value: 1}}, false},
		{"colleges_registry_target_year", bson.D{{Key: "target_year", Value: 1}}, false},
		{"colleges_registry_sources", bson.D{{Key: "sources", Value: 1}}, false},
	}
	for _, idx := range registryIndexes {
		opt := options.Index().SetName(idx.name)
		if idx.unique {
			opt.SetUnique(true)
		}
		model := mongo.IndexModel{Keys: idx.keys, Options: opt}
		if _, err := CollegesRegistryCollection.Indexes().CreateOne(ctx, model); err != nil {
			log.Printf(" Warning: failed to create registry index %s: %v", idx.name, err)
		}
	}
	// Assessment test indexes: registrations & results are always queried by
	// user_id (+ status for admin, + sort on created_at / completed_at). Without
	// these, every dashboard load full-scans each collection.
	assessmentCollections := []string{
		"mbti_registrations", "cognitive_registrations", "psychometric_registrations",
		"pescio_registrations", "behavioral_registrations",
	}
	for _, name := range assessmentCollections {
		coll := TruDB.Collection(name)
		for _, model := range []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_created")},
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, Options: options.Index().SetName("user_status")},
			{Keys: bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("status_created")},
			// Covers the paginated history query: filter by user + status group,
			// sort by created_at. Keeps 1000s of attempts fast.
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("user_status_created")},
		} {
			if _, err := coll.Indexes().CreateOne(ctx, model); err != nil {
				log.Printf(" Warning: failed to create index on %s: %v", name, err)
			}
		}
	}
	resultCollections := []string{
		"mbti_results", "cognitive_results", "psychometric_results",
		"pescio_results", "behavioral_test_results",
	}
	for _, name := range resultCollections {
		coll := TruDB.Collection(name)
		for _, model := range []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "completed_at", Value: -1}}, Options: options.Index().SetName("user_completed")},
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "is_completed", Value: 1}}, Options: options.Index().SetName("user_is_completed")},
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "is_completed", Value: 1}, {Key: "completed_at", Value: -1}}, Options: options.Index().SetName("user_completed_status")},
			{Keys: bson.D{{Key: "attempt_id", Value: 1}}, Options: options.Index().SetName("attempt_id").SetSparse(true)},
		} {
			if _, err := coll.Indexes().CreateOne(ctx, model); err != nil {
				log.Printf(" Warning: failed to create index on %s: %v", name, err)
			}
		}
	}
	// Profile + session lookups used on every dashboard load / test start.
	for _, model := range []struct {
		coll  *mongo.Collection
		model mongo.IndexModel
	}{
		{StudentProfilesCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetName("user_id")}},
		{TestSessionsCollection, mongo.IndexModel{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetName("user_id")}},
		{UserCollection, mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetName("email")}},
	} {
		if _, err := model.coll.Indexes().CreateOne(ctx, model.model); err != nil {
			log.Printf(" Warning: failed to create index: %v", err)
		}
	}

	log.Printf(" Connected to MongoDB - Database: %s, Collections: college_details, users, search_analytics, minor_students, major_students, mbti_results, cognitive_results, test_sessions, student_profiles, qs_scraper_settings, qs_rankings", TruDB.Name())

	return nil
}

func DisconnectDatabase() {
	if Client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		Client.Disconnect(ctx)
	}
}
