package adminroutes

import (
	admin "gobackend/controllers/admin"

	"github.com/gorilla/mux"
)

// RegisterPortalRoutes wires the admin screens ported from Laravel:
// SubscriptionDetailController, EnquireDetailsController and
// AttendanceController.
func RegisterPortalRoutes(adminRouter *mux.Router) {
	// Subscription plans
	registerSuperAdminRoute(adminRouter, "/subscriptions", admin.AdminListSubscriptions, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscriptions", admin.AdminCreateSubscription, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscriptions/{id}", admin.AdminUpdateSubscription, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscriptions/{id}/status", admin.AdminSetSubscriptionStatus, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscriptions/{id}", admin.AdminDeleteSubscription, "DELETE", "OPTIONS")

	// Enquiry lists (contact + university)
	registerSuperAdminRoute(adminRouter, "/enquiries", admin.AdminListEnquiries, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/enquiries/{id}", admin.AdminDeleteEnquiry, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/enquiries/{id}/status", admin.AdminUpdateEnquiryStatus, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/enquiries/{id}/reply", admin.AdminReplyEnquiry, "POST", "OPTIONS")

	// Students, subscribers and payments (super admin only)
	registerSuperAdminRoute(adminRouter, "/surveys", admin.AdminListSurveys, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/surveys/{id}", admin.AdminGetSurvey, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/career-surveys", admin.AdminListCareerSurveys, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/career-surveys/{id}", admin.AdminGetCareerSurvey, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students", admin.AdminListStudents, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}", admin.AdminGetStudent, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}", admin.AdminUpdateStudent, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}", admin.AdminDeleteStudent, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/restore", admin.AdminRestoreStudent, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/tests", admin.AdminListStudentTests, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/verify", admin.AdminSetStudentVerified, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/status", admin.AdminPatchStudentStatus, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/subscription", admin.AdminAssignStudentPlan, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/reset-password", admin.AdminResetStudentPassword, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/notes", admin.AdminListStudentNotes, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/notes", admin.AdminAddStudentNote, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/notes/{noteID}", admin.AdminDeleteStudentNote, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/email", admin.AdminEmailStudent, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/students/{id}/resend-verification", admin.AdminResendStudentVerification, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments", admin.AdminListPayments, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}", admin.AdminGetPayment, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}/cancel", admin.AdminCancelPayment, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}/refund", admin.AdminRefundPayment, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}/status", admin.AdminSetPaymentStatus, "PATCH", "OPTIONS")

	// Invoices, receipts, credit notes and billing settings
	registerSuperAdminRoute(adminRouter, "/invoices", admin.AdminListInvoices, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/invoices/preview", admin.AdminInvoicePreviewPDF, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/invoices/{id}", admin.AdminGetInvoice, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/invoices/{id}/download", admin.AdminDownloadInvoice, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/invoices/{id}/resend", admin.AdminResendInvoice, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/invoices/{id}/regenerate", admin.AdminRegenerateInvoice, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}/invoice", admin.AdminIssueInvoice, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/payments/{id}/invoice", admin.AdminGetPaymentInvoice, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/credit-notes/{id}/download", admin.AdminDownloadCreditNote, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/billing-settings", admin.AdminGetBillingSettings, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/billing-settings", admin.AdminUpdateBillingSettings, "PUT", "OPTIONS")

	// Bulk test approvals (approve/reject every pending request for a test)
	registerSuperAdminRoute(adminRouter, "/test-registrations/{slug}/bulk", admin.AdminBulkTestDecision, "POST", "OPTIONS")

	// Media uploads (blog images)
	registerSuperAdminRoute(adminRouter, "/uploads", admin.AdminUploadImage, "POST", "OPTIONS")

	// University CRUD (college_details backed by the 2027 section data)
	registerSuperAdminRoute(adminRouter, "/universities", admin.AdminListUniversities, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/universities", admin.AdminCreateUniversity, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/universities/{id}", admin.AdminGetUniversity, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/universities/{id}", admin.AdminUpdateUniversity, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/universities/{id}", admin.AdminDeleteUniversity, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/universities/{id}/status", admin.AdminSetUniversityStatus, "PATCH", "OPTIONS")

	// My Colleges — 12-section course scraper control plane
	registerSuperAdminRoute(adminRouter, "/my-colleges", admin.AdminListMyColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/import", admin.AdminImportMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/bulk-run", admin.AdminBulkRunMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/bulk-schedule", admin.AdminBulkScheduleMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/run-all", admin.AdminRunAllMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/sync", admin.AdminSyncMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/countries", admin.AdminMyCollegeCountries, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/settings", admin.AdminGetMyCollegeSettings, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/settings", admin.AdminSetMyCollegeSettings, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/bulk-runs", admin.AdminListBulkRuns, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/bulk-runs/{id}/cancel", admin.AdminCancelBulkRun, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/sync-qs", admin.AdminSyncQSColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/jobs", admin.AdminListScrapeJobs, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/backfill-details", admin.AdminBackfillCollegeDetails, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/merge-duplicates", admin.AdminMergeDuplicateMyColleges, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/import-template", admin.AdminDownloadMyCollegeTemplate, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/import-upload", admin.AdminUploadMyCollegeExcel, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/{id}", admin.AdminGetMyCollege, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/{id}/years", admin.AdminMyCollegeYears, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/{id}/run", admin.AdminRunMyCollege, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/{id}/schedule", admin.AdminGetMyCollegeSchedule, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/my-colleges/{id}/schedule", admin.AdminScheduleMyCollege, "POST", "OPTIONS")

	// Newsletter subscribers
	registerSuperAdminRoute(adminRouter, "/newsletter", admin.AdminListNewsletter, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/newsletter/{id}", admin.AdminDeleteNewsletter, "DELETE", "OPTIONS")

	// Audit trail
	registerSuperAdminRoute(adminRouter, "/audit-logs", admin.AdminListAuditLog, "GET", "OPTIONS")

	// Test certificates
	registerSuperAdminRoute(adminRouter, "/certificates/{slug}/{resultID}", admin.AdminDownloadCertificate, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/certificates/{no}/revoke", admin.AdminRevokeCertificate, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscribers", admin.AdminListSubscribers, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscribers/{id}/cancel", admin.AdminCancelSubscription, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscribers/{id}/extend", admin.AdminExtendSubscription, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/subscribers/{id}/plan", admin.AdminChangeSubscriptionPlan, "POST", "OPTIONS")

	// Disciplines (Masters)
	registerSuperAdminRoute(adminRouter, "/disciplines", admin.AdminListDisciplines, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/disciplines", admin.AdminCreateDiscipline, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/disciplines/{id}", admin.AdminUpdateDiscipline, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/disciplines/{id}", admin.AdminDeleteDiscipline, "DELETE", "OPTIONS")

	// Blog CMS
	registerSuperAdminRoute(adminRouter, "/blogs", admin.AdminListBlogs, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blogs", admin.AdminCreateBlog, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blogs/{id}", admin.AdminUpdateBlog, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blogs/{id}", admin.AdminDeleteBlog, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blog-categories", admin.AdminListBlogCategories, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blog-categories", admin.AdminCreateBlogCategory, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blog-categories/{id}", admin.AdminUpdateBlogCategory, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/blog-categories/{id}", admin.AdminDeleteBlogCategory, "DELETE", "OPTIONS")

	// Attendance master data
	registerSuperAdminRoute(adminRouter, "/attendances", admin.AdminListAttendances, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/attendances", admin.AdminCreateAttendance, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/attendances/{id}", admin.AdminUpdateAttendance, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/attendances/{id}", admin.AdminDeleteAttendance, "DELETE", "OPTIONS")

	// College ↔ attendance mapping (university_attendances pivot)
	registerSuperAdminRoute(adminRouter, "/colleges/search", admin.AdminSearchColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/college-attendance", admin.AdminGetCollegeAttendance, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/college-attendance", admin.AdminSetCollegeAttendance, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/college-mappings", admin.AdminListCollegeMappings, "GET", "OPTIONS")

	// Masters CRUD (Laravel "Masters" section) — formats, degree types,
	// special programmes, competitive websites, degrees, university names,
	// currencies, currency values/ranges, countries, plan feature limits.
	registerSuperAdminRoute(adminRouter, "/masters/{resource}", admin.AdminListMasters, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/masters/{resource}", admin.AdminCreateMaster, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/masters/{resource}/export", admin.AdminExportMasters, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/masters/university-names/import", admin.AdminImportUniversityNames, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/masters/{resource}/{id}", admin.AdminUpdateMaster, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/masters/{resource}/{id}", admin.AdminDeleteMaster, "DELETE", "OPTIONS")
}
