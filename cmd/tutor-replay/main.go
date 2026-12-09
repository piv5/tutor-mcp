// Command tutor-replay applies or rolls back a previewed course model migration.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"tutor-mcp/db"
	"tutor-mcp/models"
	"tutor-mcp/tools"
)

func run() error {
	var scope models.TenantScope
	flag.StringVar(&scope.TenantID, "tenant", "", "tenant ID")
	flag.StringVar(&scope.LearnerID, "learner", "", "learner ID")
	flag.StringVar(&scope.UserID, "user", "", "user ID")
	flag.StringVar(&scope.MembershipID, "membership", "", "membership ID")
	domain := flag.String("domain", "", "course domain ID")
	action := flag.String("action", "", "apply or rollback")
	digest := flag.String("plan", "", "plan_digest returned by get_decision_replay_summary with preview_course")
	path := flag.String("sqlite", "", "existing migrated SQLite database path")
	flag.Parse()
	if err := scope.Validate(); err != nil {
		return err
	}
	var database *sql.DB
	var err error
	dialect := db.DialectSQLite
	if *path != "" {
		info, err := os.Stat(*path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular SQLite database")
		}
		database, err = db.OpenDB(*path)
		if err != nil {
			return err
		}
	} else {
		dsn := os.Getenv("DATABASE_URL")
		if dsn == "" {
			return fmt.Errorf("provide -sqlite or DATABASE_URL")
		}
		dialect = db.DialectPostgres
		database, err = db.OpenPostgres(dsn, 1)
		if err != nil {
			return err
		}
	}
	s := db.NewStoreWithDialect(database, dialect)
	defer s.Close()
	return tools.MaintainCourseModel(context.Background(), s, scope, *domain, *action, *digest)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
