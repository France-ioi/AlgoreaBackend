package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-sql-driver/mysql"
	"github.com/sirupsen/logrus" //nolint:depguard // allow to use logrus here as an exception to reference logrus.ErrorLevel in tests
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app/appenv"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
	"github.com/France-ioi/AlgoreaBackend/v2/app/version"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/monkey"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

/* note that the tests of app.New() are very incomplete (even if all exec path are covered) */

func TestNew_Success(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	t.Setenv("ALGOREA_SERVER__COMPRESS", "1")
	app, err := New()
	assert.NotNil(t, app)
	require.NoError(t, err)
	assert.NotNil(t, app.Config)
	assert.NotNil(t, app.Database)
	assert.NotNil(t, app.HTTPHandler)
	assert.NotNil(t, app.apiCtx)
	assert.Len(t, app.HTTPHandler.Middlewares(), 12)
	require.NotEmpty(t, app.HTTPHandler.Routes())
	assert.Equal(t, "/*", app.HTTPHandler.Routes()[0].Pattern) // test default val
}

func TestNew_SuccessNoCompress(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	t.Setenv("ALGOREA_SERVER__COMPRESS", "false")
	app, _ := New()
	assert.Len(t, app.HTTPHandler.Middlewares(), 11)
}

func TestNew_NotDefaultRootPath(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	t.Setenv("ALGOREA_SERVER__ROOTPATH", "/api")
	app, err := New()
	require.NoError(t, err)
	require.NotEmpty(t, app.HTTPHandler.Routes())
	assert.Equal(t, "/api/*", app.HTTPHandler.Routes()[0].Pattern)
}

func TestNew_AcceptsLogger(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	logger, _ := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	require.NotNil(t, app)
	assert.Equal(t, logger, logging.LoggerFromContext(app.Database.GetContext()))

	var called bool
	app.HTTPHandler.Get("/dummy", func(_ http.ResponseWriter, r *http.Request) {
		called = true
		assert.Equal(t, logger, logging.LoggerFromContext(r.Context()))
	})

	request, err := http.NewRequest(http.MethodGet, "/dummy", http.NoBody)
	require.NoError(t, err)
	app.HTTPHandler.ServeHTTP(httptest.NewRecorder(), request)

	assert.True(t, called)
}

func TestNew_CreatesNewLogger(t *testing.T) {
	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	app, err := New()
	require.NoError(t, err)
	require.NotNil(t, app)
	logger := logging.LoggerFromContext(app.Database.GetContext())
	require.NotNil(t, logger)
	config := viper.New()
	config.Set("level", "fatal")
	logger.Configure(config)

	var called bool
	app.HTTPHandler.Get("/dummy", func(_ http.ResponseWriter, r *http.Request) {
		called = true
		assert.Equal(t, logger, logging.LoggerFromContext(r.Context()))
	})

	request, err := http.NewRequest(http.MethodGet, "/dummy", http.NoBody)
	require.NoError(t, err)
	app.HTTPHandler.ServeHTTP(httptest.NewRecorder(), request)

	assert.True(t, called)
}

func TestNew_DBErr(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, hook := logging.NewMockLogger()
	expectedError := errors.New("db opening error")
	monkey.Patch(database.Open, func(context.Context, any) (*database.DB, error) {
		return nil, expectedError
	})
	defer monkey.UnpatchAll()
	app, err := New(logger)
	assert.Nil(t, app)
	require.Equal(t, expectedError, err)
	logMsg := hook.LastEntry()
	require.NotNil(t, logMsg)
	assert.Equal(t, logrus.ErrorLevel, logMsg.Level)
	assert.Equal(t, "db opening error", logMsg.Message)
	assert.Equal(t, "database", logMsg.Data["module"])
}

func TestNew_EventDispatcherErr(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	appenv.SetDefaultEnvToTest()
	// Set an invalid dispatcher type to trigger an error
	t.Setenv("ALGOREA_EVENT__DISPATCHER", "invalid_dispatcher")
	logger, hook := logging.NewMockLogger()
	app, err := New(logger)
	assert.Nil(t, app)
	require.EqualError(t, err, "unable to initialize event dispatcher: unknown event dispatcher type: invalid_dispatcher")
	logMsg := hook.LastEntry()
	require.NotNil(t, logMsg)
	assert.Equal(t, logrus.ErrorLevel, logMsg.Level)
	assert.Equal(t, "unknown event dispatcher type: invalid_dispatcher", logMsg.Message)
	assert.Equal(t, "event", logMsg.Data["module"])
}

func TestNew_DBConfigError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	patch := monkey.Patch(DBConfig, func(_ *viper.Viper) (config *mysql.Config, err error) {
		return nil, errors.New("dberror")
	})
	defer patch.Unpatch()
	_, err := New()
	assert.EqualError(t, err, "unable to load the 'database' configuration: dberror")
}

func TestNew_TokenConfigError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	patch := monkey.Patch(LoadConfig, func() *viper.Viper {
		globalConfig := viper.New()
		globalConfig.Set("token.PublicKeyFile", "notafile")
		return globalConfig
	})
	defer patch.Unpatch()
	_, err := New()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no such file or directory")
}

func TestNew_DomainsConfigError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	patch := monkey.Patch(LoadConfig, func() *viper.Viper {
		globalConfig := viper.New()
		globalConfig.Set("domains", []int{1, 2})
		return globalConfig
	})
	defer patch.Unpatch()
	_, err := New()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to load the 'domain' configuration: 2 error(s) decoding")
}

func TestNew_CORSConfigError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	appenv.SetDefaultEnvToTest()
	// allowCredentials=true with no allowedOrigins resolves to the
	// fail-closed sentinel, which corsConfig rejects at startup.
	t.Setenv("ALGOREA_CORS__ALLOWCREDENTIALS", "true")
	_, err := New()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to load the 'cors' configuration:")
}

// The goal of the following `TestMiddlewares*` tests are not to test the middleware themselves
// but their interaction (impacted by the order of definition)

func TestMiddlewares_OnPanic(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	logger, hook := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	router := app.HTTPHandler
	router.Get("/dummy", func(http.ResponseWriter, *http.Request) {
		panic("error in service")
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	nbLogsBeforeRequest := len(hook.AllEntries())
	request, _ := http.NewRequest(http.MethodGet, srv.URL+"/dummy", http.NoBody)
	request.Header.Set("X-Forwarded-For", "1.1.1.1")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	if err != nil {
		return
	}
	respBody, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()

	// check that the error has been handled by the recover
	assert.Equal(t, http.StatusInternalServerError, response.StatusCode)
	assert.Equal(t, "Internal Server Error\n", string(respBody))
	assert.Equal(t, "text/plain; charset=utf-8", response.Header.Get("Content-Type"))
	assert.Equal(t, "no-store", response.Header.Get("Cache-Control"))
	allLogs := hook.AllEntries()
	require.Equal(t, 2, len(allLogs)-nbLogsBeforeRequest)
	// check that the req id is correct
	assert.Equal(t, allLogs[len(allLogs)-1].Data["req_id"], allLogs[len(allLogs)-2].Data["req_id"])
	// check that the recover put the error info in the logs
	assert.Equal(t, "error in service", hook.LastEntry().Data["panic"])
	assert.NotNil(t, hook.LastEntry().Data["stack"])
	// check that the real IP is used in the logs
	assert.Equal(t, "1.1.1.1", allLogs[len(allLogs)-1].Data["remote_addr"])
	assert.Equal(t, "1.1.1.1", allLogs[len(allLogs)-2].Data["remote_addr"])
}

func TestMiddlewares_OnSuccess(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	t.Setenv("ALGOREA_SERVER__COMPRESS", "1")
	logger, hook := logging.NewMockLogger()
	app, _ := New(logger)
	router := app.HTTPHandler
	router.Get("/dummy", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"data\":\"datadatadata\"}"))
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	nbLogsBeforeRequest := len(hook.AllEntries())
	request, _ := http.NewRequest(http.MethodGet, srv.URL+"/dummy", http.NoBody)
	request.Header.Set("X-Real-IP", "1.1.1.1")
	request.Header.Set("Accept-Encoding", "gzip, deflate")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	if err != nil {
		return
	}
	defer func() { _ = response.Body.Close() }()
	assert.NotNil(t, response.Header.Get("Content-Type"))
	assert.Equal(t, "application/json", response.Header.Get("Content-Type"))
	allLogs := hook.AllEntries()
	require.Equal(t, 2, len(allLogs)-nbLogsBeforeRequest)
	// check that the req id is correct
	assert.Equal(t, allLogs[len(allLogs)-1].Data["req_id"], allLogs[len(allLogs)-2].Data["req_id"])
	// check that the real IP is used in the logs
	assert.Equal(t, "1.1.1.1", allLogs[len(allLogs)-1].Data["remote_addr"])
	assert.Equal(t, "1.1.1.1", allLogs[len(allLogs)-2].Data["remote_addr"])
	// check that the compression has been applied but the length in the logs is not altered by compression i
	assert.Equal(t, 23, hook.LastEntry().Data["resp_bytes_length"])
	assert.Equal(t, "gzip", response.Header.Get("Content-Encoding"))
	assert.Equal(t, version.Get(), response.Header.Get("Backend-Version"))
	assert.Equal(t, "no-store", response.Header.Get("Cache-Control"))
}

func TestMiddlewares_OnHandlerError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	logger, _ := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	router := app.HTTPHandler
	router.Get("/dummy-unauthorized", service.AppHandler(func(http.ResponseWriter, *http.Request) error {
		return &service.APIError{HTTPStatusCode: http.StatusUnauthorized, EmbeddedError: errors.New("no access token")}
	}).ServeHTTP)
	router.Get("/dummy-not-found", service.AppHandler(func(http.ResponseWriter, *http.Request) error {
		return service.ErrNotFound(errors.New("missing"))
	}).ServeHTTP)
	srv := httptest.NewServer(router)
	defer srv.Close()

	for _, path := range []string{"/dummy-unauthorized", "/dummy-not-found"} {
		response, requestErr := http.Get(srv.URL + path)
		require.NoError(t, requestErr)
		_ = response.Body.Close()
		assert.Equal(t, "no-store", response.Header.Get("Cache-Control"), "path %s", path)
		assert.Equal(t, version.Get(), response.Header.Get("Backend-Version"), "path %s", path)
	}
}

func TestMiddlewares_HandlerCanOverrideCacheControl(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	logger, _ := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	router := app.HTTPHandler
	router.Get("/dummy-cacheable", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	response, err := http.Get(srv.URL + "/dummy-cacheable")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "public, max-age=60", response.Header.Get("Cache-Control"))
	assert.Equal(t, version.Get(), response.Header.Get("Backend-Version"))
}

func TestMiddlewares_AppliesMaxSelectExecutionTime(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	t.Setenv("ALGOREA_SERVER__MAXSELECTEXECUTIONTIME", "1500ms")
	logger, _ := logging.NewMockLogger()
	application, err := New(logger)
	require.NoError(t, err)

	gotCh := make(chan time.Duration, 1)
	application.HTTPHandler.Get("/max-select-cap", func(_ http.ResponseWriter, r *http.Request) {
		gotCh <- database.MaxSelectExecutionTimeFromContext(r.Context())
	})
	srv := httptest.NewServer(application.HTTPHandler)
	defer srv.Close()

	response, err := http.Get(srv.URL + "/max-select-cap")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, 1500*time.Millisecond, <-gotCh)
}

func TestNew_MountsPprofInDev(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	monkey.Patch(appenv.IsEnvDev, func() bool { return true })

	logger, _ := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	require.NotNil(t, app)

	srv := httptest.NewServer(app.HTTPHandler)
	defer srv.Close()

	request, _ := http.NewRequest(http.MethodGet, srv.URL+"/debug", http.NoBody)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "Types of profiles available:")
}

func TestNew_DoesNotMountPprofInEnvironmentsOtherThanDev(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	monkey.Patch(appenv.IsEnvDev, func() bool { return false })

	logger, _ := logging.NewMockLogger()
	app, err := New(logger)
	require.NoError(t, err)
	require.NotNil(t, app)

	srv := httptest.NewServer(app.HTTPHandler)
	defer srv.Close()

	request, _ := http.NewRequest(http.MethodGet, srv.URL+"/debug", http.NoBody)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	assert.Equal(t, 404, response.StatusCode)
}

func TestNew_DisableResultsPropagation(t *testing.T) {
	for _, configSettingValue := range []bool{true, false} {
		t.Run(fmt.Sprintf("disableForResults=%t", configSettingValue), func(t *testing.T) {
			testoutput.SuppressIfPasses(t)

			mockDatabaseOpen()
			defer monkey.UnpatchAll()

			appenv.SetDefaultEnvToTest()
			t.Setenv("ALGOREA_PROPAGATION__DISABLEFORRESULTS", strconv.FormatBool(configSettingValue))
			logger, _ := logging.NewMockLogger()
			app, _ := New(logger)
			assert.Equal(t, configSettingValue, database.NewDataStore(app.Database).IsResultsPropagationProhibited())

			router := app.HTTPHandler
			router.Get("/dummy", func(_ http.ResponseWriter, r *http.Request) {
				assert.Equal(t, configSettingValue, database.NewDataStoreWithContext(r.Context(), app.Database).IsResultsPropagationProhibited())
			})

			srv := httptest.NewServer(router)
			defer srv.Close()

			request, _ := http.NewRequest(http.MethodGet, srv.URL+"/dummy", http.NoBody)
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			_, _ = io.ReadAll(response.Body)
			_ = response.Body.Close()
		})
	}
}

func TestNew_PropagationLogChunkCountersConfig(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("logChunkCounters=%t", enabled), func(t *testing.T) {
			testoutput.SuppressIfPasses(t)

			mockDatabaseOpen()
			defer monkey.UnpatchAll()
			defer database.SetPropagationLogChunkCounters(true)

			appenv.SetDefaultEnvToTest()
			// Subconfig env is ALGOREA_PROPAGATION__<KEY> (prefix ends with _; viper joins with _).
			t.Setenv("ALGOREA_PROPAGATION__LOGCHUNKCOUNTERS", strconv.FormatBool(enabled))
			app, err := New()
			require.NoError(t, err)
			require.NotNil(t, app)
			assert.Equal(t, enabled, database.PropagationLogChunkCountersEnabled())
		})
	}
}

func TestResolveMaxSelectExecutionTime(t *testing.T) {
	tests := []struct {
		name    string
		raw     any
		want    time.Duration
		wantErr string
	}{
		{name: "unset", want: 0},
		{name: "zero string", raw: "0", want: 0},
		{name: "zero duration", raw: "0s", want: 0},
		{name: "valid duration", raw: "15s", want: 15 * time.Second},
		{name: "valid milliseconds", raw: "500ms", want: 500 * time.Millisecond},
		{
			name:    "bare number",
			raw:     15,
			wantErr: `server.maxSelectExecutionTime "15" is not a valid duration (e.g. 15s, 500ms): time: missing unit in duration "15"`,
		},
		{
			name:    "malformed with space",
			raw:     "15 s",
			wantErr: `server.maxSelectExecutionTime "15 s" is not a valid duration (e.g. 15s, 500ms): time: unknown unit " s" in duration "15 s"`,
		},
		{
			name:    "malformed unit",
			raw:     "15sec",
			wantErr: `server.maxSelectExecutionTime "15sec" is not a valid duration (e.g. 15s, 500ms): time: unknown unit "sec" in duration "15sec"`,
		},
		{
			name: "malformed spaced milliseconds",
			raw:  "15000 ms",
			wantErr: `server.maxSelectExecutionTime "15000 ms" is not a valid duration ` +
				`(e.g. 15s, 500ms): time: unknown unit " ms" in duration "15000 ms"`,
		},
		{
			name:    "negative duration",
			raw:     "-5s",
			wantErr: `server.maxSelectExecutionTime "-5s" must be positive`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverConfig := viper.New()
			if tt.raw != nil {
				serverConfig.Set("maxSelectExecutionTime", tt.raw)
			}
			got, err := resolveMaxSelectExecutionTime(serverConfig)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadAppConfigs_RejectsInvalidMaxSelectExecutionTime(t *testing.T) {
	testoutput.SuppressIfPasses(t)
	appenv.SetDefaultEnvToTest()

	config := LoadConfig()
	config.Set("server.maxSelectExecutionTime", "15 s")
	_, err := loadAppConfigs(config)
	require.EqualError(t, err,
		`unable to load the 'server' configuration: server.maxSelectExecutionTime "15 s" `+
			`is not a valid duration (e.g. 15s, 500ms): time: unknown unit " s" in duration "15 s"`)
}

func TestNew_RejectsInvalidMaxSelectExecutionTime(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	appenv.SetDefaultEnvToTest()
	t.Setenv("ALGOREA_SERVER__MAXSELECTEXECUTIONTIME", "15")
	_, err := New()
	require.EqualError(t, err,
		`unable to load the 'server' configuration: server.maxSelectExecutionTime "15" `+
			`is not a valid duration (e.g. 15s, 500ms): time: missing unit in duration "15"`)
}

func TestLoadAppConfigs_RejectsLegacyServerPropagationKeys(t *testing.T) {
	appenv.SetDefaultEnvToTest()

	const (
		errPropagationEndpoint = "config key 'server.propagation_endpoint' " +
			"(env ALGOREA_SERVER__PROPAGATION_ENDPOINT) has been replaced by " +
			"'propagation.async: true' with 'event.dispatcher: sqs' " +
			"(env ALGOREA_PROPAGATION__ASYNC / ALGOREA_EVENT__DISPATCHER)"
		errDisableForResults = "config key 'server.disableResultsPropagation' " +
			"(env ALGOREA_SERVER__DISABLERESULTSPROPAGATION) has been renamed to " +
			"'propagation.disableForResults' (env ALGOREA_PROPAGATION__DISABLEFORRESULTS)"
	)

	t.Run("config file: propagation_endpoint", func(t *testing.T) {
		testoutput.SuppressIfPasses(t)
		config := LoadConfig()
		config.Set("server.propagation_endpoint", "/legacy")
		_, err := loadAppConfigs(config)
		require.EqualError(t, err, errPropagationEndpoint)
	})

	t.Run("config file: disableResultsPropagation", func(t *testing.T) {
		testoutput.SuppressIfPasses(t)
		config := LoadConfig()
		config.Set("server.disableResultsPropagation", true)
		_, err := loadAppConfigs(config)
		require.EqualError(t, err, errDisableForResults)
	})

	t.Run("env: ALGOREA_SERVER__PROPAGATION_ENDPOINT", func(t *testing.T) {
		testoutput.SuppressIfPasses(t)
		t.Setenv("ALGOREA_SERVER__PROPAGATION_ENDPOINT", "/legacy-env")
		_, err := New()
		require.EqualError(t, err, errPropagationEndpoint)
	})

	t.Run("env: ALGOREA_SERVER__DISABLERESULTSPROPAGATION", func(t *testing.T) {
		testoutput.SuppressIfPasses(t)
		t.Setenv("ALGOREA_SERVER__DISABLERESULTSPROPAGATION", "true")
		_, err := New()
		require.EqualError(t, err, errDisableForResults)
	})
}

func TestApplication_Reset_ClosesExistingDatabase(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	mockDatabaseOpen()
	defer monkey.UnpatchAll()

	appenv.SetDefaultEnvToTest()
	application, err := New()
	require.NoError(t, err)
	require.NotNil(t, application.Database)

	mockDatabaseOpen()
	require.NoError(t, application.Reset(LoadConfig()))
	assert.NotNil(t, application.Database)
}

func mockDatabaseOpen() {
	var openPatch *monkey.PatchGuard
	openPatch = monkey.Patch(database.Open, func(ctx context.Context, _ any) (*database.DB, error) {
		defer openPatch.Restore()
		openPatch.Unpatch()
		db, _ := database.NewDBMock(ctx)
		return db, nil
	})
}

func TestApplyDatabaseSessionParams_InvalidSessionParams(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	ctx, logger, _ := logging.NewContextWithNewMockLogger()
	config := viper.New()
	config.Set("database.sessionParams", map[string]string{
		"bad name": "5",
	})

	err := applyDatabaseSessionParams(ctx, logger, config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database.sessionParams")
}

// Covers Application.Reset's error return when sessionParams are invalid (app.go:120-121).
// The helper alone is covered above; Codecov still requires the caller path.
func TestNew_InvalidSessionParams(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	appenv.SetDefaultEnvToTest()
	var loadConfigPatch *monkey.PatchGuard
	loadConfigPatch = monkey.Patch(LoadConfig, func() *viper.Viper {
		loadConfigPatch.Unpatch()
		config := LoadConfig()
		loadConfigPatch.Restore()
		config.Set("database.sessionParams", map[string]string{
			"bad name": "5",
		})
		return config
	})
	defer monkey.UnpatchAll()

	app, err := New()
	assert.Nil(t, app)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to load the 'database.sessionParams' configuration")
}

func TestApplyDatabaseSessionParams_NoSessionParams(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	ctx, logger, hook := logging.NewContextWithNewMockLogger()
	config := viper.New()

	err := applyDatabaseSessionParams(ctx, logger, config)
	require.NoError(t, err)
	require.NotEmpty(t, hook.AllEntries())
	assert.Equal(t, "info", hook.LastEntry().Level.String())
	assert.Contains(t, hook.LastEntry().Message, "no MySQL session params configured")
}

func TestApplyDatabaseSessionParams_WithSessionParams(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	ctx, logger, hook := logging.NewContextWithNewMockLogger()
	config := viper.New()
	config.Set("database.sessionParams", map[string]string{
		"innodb_lock_wait_timeout": "5",
	})
	defer func() { require.NoError(t, database.SetSessionParams(nil)) }()

	err := applyDatabaseSessionParams(ctx, logger, config)
	require.NoError(t, err)
	require.NotEmpty(t, hook.AllEntries())
	assert.Equal(t, "info", hook.LastEntry().Level.String())
	assert.Contains(t, hook.LastEntry().Message, "pinning MySQL session params")
}

func TestApplication_ContextWithEventDispatcher(t *testing.T) {
	mockDispatcher := event.NewMockDispatcher()
	application := &Application{
		EventDispatcher: mockDispatcher,
		EventInstance:   "staging",
	}
	ctx := application.ContextWithEventDispatcher(context.Background())
	assert.Equal(t, mockDispatcher, event.DispatcherFromContext(ctx))

	event.Dispatch(ctx, event.TypeGroupResultsExportCompleted, map[string]any{"export_id": "x"})
	events := mockDispatcher.GetEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "staging", events[0].Instance)
	assert.Equal(t, event.TypeGroupResultsExportCompleted, events[0].Type)
	assert.NotEmpty(t, events[0].RequestID)
	assert.Equal(t, events[0].RequestID, middleware.GetReqID(ctx))
}

func TestApplication_ContextWithEventDispatcher_PreservesExistingRequestID(t *testing.T) {
	mockDispatcher := event.NewMockDispatcher()
	application := &Application{
		EventDispatcher: mockDispatcher,
		EventInstance:   "staging",
	}
	ctx := context.WithValue(context.Background(), middleware.RequestIDKey, "http-req-id")
	ctx = application.ContextWithEventDispatcher(ctx)
	assert.Equal(t, "http-req-id", middleware.GetReqID(ctx))
}
