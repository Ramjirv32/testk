package aiagent

// RouteKind classifies how a parsed Intent should be executed.
type RouteKind string

const (
	RouteDeterministicGreeting    RouteKind = "deterministic_greeting"
	RouteDeterministicSection     RouteKind = "deterministic_section"
	RouteDeterministicQSTop       RouteKind = "deterministic_qs_top"
	RouteDeterministicCollegeList RouteKind = "deterministic_college_list"
	RouteDeterministicCount       RouteKind = "deterministic_count"
	RouteAuthRequired             RouteKind = "auth_required"
	RouteAgenticWorkflow          RouteKind = "agentic_workflow"
)

// DecideRoute selects the execution path for a typed Intent.
func DecideRoute(in Intent, isAuthenticated bool) RouteKind {
	if in.NeedsAuth && !isAuthenticated {
		return RouteAuthRequired
	}
	switch in.Topic {
	case "greeting":
		return RouteDeterministicGreeting
	case "count":
		return RouteDeterministicCount
	case "qs_top":
		return RouteDeterministicQSTop
	case "college_list":
		return RouteDeterministicCollegeList
	default:
		return RouteAgenticWorkflow
	}
}
