package wiring

import "github.com/Marcuss-ops/PipelineGen/internal/app/wiring/bootstrap"

// Composition-root contract types live in the wiring/bootstrap subpackage; the
// root re-exports them so the app dev loop keeps the historical names.
type (
	RouteRegistrar         = bootstrap.RouteRegistrar
	InternalMediaRegistrar = bootstrap.InternalMediaRegistrar
	HealthProber           = bootstrap.HealthProber
	AppDeps                = bootstrap.AppDeps
	AppHandlers            = bootstrap.AppHandlers
	AppRuntime             = bootstrap.AppRuntime
	AppHealth              = bootstrap.AppHealth
	AppImage               = bootstrap.AppImage
)
