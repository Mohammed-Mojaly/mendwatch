package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_06_000000_create_mendwatch_tables", Run: createMendwatchTables},
	{Name: "2026_12_06_000001_seed_default_rules", Run: seedDefaultRules},
	{Name: "2026_12_07_000000_notification_templates", Run: notificationTemplates},
	{Name: "2026_12_08_000000_seed_unresponsive_rules", Run: seedUnresponsiveRules},
	{Name: "2026_12_09_000000_seed_crash_loop_rule", Run: seedCrashLoopRule},
	{Name: "2026_12_10_000000_seed_protected_unresponsive_rule", Run: seedProtectedUnresponsiveRule},
	{Name: "2026_12_31_000000_create_security_tables", Run: createSecurityTables},
	{Name: "2027_01_01_000000_add_incident_triage", Run: addIncidentTriage},
}
