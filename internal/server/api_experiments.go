package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/stats"
	"github.com/traction-analytics/traction/internal/store"
)

// --- Namespaces (Mutual Exclusion) ---

func (s *Server) handleListNamespaces(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Experiments.ListNamespaces(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"namespaces": list})
}

func (s *Server) handleCreateNamespace(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Namespace
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if !flagKeyRe.MatchString(strings.TrimSpace(req.Key)) {
		writeError(w, http.StatusBadRequest, "invalid namespace key")
		return
	}
	req.ID = auth.NewID("ns")
	req.ProjectID = projectID
	req.Name = firstNonEmptyStr(req.Name, req.Key)
	req.CreatedAt = time.Now().UTC()
	if err := s.bundle.Experiments.CreateNamespace(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"namespace": req})
}

func (s *Server) handleDeleteNamespace(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	nsID := r.PathValue("namespaceId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Experiments.DeleteNamespace(r.Context(), projectID, nsID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Metrics ---

func (s *Server) handleListMetrics(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Experiments.ListMetrics(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"metrics": list})
}

func (s *Server) handleCreateMetric(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Metric
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "metric name is required")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("mtr")
	req.ProjectID = projectID
	if req.Type == "" {
		req.Type = store.MetricTypeBinomial
	}
	if req.Direction == "" {
		req.Direction = store.MetricDirIncrease
	}
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Experiments.CreateMetric(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"metric": req})
}

func (s *Server) handleUpdateMetric(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	m, err := s.bundle.Experiments.GetMetric(r.Context(), projectID, r.PathValue("metricId"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	id, createdAt := m.ID, m.CreatedAt
	m.FunnelSteps = append([]string(nil), m.FunnelSteps...)
	// Decoding over what is stored keeps the fields the request leaves out.
	if err := decodeJSON(w, r, m); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(m.Name) == "" {
		writeError(w, http.StatusBadRequest, "metric name is required")
		return
	}
	m.ID, m.ProjectID, m.CreatedAt, m.UpdatedAt = id, projectID, createdAt, time.Now().UTC()
	if err := s.bundle.Experiments.UpdateMetric(r.Context(), m); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"metric": m})
}

func (s *Server) handleDeleteMetric(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	metricID := r.PathValue("metricId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Experiments.DeleteMetric(r.Context(), projectID, metricID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Sample Size / Power Calculator ---

func (s *Server) handlePowerCalculator(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	metricID := q.Get("metric_id")
	mdePct, _ := strconv.ParseFloat(q.Get("mde_pct"), 64)
	if mdePct <= 0 {
		mdePct = 15
	}
	alpha, _ := strconv.ParseFloat(q.Get("alpha"), 64)
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	power, _ := strconv.ParseFloat(q.Get("power"), 64)
	if power <= 0 || power >= 1 {
		power = 0.80
	}
	variants, _ := strconv.Atoi(q.Get("variants"))
	if variants < 2 {
		variants = 2
	}

	baselineRate := 0.10
	mean := 0.0
	stddev := 0.0
	observedUsers30d := int64(0)
	isBinomial := true

	if metricID != "" {
		if m, err := s.bundle.Experiments.GetMetric(r.Context(), projectID, metricID); err == nil {
			rVal, mVal, sdVal, users, _ := s.bundle.Experiments.QueryMetricBaseline(r.Context(), projectID, m, 30)
			observedUsers30d = users
			if m.Type == store.MetricTypeBinomial || m.Type == store.MetricTypeFunnel || m.Type == store.MetricTypeRetention {
				if rVal > 0 {
					baselineRate = rVal
				}
			} else {
				isBinomial = false
				mean = mVal
				stddev = sdVal
			}
		}
	}
	if brStr := q.Get("baseline_rate"); brStr != "" {
		if v, err := strconv.ParseFloat(brStr, 64); err == nil && v > 0 && v < 1 {
			baselineRate = v
			isBinomial = true
		}
	}

	var perVariant int64
	if isBinomial {
		perVariant = stats.SampleSizeBinomial(baselineRate, mdePct/100.0, alpha, power)
	} else {
		perVariant = stats.SampleSizeContinuous(mean, stddev, mdePct/100.0, alpha, power)
	}
	totalRequired := perVariant * int64(variants)
	estDays := 0
	if observedUsers30d > 0 && totalRequired > 0 {
		daily := float64(observedUsers30d) / 30.0
		if daily > 0 {
			estDays = int((float64(totalRequired) / daily) + 0.999)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"baseline_rate":      baselineRate,
		"mean":               mean,
		"stddev":             stddev,
		"observed_users_30d": observedUsers30d,
		"per_variant":        perVariant,
		"total_required":     totalRequired,
		"estimated_days":     estDays,
	})
}

// --- Experiments ---

func (s *Server) handleListExperiments(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Experiments.ListExperiments(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"experiments": list})
}

func (s *Server) handleCreateExperiment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Experiment
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.FlagID) == "" {
		writeError(w, http.StatusBadRequest, "name and flag_id are required")
		return
	}
	if req.EnvironmentID == "" {
		if envs, err := s.bundle.Flags.ListEnvironments(r.Context(), projectID); err == nil && len(envs) > 0 {
			req.EnvironmentID = envs[0].ID
		}
	}
	if _, err := s.bundle.Flags.GetFlag(r.Context(), projectID, req.FlagID, ""); err != nil {
		handleStoreErr(w, err)
		return
	}
	if _, err := s.bundle.Flags.GetEnvironment(r.Context(), projectID, req.EnvironmentID); err != nil {
		handleStoreErr(w, err)
		return
	}
	if len(req.Variants) < 2 {
		req.Variants = []store.ExperimentVariant{
			{Key: "false", Name: "Control", IsControl: true, WeightBps: 5000},
			{Key: "true", Name: "Treatment", IsControl: false, WeightBps: 5000},
		}
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("exp")
	req.ProjectID = projectID
	req.Status = store.ExperimentStatusDraft
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Experiments.CreateExperiment(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	created, _ := s.bundle.Experiments.GetExperiment(r.Context(), projectID, req.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"experiment": created})
}

func (s *Server) handleUpdateExperimentAction(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	expID := r.PathValue("experimentId")
	action := r.PathValue("action")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	exp, err := s.bundle.Experiments.GetExperiment(r.Context(), projectID, expID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	now := time.Now().UTC()
	u := currentUser(r)
	actorID := ""
	if u != nil {
		actorID = u.ID
	}

	switch action {
	case "start":
		exp.Status = store.ExperimentStatusRunning
		if exp.StartedAt == nil {
			exp.StartedAt = &now
		}
		exp.EndedAt = nil
		// Sync flag default weights & enable it in target environment!
		if f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, exp.FlagID, exp.EnvironmentID); err == nil && f.Config != nil {
			weights := map[string]int{}
			for _, v := range exp.Variants {
				weights[v.Key] = v.WeightBps * exp.TrafficAllocationBps / 10000
			}
			f.Config.Enabled = true
			f.Config.DefaultWeights = weights
			f.Config.RolloutBps = exp.TrafficAllocationBps
			_, _ = s.bundle.Flags.UpdateFlagConfig(r.Context(), projectID, exp.FlagID, exp.EnvironmentID, f.Config, actorID, "Started experiment: "+exp.Name)
			s.streamHub.Publish(exp.EnvironmentID, f.Key, "experiment_started")
		}
	case "pause":
		exp.Status = store.ExperimentStatusPaused
		if f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, exp.FlagID, exp.EnvironmentID); err == nil {
			s.streamHub.Publish(exp.EnvironmentID, f.Key, "experiment_paused")
		}
	case "conclude":
		exp.Status = store.ExperimentStatusConcluded
		exp.EndedAt = &now
		if f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, exp.FlagID, exp.EnvironmentID); err == nil {
			s.streamHub.Publish(exp.EnvironmentID, f.Key, "experiment_concluded")
		}
	case "ship":
		var req struct {
			VariantKey string `json:"variant_key"`
		}
		_ = decodeJSON(w, r, &req)
		winner := strings.TrimSpace(req.VariantKey)
		if winner == "" {
			writeError(w, http.StatusBadRequest, "variant_key is required to ship winner")
			return
		}
		exp.Status = store.ExperimentStatusConcluded
		exp.WinnerVariant = winner
		exp.EndedAt = &now
		// Promote winning variant to 100% on the linked flag atomically!
		if f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, exp.FlagID, exp.EnvironmentID); err == nil && f.Config != nil {
			f.Config.Enabled = true
			f.Config.DefaultVariantKey = winner
			f.Config.DefaultWeights = map[string]int{}
			f.Config.RolloutBps = 10000
			_, _ = s.bundle.Flags.UpdateFlagConfig(r.Context(), projectID, exp.FlagID, exp.EnvironmentID, f.Config, actorID, fmt.Sprintf("Shipped winner %q from experiment %s", winner, exp.Name))
			s.streamHub.Publish(exp.EnvironmentID, f.Key, "experiment_shipped")
			s.webhooks.Emit(projectID, "experiment.shipped", fmt.Sprintf("Experiment `%s` shipped winner `%s` on flag `%s`", exp.Name, winner, f.Key), map[string]any{"experiment_id": exp.ID, "winner": winner, "flag_key": f.Key})
		}
	default:
		writeError(w, http.StatusBadRequest, "unknown experiment action")
		return
	}
	exp.UpdatedAt = now
	if err := s.bundle.Experiments.UpdateExperiment(r.Context(), exp); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"experiment": exp})
}

func (s *Server) handleDeleteExperiment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	expID := r.PathValue("experimentId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Experiments.DeleteExperiment(r.Context(), projectID, expID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type experimentMetricResult struct {
	Metric      store.Metric                         `json:"metric"`
	Role        string                               `json:"role"`
	Control     stats.VariantComparison              `json:"control"`
	Variants    []stats.VariantComparison            `json:"variants"`
	Breakdowns  map[string][]stats.VariantComparison `json:"breakdowns,omitempty"`
	HasWarning  bool                                 `json:"has_warning"`
	WarningText string                               `json:"warning_text,omitempty"`
}

func (s *Server) handleExperimentResults(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	expID := r.PathValue("experimentId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	exp, err := s.bundle.Experiments.GetExperiment(r.Context(), projectID, expID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	breakdown := strings.TrimSpace(r.URL.Query().Get("breakdown"))
	flagKey := exp.FlagKey
	if flagKey == "" {
		if f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, exp.FlagID, ""); err == nil {
			flagKey = f.Key
		}
	}

	health, err := s.bundle.Experiments.QueryExperimentHealth(r.Context(), exp, flagKey)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	// Build SRM check.
	obs := make([]int64, len(exp.Variants))
	weights := make([]float64, len(exp.Variants))
	controlKey := ""
	for i, v := range exp.Variants {
		obs[i] = health.CountsByVariant[v.Key]
		weights[i] = float64(v.WeightBps)
		if v.IsControl {
			controlKey = v.Key
		}
	}
	if controlKey == "" && len(exp.Variants) > 0 {
		controlKey = exp.Variants[0].Key
	}
	srm := stats.CheckSRM(obs, weights)

	// Peeking warning.
	elapsedDays := 0
	if exp.StartedAt != nil {
		elapsedDays = int(time.Since(*exp.StartedAt).Hours() / 24.0)
	}
	peekingWarning := ""
	if exp.Status == store.ExperimentStatusRunning {
		if exp.MinDays > 0 && elapsedDays < exp.MinDays {
			peekingWarning = fmt.Sprintf("Only %d of %d recommended days elapsed — avoid peeking early.", elapsedDays, exp.MinDays)
		} else if exp.MinSampleSize > 0 && health.TotalUsers < int64(exp.MinSampleSize) {
			peekingWarning = fmt.Sprintf("Sample size (%d) is below target (%d users).", health.TotalUsers, exp.MinSampleSize)
		}
	}

	metricResults := make([]experimentMetricResult, 0, len(exp.Metrics))
	for _, mr := range exp.Metrics {
		m, err := s.bundle.Experiments.GetMetric(r.Context(), projectID, mr.MetricID)
		if err != nil {
			continue
		}
		overallRaw, bdRaw, err := s.bundle.Experiments.QueryExperimentMetricData(r.Context(), exp, flagKey, m, breakdown)
		if err != nil {
			continue
		}
		ctrlComp, varComps := compareRawVariants(overallRaw, controlKey, m, exp.SignificanceLevel)
		res := experimentMetricResult{
			Metric:   *m,
			Role:     mr.Role,
			Control:  ctrlComp,
			Variants: varComps,
		}
		if breakdown != "" && len(bdRaw) > 0 {
			res.Breakdowns = map[string][]stats.VariantComparison{}
			for bdKey, rows := range bdRaw {
				_, vc := compareRawVariants(rows, controlKey, m, exp.SignificanceLevel)
				res.Breakdowns[bdKey] = vc
			}
		}
		if mr.Role == "guardrail" || m.IsGuardrail {
			for _, vc := range varComps {
				if vc.IsHarmful {
					res.HasWarning = true
					res.WarningText = fmt.Sprintf("Guardrail degraded on variant %q (p=%.4f)", vc.VariantKey, vc.PValue)
					if exp.AutoStopOnGuardrail && exp.Status == store.ExperimentStatusRunning {
						s.autoStopExperiment(r.Context(), exp, m.Name, vc.VariantKey, res.WarningText)
					}
				}
			}
		}
		metricResults = append(metricResults, res)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"experiment":      exp,
		"health":          health,
		"srm":             srm,
		"elapsed_days":    elapsedDays,
		"peeking_warning": peekingWarning,
		"metrics":         metricResults,
	})
}

func (s *Server) autoStopExperiment(ctx context.Context, exp *store.Experiment, metricName, variantKey, reason string) {
	now := time.Now().UTC()
	exp.Status = store.ExperimentStatusPaused
	exp.UpdatedAt = now
	_ = s.bundle.Experiments.UpdateExperiment(ctx, exp)
	if f, err := s.bundle.Flags.GetFlag(ctx, exp.ProjectID, exp.FlagID, exp.EnvironmentID); err == nil && f.Config != nil {
		f.Config.Enabled = false
		_, _ = s.bundle.Flags.UpdateFlagConfig(ctx, exp.ProjectID, exp.FlagID, exp.EnvironmentID, f.Config, "guardrail", reason)
		s.streamHub.Publish(exp.EnvironmentID, f.Key, "guardrail_auto_stop")
	}
	s.webhooks.Emit(exp.ProjectID, "experiment.guardrail", reason, map[string]any{"experiment_id": exp.ID, "metric": metricName, "variant": variantKey})
}

// CheckGuardrails evaluates every running experiment with auto_stop_on_guardrail enabled.
func (s *Server) CheckGuardrails(ctx context.Context) {
	exps, err := s.bundle.Experiments.ListRunningGuardrailExperiments(ctx)
	if err != nil {
		return
	}
	for i := range exps {
		exp := &exps[i]
		controlKey := ""
		for _, v := range exp.Variants {
			if v.IsControl {
				controlKey = v.Key
				break
			}
		}
		if controlKey == "" && len(exp.Variants) > 0 {
			controlKey = exp.Variants[0].Key
		}
		flagKey := exp.FlagKey
		if flagKey == "" {
			if f, err := s.bundle.Flags.GetFlag(ctx, exp.ProjectID, exp.FlagID, ""); err == nil {
				flagKey = f.Key
			}
		}
		if flagKey == "" {
			continue
		}
		for _, mr := range exp.Metrics {
			m, err := s.bundle.Experiments.GetMetric(ctx, exp.ProjectID, mr.MetricID)
			if err != nil || (mr.Role != "guardrail" && !m.IsGuardrail) {
				continue
			}
			overallRaw, _, err := s.bundle.Experiments.QueryExperimentMetricData(ctx, exp, flagKey, m, "")
			if err != nil {
				continue
			}
			_, varComps := compareRawVariants(overallRaw, controlKey, m, exp.SignificanceLevel)
			stopped := false
			for _, vc := range varComps {
				if vc.IsHarmful {
					msg := fmt.Sprintf("Guardrail degraded on variant %q (p=%.4f)", vc.VariantKey, vc.PValue)
					s.autoStopExperiment(ctx, exp, m.Name, vc.VariantKey, msg)
					stopped = true
					break
				}
			}
			if stopped {
				break
			}
		}
	}
}

func compareRawVariants(rows []store.ExperimentRawVariantData, controlKey string, m *store.Metric, alpha float64) (stats.VariantComparison, []stats.VariantComparison) {
	decreaseIsGood := m.Direction == store.MetricDirDecrease
	isBinomial := m.Type == store.MetricTypeBinomial || m.Type == store.MetricTypeFunnel || m.Type == store.MetricTypeRetention
	isRatio := m.Type == store.MetricTypeRatio && m.DenominatorEvent != ""

	var ctrl store.ExperimentRawVariantData
	found := false
	for _, r := range rows {
		if r.VariantKey == controlKey {
			ctrl = r
			found = true
			break
		}
	}
	if !found && len(rows) > 0 {
		ctrl = rows[0]
	}

	ctrlComp := stats.VariantComparison{
		VariantKey:  ctrl.VariantKey,
		Users:       ctrl.Users,
		Conversions: ctrl.Conversions,
	}
	if ctrl.Users > 0 {
		if isBinomial {
			ctrlComp.RateOrMean = float64(ctrl.Conversions) / float64(ctrl.Users)
		} else if isRatio {
			if ctrl.DenomSum > 0 {
				ctrlComp.RateOrMean = ctrl.Sum / ctrl.DenomSum
			}
		} else {
			ctrlComp.RateOrMean = ctrl.Sum / float64(ctrl.Users)
		}
		ctrlComp.ControlRateOrMean = ctrlComp.RateOrMean
	}

	varComps := make([]stats.VariantComparison, 0)
	for _, r := range rows {
		if r.VariantKey == ctrl.VariantKey {
			continue
		}
		if isBinomial {
			varComps = append(varComps, stats.CompareBinomial(r.VariantKey, ctrl.Users, ctrl.Conversions, r.Users, r.Conversions, alpha, decreaseIsGood))
		} else if isRatio {
			varComps = append(varComps, stats.CompareRatio(
				r.VariantKey,
				ctrl.Users, ctrl.Sum, ctrl.SumSquares, ctrl.DenomSum, ctrl.DenomSumSq, ctrl.CrossSum,
				r.Users, r.Sum, r.SumSquares, r.DenomSum, r.DenomSumSq, r.CrossSum,
				alpha, decreaseIsGood,
			))
		} else {
			varComps = append(varComps, stats.CompareContinuous(r.VariantKey, ctrl.Users, ctrl.Sum, ctrl.SumSquares, r.Users, r.Sum, r.SumSquares, alpha, decreaseIsGood))
		}
	}
	return ctrlComp, varComps
}
