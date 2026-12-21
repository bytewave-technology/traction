package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func encodeVLQTest(v int) string {
	const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	vlq := v << 1
	if v < 0 {
		vlq = ((-v) << 1) | 1
	}
	var b strings.Builder
	for {
		d := vlq & 31
		vlq >>= 5
		if vlq > 0 {
			d |= 32
		}
		b.WriteByte(alpha[d])
		if vlq == 0 {
			break
		}
	}
	return b.String()
}

func TestPostHogExceptionSymbolicationAndSafeIdentify(t *testing.T) {
	ts, cookie, proj, _ := setupFullTestServer(t)
	projID := proj["id"].(string)
	pubKey := proj["public_write_key"].(string)

	// Upload a source map via authenticated project endpoint (session cookie).
	seg := encodeVLQTest(9) + encodeVLQTest(0) + encodeVLQTest(20) + encodeVLQTest(4) + encodeVLQTest(0)
	smJSON, _ := json.Marshal(map[string]any{
		"version":  3,
		"sources":  []string{"src/pay.ts"},
		"names":    []string{"chargeCard"},
		"mappings": seg,
	})
	resp := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/sourcemaps", cookie, map[string]any{
		"release":  "2.0.0",
		"filename": "pay.min.js.map",
		"content":  string(smJSON),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload source map failed: %d", resp.StatusCode)
	}

	// Send PostHog-compatible $exception event.
	batchBody, _ := json.Marshal(map[string]any{
		"api_key": pubKey,
		"batch": []map[string]any{
			{
				"event":       "$exception",
				"distinct_id": "u_exc",
				"timestamp":   time.Now().UTC().Format(time.RFC3339),
				"properties": map[string]any{
					"$lib":                "web",
					"$release":            "2.0.0",
					"$current_url":        "https://app.example.com/pay",
					"$exception_type":     "TypeError",
					"$exception_message":  "Cannot read charge",
					"$exception_stack_trace_raw": "TypeError: Cannot read charge\n    at x (https://app.example.com/pay.min.js:1:10)",
				},
			},
		},
	})
	rCap, err := http.Post(ts.URL+"/batch/", "application/json", bytes.NewReader(batchBody))
	if err != nil || (rCap.StatusCode != http.StatusOK && rCap.StatusCode != http.StatusAccepted) {
		t.Fatalf("posthog batch $exception failed: err=%v status=%v", err, rCap.StatusCode)
	}
	rCap.Body.Close()

	// Verify issue created & frame symbolicated.
	rErr := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/errors?status=open&search=charge", cookie, nil)
	var errList struct {
		Issues []store.ErrorIssue `json:"issues"`
	}
	_ = json.NewDecoder(rErr.Body).Decode(&errList)
	rErr.Body.Close()
	if len(errList.Issues) != 1 {
		t.Fatalf("expected 1 error issue from $exception, got %d", len(errList.Issues))
	}
	rDet := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/errors/"+errList.Issues[0].ID, cookie, nil)
	var errDet struct {
		Events []store.ErrorEvent `json:"events"`
	}
	_ = json.NewDecoder(rDet.Body).Decode(&errDet)
	rDet.Body.Close()
	if len(errDet.Events) != 1 || len(errDet.Events[0].Frames) != 1 {
		t.Fatalf("expected 1 symbolicated frame, got %+v", errDet.Events)
	}
	fr := errDet.Events[0].Frames[0]
	if fr.Filename != "src/pay.ts" || fr.Function != "chargeCard" || fr.Line != 21 || fr.Col != 5 {
		t.Fatalf("expected src/pay.ts chargeCard 21:5, got %+v", fr)
	}

	// Verify cookieless $identify does NOT merge two users sharing the same NAT IP/UA.
	postNative := func(events []map[string]any) {
		b, _ := json.Marshal(map[string]any{"api_key": pubKey, "events": events})
		req, _ := http.NewRequest("POST", ts.URL+"/ingest/batch", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "SharedOfficeBrowser/1.0")
		req.Header.Set("X-Forwarded-For", "198.51.100.42")
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode >= 300 {
			t.Fatalf("native ingest failed: err=%v status=%v", err, res.StatusCode)
		}
		res.Body.Close()
	}

	postNative([]map[string]any{{"event": "$identify", "distinct_id": "alice@nat.io", "properties": map[string]any{"user": "alice"}}})
	postNative([]map[string]any{{"event": "$identify", "distinct_id": "bob@nat.io", "properties": map[string]any{"user": "bob"}}})
	time.Sleep(150 * time.Millisecond)

	rPersons := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/persons", cookie, nil)
	var pOut struct {
		Persons []store.Person `json:"persons"`
	}
	_ = json.NewDecoder(rPersons.Body).Decode(&pOut)
	rPersons.Body.Close()

	var alicePersonID, bobPersonID string
	for _, p := range pOut.Persons {
		for _, did := range p.DistinctIDs {
			if did == "alice@nat.io" {
				alicePersonID = p.ID
			}
			if did == "bob@nat.io" {
				bobPersonID = p.ID
			}
		}
	}
	if alicePersonID == "" || bobPersonID == "" || alicePersonID == bobPersonID {
		t.Fatalf("expected alice and bob to stay separate persons behind shared NAT, got alice=%q bob=%q", alicePersonID, bobPersonID)
	}
}

func TestExperimentNamespaceBundleFunnelAndRatio(t *testing.T) {
	ts, cookie, proj, _ := setupFullTestServer(t)
	projID := proj["id"].(string)
	secKey := proj["secret_api_key"].(string)
	pubKey := proj["public_write_key"].(string)

	// Get default prod env.
	rEnv := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/environments", cookie, nil)
	var envOut struct {
		Environments []store.Environment `json:"environments"`
	}
	_ = json.NewDecoder(rEnv.Body).Decode(&envOut)
	rEnv.Body.Close()
	envID := envOut.Environments[0].ID

	// Create namespace + flag + funnel metric + ratio metric.
	rNs := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/namespaces", cookie, map[string]any{"key": "checkout", "name": "Checkout"})
	var nsOut struct {
		Namespace store.Namespace `json:"namespace"`
	}
	_ = json.NewDecoder(rNs.Body).Decode(&nsOut)
	rNs.Body.Close()

	rFlag := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/flags", cookie, map[string]any{
		"key":  "exp-btn",
		"name": "Exp Btn",
		"type": "string",
		"variants": []map[string]any{
			{"key": "control", "value": "a"},
			{"key": "treatment", "value": "b"},
		},
		"config": map[string]any{
			"environment_id":      envID,
			"enabled":             true,
			"default_variant_key": "control",
			"off_variant_key":     "control",
			"default_weights":     map[string]int{"control": 5000, "treatment": 5000},
			"rollout_bps":         10000,
		},
	})
	var flOut struct {
		Flag store.FeatureFlag `json:"flag"`
	}
	_ = json.NewDecoder(rFlag.Body).Decode(&flOut)
	rFlag.Body.Close()

	rFM := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/metrics", cookie, map[string]any{
		"name":         "Checkout Funnel",
		"type":         "funnel",
		"event_name":   "checkout_done",
		"funnel_steps": []string{"cart_view", "checkout_done"},
		"window_hours": 24,
	})
	var fmOut struct {
		Metric store.Metric `json:"metric"`
	}
	_ = json.NewDecoder(rFM.Body).Decode(&fmOut)
	rFM.Body.Close()

	rRM := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/metrics", cookie, map[string]any{
		"name":              "Orders per Visit",
		"type":              "ratio",
		"event_name":        "order_placed",
		"denominator_event": "visit",
		"window_hours":      24,
	})
	var rmOut struct {
		Metric store.Metric `json:"metric"`
	}
	_ = json.NewDecoder(rRM.Body).Decode(&rmOut)
	rRM.Body.Close()

	// Create & start experiment in namespace [0, 5000).
	rExp := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/experiments", cookie, map[string]any{
		"environment_id":      envID,
		"flag_id":             flOut.Flag.ID,
		"name":                "Checkout Exp",
		"namespace_id":        nsOut.Namespace.ID,
		"namespace_start_bps": 0,
		"namespace_end_bps":   5000,
		"variants": []map[string]any{
			{"key": "control", "name": "Control", "is_control": true, "weight_bps": 5000},
			{"key": "treatment", "name": "Treatment", "is_control": false, "weight_bps": 5000},
		},
		"metrics": []map[string]any{
			{"metric_id": fmOut.Metric.ID, "role": "primary"},
			{"metric_id": rmOut.Metric.ID, "role": "secondary"},
		},
	})
	var expOut struct {
		Experiment store.Experiment `json:"experiment"`
	}
	_ = json.NewDecoder(rExp.Body).Decode(&expOut)
	rExp.Body.Close()

	rStart := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/experiments/"+expOut.Experiment.ID+"/start", cookie, nil)
	rStart.Body.Close()
	if rStart.StatusCode != http.StatusOK {
		t.Fatalf("start experiment failed: %d", rStart.StatusCode)
	}

	// Definitions bundle must now expose namespace_key and namespace_range.
	reqDef, _ := http.NewRequest("GET", ts.URL+"/ingest/flags/definitions", nil)
	reqDef.Header.Set("X-Traction-Key", secKey)
	rDef, _ := http.DefaultClient.Do(reqDef)
	var defOut store.FlagDefinitionsBundle
	_ = json.NewDecoder(rDef.Body).Decode(&defOut)
	etagRunning := rDef.Header.Get("ETag")
	rDef.Body.Close()
	foundRange := false
	for _, f := range defOut.Flags {
		if f.Key == "exp-btn" && f.NamespaceKey == "checkout" && f.NamespaceRange != nil && *f.NamespaceRange == [2]int{0, 5000} {
			foundRange = true
		}
	}
	if !foundRange {
		t.Fatalf("expected exp-btn to carry namespace_key=checkout and namespace_range=[0,5000] in definitions bundle")
	}

	// Ingest events strictly AFTER experiment start and BEFORE query time:
	// u1 does checkout_done BEFORE cart_view (should NOT convert funnel); u2 does cart_view -> checkout_done (SHOULD convert).
	time.Sleep(15 * time.Millisecond)
	base := time.Now().UTC()
	ingest := func(evName, uid string, tsVal time.Time, props map[string]any) {
		if props == nil {
			props = map[string]any{}
		}
		b, _ := json.Marshal(map[string]any{
			"api_key": pubKey,
			"events": []map[string]any{
				{"event": evName, "distinct_id": uid, "timestamp": tsVal.Format(time.RFC3339Nano), "properties": props},
			},
		})
		res, _ := http.Post(ts.URL+"/ingest/batch", "application/json", bytes.NewReader(b))
		res.Body.Close()
	}
	ingest("$feature_flag_called", "u1", base, map[string]any{"$feature_flag": "exp-btn", "$feature_flag_response": "control"})
	ingest("checkout_done", "u1", base.Add(2*time.Millisecond), nil)
	ingest("cart_view", "u1", base.Add(4*time.Millisecond), nil)
	ingest("visit", "u1", base.Add(6*time.Millisecond), nil)

	ingest("$feature_flag_called", "u2", base, map[string]any{"$feature_flag": "exp-btn", "$feature_flag_response": "treatment"})
	ingest("cart_view", "u2", base.Add(2*time.Millisecond), nil)
	ingest("checkout_done", "u2", base.Add(4*time.Millisecond), nil)
	ingest("visit", "u2", base.Add(6*time.Millisecond), nil)
	ingest("order_placed", "u2", base.Add(8*time.Millisecond), nil)
	time.Sleep(150 * time.Millisecond)

	rRes := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/experiments/"+expOut.Experiment.ID+"/results", cookie, nil)
	var resOut struct {
		Metrics []struct {
			Metric  store.Metric `json:"metric"`
			Control struct {
				Conversions int64   `json:"conversions"`
				RateOrMean  float64 `json:"rate_or_mean"`
			} `json:"control"`
			Variants []struct {
				VariantKey  string  `json:"variant_key"`
				Conversions int64   `json:"conversions"`
				RateOrMean  float64 `json:"rate_or_mean"`
			} `json:"variants"`
		} `json:"metrics"`
	}
	_ = json.NewDecoder(rRes.Body).Decode(&resOut)
	rRes.Body.Close()

	if len(resOut.Metrics) != 2 {
		t.Fatalf("expected 2 metric results, got %d", len(resOut.Metrics))
	}
	for _, mr := range resOut.Metrics {
		if mr.Metric.Type == "funnel" {
			if mr.Control.Conversions != 0 || mr.Variants[0].Conversions != 1 {
				t.Fatalf("expected sequential funnel control=0 treatment=1, got ctrl=%d trt=%d", mr.Control.Conversions, mr.Variants[0].Conversions)
			}
		}
		if mr.Metric.Type == "ratio" {
			if mr.Control.RateOrMean != 0 || mr.Variants[0].RateOrMean != 1 {
				t.Fatalf("expected ratio control=0 treatment=1, got ctrl=%f trt=%f", mr.Control.RateOrMean, mr.Variants[0].RateOrMean)
			}
		}
	}

	// Concluding must drop namespace_range and change the ETag.
	rCon := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/experiments/"+expOut.Experiment.ID+"/conclude", cookie, map[string]any{"winner_variant": "treatment"})
	rCon.Body.Close()
	reqDef2, _ := http.NewRequest("GET", ts.URL+"/ingest/flags/definitions", nil)
	reqDef2.Header.Set("X-Traction-Key", secKey)
	rDef2, _ := http.DefaultClient.Do(reqDef2)
	var defOut2 store.FlagDefinitionsBundle
	_ = json.NewDecoder(rDef2.Body).Decode(&defOut2)
	etagConcluded := rDef2.Header.Get("ETag")
	rDef2.Body.Close()
	if etagConcluded == etagRunning {
		t.Fatalf("expected ETag to change after concluding experiment, both=%q", etagRunning)
	}
	for _, f := range defOut2.Flags {
		if f.Key == "exp-btn" && f.NamespaceRange != nil {
			t.Fatalf("expected namespace_range cleared after conclude, got %+v", f.NamespaceRange)
		}
	}
}
