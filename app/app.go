// Package app contains the app server.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi"
	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/render"
	"github.com/go-sql-driver/mysql"
	"github.com/spf13/viper"

	"github.com/France-ioi/AlgoreaBackend/v2/app/api"
	"github.com/France-ioi/AlgoreaBackend/v2/app/appenv"
	"github.com/France-ioi/AlgoreaBackend/v2/app/cachecontrol"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	_ "github.com/France-ioi/AlgoreaBackend/v2/app/doc" // for doc generation
	"github.com/France-ioi/AlgoreaBackend/v2/app/domain"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
	"github.com/France-ioi/AlgoreaBackend/v2/app/token"
	"github.com/France-ioi/AlgoreaBackend/v2/app/version"
)

// Application is the core state of the app.
type Application struct {
	HTTPHandler *chi.Mux
	Config      *viper.Viper
	Database    *database.DB
	apiCtx      *api.Ctx
	// EventDispatcher is the configured domain-event dispatcher (may be a no-op).
	// Stored so CLI commands can put it in context (HTTP middleware already does).
	EventDispatcher event.Dispatcher
	// EventInstance is the optional instance identifier for dispatched events.
	EventInstance string
}

// New configures application resources and routes.
// loggerOptional is an optional logger to use, if not provided, a new logger will be created from the config.
func New(loggerOptional ...*logging.Logger) (*Application, error) {
	// Getting all configs, they will be used to init components and to be passed
	config := LoadConfig()
	application := &Application{}

	if err := application.Reset(config, loggerOptional...); err != nil {
		return nil, err
	}
	return application, nil
}

type appConfigs struct {
	db          *mysql.Config
	auth        *viper.Viper
	logging     *viper.Viper
	domains     []domain.ConfigItem
	token       *token.Config
	server      *viper.Viper
	event       *viper.Viper
	propagation *viper.Viper
	// Resolved at load time from server.maxSelectExecutionTime (validated duration string; 0 = off).
	maxSelectExecutionTime time.Duration
	// cors is intentionally a fully-built *cors.Cors rather than a *viper.Viper:
	// unlike the sibling dynamic subconfigs above (auth/logging/server/event/propagation),
	// CORS is resolved once in loadAppConfigs so runtime env-var changes do NOT
	// propagate to the live middleware. See CORSConfig's doc comment for the
	// rationale; do not refactor this to *viper.Viper without re-deriving the
	// fail-closed sentinel + credentials safety checks on every request.
	cors *cors.Cors
}

// rejectLegacyServerPropagationKeys fails closed when renamed server.* keys are still present
// (file or ALGOREA_SERVER__* env). Silent ignore would make async propagation sync inside API requests.
// Remove after v2.55 once deployments no longer carry the legacy server.* keys / env vars.
func rejectLegacyServerPropagationKeys(serverConfig *viper.Viper) error {
	for _, legacy := range []struct {
		key, message string
	}{
		{
			"propagation_endpoint",
			"config key 'server.propagation_endpoint' (env ALGOREA_SERVER__PROPAGATION_ENDPOINT) " +
				"has been replaced by 'propagation.async: true' with 'event.dispatcher: sqs' " +
				"(env ALGOREA_PROPAGATION__ASYNC / ALGOREA_EVENT__DISPATCHER)",
		},
		{
			"disableResultsPropagation",
			"config key 'server.disableResultsPropagation' (env ALGOREA_SERVER__DISABLERESULTSPROPAGATION) " +
				"has been renamed to 'propagation.disableForResults' (env ALGOREA_PROPAGATION__DISABLEFORRESULTS)",
		},
	} {
		if serverConfig.IsSet(legacy.key) {
			return errors.New(legacy.message)
		}
	}
	return nil
}

func loadAppConfigs(config *viper.Viper) (*appConfigs, error) {
	serverConfig := ServerConfig(config)
	if err := rejectLegacyServerPropagationKeys(serverConfig); err != nil {
		return nil, err
	}

	dbConfig, err := DBConfig(config)
	if err != nil {
		return nil, fmt.Errorf("unable to load the 'database' configuration: %w", err)
	}
	domainsConfig, err := DomainsConfig(config)
	if err != nil {
		return nil, fmt.Errorf("unable to load the 'domain' configuration: %w", err)
	}
	tokenConfig, err := TokenConfig(config)
	if err != nil {
		return nil, fmt.Errorf("unable to load the 'token' configuration: %w", err)
	}
	corsHandler, err := corsConfig(CORSConfig(config))
	if err != nil {
		return nil, fmt.Errorf("unable to load the 'cors' configuration: %w", err)
	}
	propagationConfig := PropagationConfig(config)
	propagationConfig.SetDefault("logChunkCounters", true)
	propagationConfig.SetDefault("maxDuration", "900s")

	maxSelectExecutionTime, err := resolveMaxSelectExecutionTime(serverConfig)
	if err != nil {
		return nil, fmt.Errorf("unable to load the 'server' configuration: %w", err)
	}

	return &appConfigs{
		db:                     dbConfig,
		auth:                   AuthConfig(config),
		logging:                LoggingConfig(config),
		domains:                domainsConfig,
		token:                  tokenConfig,
		server:                 serverConfig,
		event:                  EventConfig(config),
		propagation:            propagationConfig,
		maxSelectExecutionTime: maxSelectExecutionTime,
		cors:                   corsHandler,
	}, nil
}

// Reset reinitializes the application with the given config.
// loggerOptional is an optional logger to use, if not provided, a new logger will be created from the config.
func (app *Application) Reset(config *viper.Viper, loggerOptional ...*logging.Logger) error {
	configs, err := loadAppConfigs(config)
	if err != nil {
		return err
	}

	logger := resolveOrCreateLogger(configs.logging, loggerOptional)

	ctx := logging.ContextWithLogger(context.Background(), logger)

	// Init event dispatcher (nil if not configured)
	eventDispatcher, err := event.NewDispatcherFromConfig(ctx, configs.event)
	if err != nil {
		logger.WithContext(ctx).WithField("module", "event").Error(err)
		return fmt.Errorf("unable to initialize event dispatcher: %w", err)
	}
	eventInstance := event.GetInstance(configs.event)

	logMaxSelectExecutionTime(ctx, logger, configs.maxSelectExecutionTime)

	db, err := openApplicationDatabase(ctx, logger, config, configs)
	if err != nil {
		return err
	}

	// Set up responder.
	render.Respond = service.AppResponder

	// Set up middlewares
	router := chi.NewRouter()

	router.Use(logging.ContextWithLoggerMiddleware(logger))
	router.Use(event.ContextWithDispatcherMiddleware(eventDispatcher))
	router.Use(dataStoreContextMiddleware(app, configs.maxSelectExecutionTime, eventInstance))

	router.Use(version.AddVersionHeader)
	// Ahead of compress/request-id/logger/recoverer so panic 500s still carry the header.
	router.Use(cachecontrol.AddNoStoreHeader)

	router.Use(middleware.RealIP) // must be before logger or any middleware using remote IP
	if configs.server.GetBool("compress") {
		router.Use(middleware.DefaultCompress) // apply last on response
	}
	router.Use(middleware.RequestID)          // must be before any middleware using the request id (the logger and the recoverer do)
	router.Use(logging.NewStructuredLogger()) //
	router.Use(middleware.Recoverer)          // must be before logger so that it an log panics

	router.Use(configs.cors.Handler) // no need for CORS if served through the same domain
	router.Use(domain.Middleware(configs.domains, configs.server.GetString("domainOverride")))

	if appenv.IsEnvDev() {
		router.Mount("/debug", middleware.Profiler())
	}

	configs.server.SetDefault("rootPath", "/")
	apiCtx, apiRouter := api.Router(db, configs.server, configs.auth, configs.propagation, configs.domains, configs.token)
	router.Mount(configs.server.GetString("rootPath"), apiRouter)

	app.HTTPHandler = router
	app.Config = config
	if app.Database != nil {
		_ = app.Database.Close()
	}
	app.Database = db
	app.apiCtx = apiCtx
	app.EventDispatcher = eventDispatcher
	app.EventInstance = eventInstance
	return nil
}

// ContextWithEventDispatcher returns ctx with the application's event dispatcher and instance config,
// so event.Dispatch works from CLI commands the same way as from HTTP handlers.
// When ctx has no request id, one is created so every command invocation shares a single id.
func (app *Application) ContextWithEventDispatcher(ctx context.Context) context.Context {
	if middleware.GetReqID(ctx) == "" {
		ctx = context.WithValue(ctx, middleware.RequestIDKey, event.NewRequestID())
	}
	ctx = event.ContextWithDispatcher(ctx, app.EventDispatcher)
	return event.ContextWithConfig(ctx, app.EventInstance)
}

func openApplicationDatabase(
	ctx context.Context, logger *logging.Logger, config *viper.Viper, configs *appConfigs,
) (*database.DB, error) {
	if configs.db.Params == nil {
		configs.db.Params = make(map[string]string, 1)
	}
	configs.db.Params["charset"] = "utf8mb4"
	if err := applyDatabaseSessionParams(ctx, logger, config); err != nil {
		return nil, err
	}
	db, err := database.Open(ctx, configs.db.FormatDSN())
	if err != nil {
		logger.WithContext(ctx).WithField("module", "database").Error(err)
		return nil, err
	}
	if configs.propagation.GetBool("disableForResults") {
		database.ProhibitResultsPropagation(db)
	}
	database.SetPropagationLogChunkCounters(configs.propagation.GetBool("logChunkCounters"))
	return db, nil
}

// applyDatabaseSessionParams validates and installs session params that must be re-applied after
// every COM_RESET_CONNECTION (DSN params alone do not survive pool reuse).
func applyDatabaseSessionParams(ctx context.Context, logger *logging.Logger, config *viper.Viper) error {
	sessionParams := DatabaseSessionParams(config)
	if err := database.SetSessionParams(sessionParams); err != nil {
		return fmt.Errorf("unable to load the 'database.sessionParams' configuration: %w", err)
	}
	if len(sessionParams) > 0 {
		logger.WithContext(ctx).WithField("module", "database").WithField("sessionParams", sessionParams).
			Info("pinning MySQL session params after every connection reset")
	} else {
		logger.WithContext(ctx).WithField("module", "database").
			Info("no MySQL session params configured; session variables follow server defaults after connection reset")
	}
	return nil
}

// resolveMaxSelectExecutionTime parses server.maxSelectExecutionTime from config.
// Uses GetString + time.ParseDuration so malformed values fail at startup instead of silently disabling the cap.
func resolveMaxSelectExecutionTime(serverConfig *viper.Viper) (time.Duration, error) {
	raw := serverConfig.GetString("maxSelectExecutionTime")
	if raw == "" || raw == "0" {
		return 0, nil
	}
	selectCap, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf(
			"server.maxSelectExecutionTime %q is not a valid duration (e.g. 15s, 500ms): %w",
			raw, err,
		)
	}
	if selectCap < 0 {
		return 0, fmt.Errorf("server.maxSelectExecutionTime %q must be positive", raw)
	}
	if selectCap == 0 {
		return 0, nil
	}
	return selectCap, nil
}

func logMaxSelectExecutionTime(ctx context.Context, logger *logging.Logger, maxSelectExecutionTime time.Duration) {
	if maxSelectExecutionTime > 0 {
		logger.WithContext(ctx).WithField("module", "server").WithField("maxSelectExecutionTime", maxSelectExecutionTime).
			Info("capping read-only SELECTs on the non-transactional path")
		return
	}
	logger.WithContext(ctx).WithField("module", "server").
		Info("maxSelectExecutionTime not configured; read-only SELECTs uncapped")
}

func dataStoreContextMiddleware(
	app *Application, maxSelectExecutionTime time.Duration, eventInstance string,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, req *http.Request) {
			ctx := database.NewDataStore(app.Database).MergeContext(req.Context())
			ctx = event.ContextWithConfig(ctx, eventInstance)
			// default cap; a per-route middleware may override it later in the chain
			if maxSelectExecutionTime > 0 {
				ctx = database.ContextWithMaxSelectExecutionTime(ctx, maxSelectExecutionTime)
			}
			next.ServeHTTP(responseWriter, req.WithContext(ctx))
		})
	}
}

func resolveOrCreateLogger(loggingConfig *viper.Viper, loggerOptional []*logging.Logger) (logger *logging.Logger) {
	if len(loggerOptional) > 0 && loggerOptional[0] != nil {
		logger = loggerOptional[0]
		logger.Configure(loggingConfig)
	} else {
		logger = logging.NewLoggerFromConfig(loggingConfig)
	}
	return logger
}
