package collector

import "context"

// solverKey and jarKey carry the solver configuration and the shared cookie
// jar through a collection context, the same way accessKey carries the
// request budget. The values are per-run and never serialised.
type solverKey struct{}
type jarKey struct{}

// WithSolver attaches a challenge solver and a persistent cookie jar to a
// collection context. A nil solver or jar leaves the previous behaviour.
func WithSolver(ctx context.Context, solver *SolverOptions, jar *clearanceJar) context.Context {
	if solver != nil {
		ctx = context.WithValue(ctx, solverKey{}, *solver)
	}
	if jar != nil {
		ctx = context.WithValue(ctx, jarKey{}, jar)
	}
	return ctx
}

func solverFrom(ctx context.Context) SolverOptions {
	if s, ok := ctx.Value(solverKey{}).(SolverOptions); ok {
		return s
	}
	return SolverOptions{}
}

func jarFrom(ctx context.Context) *clearanceJar {
	jar, _ := ctx.Value(jarKey{}).(*clearanceJar)
	return jar
}
