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
	ErrBlogNotFound       = errors.New("blog not found")
	ErrBlogSlug           = errors.New("please enter a slug")
	ErrBlogSlugExists     = errors.New("a blog with this slug already exists")
	ErrBlogCategoryExists = errors.New("a blog category with this slug already exists")
	ErrBlogTitle          = errors.New("please enter a title")
)

var blogCategorySeed = []models.BlogCategory{
	{Name: "New Technology / Research", Slug: "new-technology-research"},
	{Name: "Education", Slug: "education"},
	{Name: "Industry Connect", Slug: "industry-connect"},
	{Name: "No Message", Slug: "no-message"},
}

// EnsureBlogSeed creates the old four categories once so the admin editor has
// something to assign posts to.
func EnsureBlogSeed(ctx context.Context) error {
	n, err := config.BlogCategoriesCollection.CountDocuments(ctx, bson.M{})
	if err != nil || n > 0 {
		return err
	}
	now := time.Now().UTC()
	docs := make([]interface{}, 0, len(blogCategorySeed))
	for _, c := range blogCategorySeed {
		docs = append(docs, models.BlogCategory{
			ID: newID(), Name: c.Name, Slug: c.Slug, Status: "active",
			CreatedAt: now, UpdatedAt: now,
		})
	}
	_, err = config.BlogCategoriesCollection.InsertMany(ctx, docs)
	return err
}

func ListBlogs(includeInactive bool) ([]models.Blog, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	filter := bson.M{}
	if !includeInactive {
		filter["status"] = "active"
		// Scheduled posts stay hidden until their date. Legacy rows without a
		// date remain visible.
		today := time.Now().Format("2006-01-02")
		filter["$or"] = []bson.M{
			{"date": bson.M{"$lte": today, "$ne": ""}},
			{"date": ""},
			{"date": bson.M{"$exists": false}},
		}
	}
	cur, err := config.BlogsCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "date", Value: -1}, {Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]models.Blog, 0)
	_ = cur.All(ctx, &out)
	return out, nil
}

// AdminListBlogsPage returns one page of all blogs (active + inactive) with an
// optional title/slug search, plus the total match count.
func AdminListBlogsPage(query string, page, limit int) ([]models.Blog, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{{"title": rx}, {"slug": rx}, {"description": rx}}
	}

	total, err := config.BlogsCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}

	cur, err := config.BlogsCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "date", Value: -1}, {Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := make([]models.Blog, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func GetBlogBySlug(slug string) (*models.Blog, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var blog models.Blog
	if err := config.BlogsCollection.FindOne(ctx, bson.M{"slug": slug, "status": "active"}).Decode(&blog); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrBlogNotFound
		}
		return nil, err
	}
	return &blog, nil
}

func CreateBlog(req models.BlogRequest) (*models.Blog, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, ErrBlogTitle
	}
	slug := slugify(req.Slug)
	if slug == "" {
		slug = slugify(title)
	}
	if slug == "" {
		return nil, ErrBlogSlug
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if n, _ := config.BlogsCollection.CountDocuments(ctx, bson.M{"slug": slug}); n > 0 {
		return nil, ErrBlogSlugExists
	}
	now := time.Now().UTC()
	blog := &models.Blog{
		ID: newID(), Title: title, Slug: slug,
		Description: strings.TrimSpace(req.Description), Content: req.Content,
		Image: strings.TrimSpace(req.Image), CategoryID: req.CategoryID,
		Author:          strings.TrimSpace(req.Author),
		MetaTitle:       strings.TrimSpace(req.MetaTitle),
		MetaDescription: strings.TrimSpace(req.MetaDescription),
		MetaKeywords:    strings.TrimSpace(req.MetaKeywords),
		CanonicalURL:    strings.TrimSpace(req.CanonicalURL),
		Date:            defaultDate(req.Date), Status: normaliseBlogStatus(req.Status),
		CreatedAt: now, UpdatedAt: now,
	}
	if _, err := config.BlogsCollection.InsertOne(ctx, blog); err != nil {
		return nil, err
	}
	return blog, nil
}

func UpdateBlog(id string, req models.BlogRequest) (*models.Blog, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var blog models.Blog
	if err := config.BlogsCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&blog); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrBlogNotFound
		}
		return nil, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, ErrBlogTitle
	}
	slug := slugify(req.Slug)
	if slug == "" {
		slug = slugify(title)
	}
	if n, _ := config.BlogsCollection.CountDocuments(ctx, bson.M{"slug": slug, "_id": bson.M{"$ne": id}}); n > 0 {
		return nil, ErrBlogSlugExists
	}
	blog.Title = title
	blog.Slug = slug
	blog.Description = strings.TrimSpace(req.Description)
	blog.Content = req.Content
	blog.Image = strings.TrimSpace(req.Image)
	blog.Author = strings.TrimSpace(req.Author)
	blog.MetaTitle = strings.TrimSpace(req.MetaTitle)
	blog.MetaDescription = strings.TrimSpace(req.MetaDescription)
	blog.MetaKeywords = strings.TrimSpace(req.MetaKeywords)
	blog.CanonicalURL = strings.TrimSpace(req.CanonicalURL)
	blog.CategoryID = req.CategoryID
	blog.Date = defaultDate(req.Date)
	blog.Status = normaliseBlogStatus(req.Status)
	blog.UpdatedAt = time.Now().UTC()
	if _, err := config.BlogsCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": blog}); err != nil {
		return nil, err
	}
	return &blog, nil
}

func DeleteBlog(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := config.BlogsCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrBlogNotFound
	}
	return nil
}

func ListBlogCategories() ([]models.BlogCategory, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := EnsureBlogSeed(ctx); err != nil {
		return nil, err
	}
	cur, err := config.BlogCategoriesCollection.Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]models.BlogCategory, 0)
	_ = cur.All(ctx, &out)
	return out, nil
}

func CreateBlogCategory(req models.BlogCategoryRequest) (*models.BlogCategory, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrBlogTitle
	}
	slug := slugify(req.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// slug is uniquely indexed: report a readable conflict instead of a 500.
	if n, _ := config.BlogCategoriesCollection.CountDocuments(ctx, bson.M{"slug": slug}); n > 0 {
		return nil, ErrBlogCategoryExists
	}
	now := time.Now().UTC()
	row := &models.BlogCategory{
		ID: newID(), Name: name, Slug: slug,
		Description: strings.TrimSpace(req.Description), Image: strings.TrimSpace(req.Image),
		Status: normaliseBlogStatus(req.Status), CreatedAt: now, UpdatedAt: now,
	}
	if _, err := config.BlogCategoriesCollection.InsertOne(ctx, row); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrBlogCategoryExists
		}
		return nil, err
	}
	return row, nil
}

func UpdateBlogCategory(id string, req models.BlogCategoryRequest) (*models.BlogCategory, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var row models.BlogCategory
	if err := config.BlogCategoriesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&row); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrBlogNotFound
		}
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrBlogTitle
	}
	row.Name = name
	if s := slugify(req.Slug); s != "" {
		row.Slug = s
	}
	if n, _ := config.BlogCategoriesCollection.CountDocuments(ctx, bson.M{"slug": row.Slug, "_id": bson.M{"$ne": id}}); n > 0 {
		return nil, ErrBlogCategoryExists
	}
	row.Description = strings.TrimSpace(req.Description)
	row.Image = strings.TrimSpace(req.Image)
	row.Status = normaliseBlogStatus(req.Status)
	row.UpdatedAt = time.Now().UTC()
	_, err := config.BlogCategoriesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": row})
	if mongo.IsDuplicateKeyError(err) {
		return nil, ErrBlogCategoryExists
	}
	return &row, err
}

func DeleteBlogCategory(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := config.BlogCategoriesCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrBlogNotFound
	}
	return nil
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(value, "-")
	return strings.Trim(value, "-")
}

func normaliseBlogStatus(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), "inactive") {
		return "inactive"
	}
	return "active"
}

func defaultDate(value string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return time.Now().Format("2006-01-02")
}
