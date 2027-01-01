package restart

import "xggit/internal/feature"

const available feature.AvailabilityID = "restart"

// Feature is everything restarting adds to the application. Its state is in the
// contract of the updates.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name:  "restart",
		Rules: []feature.Rule[Host]{{ID: available, Unavailable: func(h Host, _ feature.Question) string { return h.Restarts().Unavailable(h) }}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "app.restart", Outcomes: restartStages(), Sequence: feature.Standalone, Title: "重启应用", Action: "restart", Parameters: []feature.Parameter{{Name: "projectionToken", Title: "重启状态版本", Type: "string"}},
				Admission: feature.AdmitResolved, Availability: available, State: feature.StateUpdate, Result: feature.ResultUpdate, Async: true, ApplicationControl: true,
			}, prepare),
		},
	}
}
