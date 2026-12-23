package cmd

import (
	"fmt"

	_ "github.com/go-sql-driver/mysql" // use to force database/sql to use mysql
	"github.com/spf13/cobra"

	"github.com/France-ioi/AlgoreaBackend/v2/app"
	"github.com/France-ioi/AlgoreaBackend/v2/app/appenv"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
)

func init() { //nolint:gochecknoinits // cobra suggests using init functions to add commands
	recomputeCmd := &cobra.Command{
		Use:   "db-recompute [environment]",
		Short: "recompute db caches",
		Long:  `recompute runs recalculation of db caches (groups ancestors, items ancestors, cached permissions, attempt results)`,
		Args:  cobra.MaximumNArgs(1),
		RunE:  runDBRecomputeCommand,
	}

	rootCmd.AddCommand(recomputeCmd)
}

func runDBRecomputeCommand(cmd *cobra.Command, args []string) error {
	var err error

	// if arg given, replace the env
	if len(args) > 0 {
		appenv.SetEnv(args[0])
	}

	appenv.SetDefaultEnvToTest()

	// open DB
	application, err := app.New()
	defer func() {
		if application != nil && application.Database != nil {
			_ = application.Database.Close()
		}
	}()
	if err != nil {
		return err
	}

	if err := recomputeDBCaches(cmd, application); err != nil {
		return fmt.Errorf("cannot recompute db caches: %w", err)
	}

	// Success
	cmd.Println("DONE")

	return nil
}

func recomputeDBCaches(cmd *cobra.Command, application *app.Application) error {
	storeCtx := application.ContextWithEventDispatcher(application.Database.GetContext())
	return database.NewDataStoreWithContext(storeCtx, application.Database).InTransaction(func(store *database.DataStore) error {
		cmd.Print("Recalculating ancestors of marked groups and their descendants\n")
		if err := store.GroupGroups().CreateNewAncestors(); err != nil {
			return fmt.Errorf("cannot compute groups ancestors: %w", err)
		}
		cmd.Print("Recalculating ancestors of marked items and their descendants\n")
		if err := store.ItemItems().CreateNewAncestors(); err != nil {
			return fmt.Errorf("cannot compute items ancestors: %w", err)
		}
		cmd.Print("Recomputing/propagating permissions and results marked to be recomputed/propagated\n")
		store.SchedulePermissionsPropagation()
		store.ScheduleResultsPropagation()
		return nil
	})
}
