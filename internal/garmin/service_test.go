package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	gc "github.com/barnes-c/go-garminconnect/garminconnect"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testService(t *testing.T, h http.HandlerFunc) *Service {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	b := &liveBackend{Client: gc.NewClient("", gc.WithBaseURL(srv.URL), gc.WithHTTPClient(srv.Client()), gc.WithToken("test"), gc.WithDisplayName("testuser")), http: srv.Client(), baseURL: srv.URL}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	return &Service{DataDir: t.TempDir(), TokenFile: filepath.Join(t.TempDir(), "tokens.json"), Location: loc, Open: func(context.Context, string) (Backend, error) { return b, nil }}
}
func execute(s *Service, name, args string) (any, error) {
	return s.Execute(context.Background(), name, json.RawMessage(args))
}

func TestDailyPaginationPartialAndRateLimit(t *testing.T) {
	calls := 0
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/wellness-service/wellness/dailySleepData/testuser" {
			t.Errorf("path %s", r.URL.Path)
		}
		switch r.URL.Query().Get("date") {
		case "2026-11-02":
			w.WriteHeader(404)
			_, _ = fmt.Fprint(w, "PRIVATE DATA")
		case "2026-11-03":
			w.WriteHeader(429)
		default:
			_, _ = fmt.Fprint(w, `{"newGarminField":123}`)
		}
	})
	out, err := execute(s, "get_sleep", `{"start_date":"2026-11-01","end_date":"2026-11-07","page_days":2}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	for _, wanted := range []string{`"partial":true`, `"next_start_date":"2026-11-03"`, `"newGarminField":123`, `"status":404`} {
		if !strings.Contains(string(raw), wanted) {
			t.Fatalf("missing %s: %s", wanted, raw)
		}
	}
	if strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("leaked upstream body")
	}
	_, err = execute(s, "get_sleep", `{"start_date":"2026-11-03","end_date":"2026-11-30"}`)
	if SafeError(err).Code != "rate_limited" || calls != 3 {
		t.Fatalf("rate limit: %v, calls %d", err, calls)
	}
}
func TestActivityPaginationAndNativeIDs(t *testing.T) {
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("start") != "3" || q.Get("limit") != "3" || q.Get("activityType") != "strength_training" || q.Get("sortOrder") != "asc" {
			t.Errorf("query %v", q)
		}
		_, _ = fmt.Fprint(w, `[{"activityId":9007199254740993},{"activityId":2},{"activityId":3}]`)
	})
	out, err := execute(s, "list_activities", `{"start_date":"2026-11-01","end_date":"2026-11-30","offset":3,"limit":2,"activity_type":"strength_training"}`)
	raw, _ := json.Marshal(out)
	if err != nil || !strings.Contains(string(raw), `9007199254740993`) || !strings.Contains(string(raw), `"next_offset":5`) {
		t.Fatalf("%s %v", raw, err)
	}
}

const workout = `{"idempotency_key":"workout-1","workout":{"workoutName":"Teste","sportType":{"sportTypeKey":"strength_training"},"workoutSegments":[{"workoutSteps":[{"stepOrder":1}]}]},"scheduled_date":"2026-11-30"}`

func TestWorkoutReplayAndResumeAfterRejectedSchedule(t *testing.T) {
	uploads, schedules := 0, 0
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workout-service/workout":
			uploads++
			_, _ = fmt.Fprint(w, `{"workoutId":123}`)
		case "/workout-service/schedule/123":
			schedules++
			if schedules == 1 {
				w.WriteHeader(429)
				_, _ = fmt.Fprint(w, "PRIVATE")
			} else {
				_, _ = fmt.Fprint(w, `{"workoutScheduleId":456}`)
			}
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	_, err := execute(s, "create_workout", workout)
	if SafeError(err).Code != "mutation_incomplete" {
		t.Fatalf("%v", err)
	}
	out, err := execute(s, "create_workout", workout)
	if err != nil || !out.(map[string]any)["scheduled"].(bool) {
		t.Fatalf("%v %v", out, err)
	}
	restarted := *s
	out, err = execute(&restarted, "create_workout", workout)
	if err != nil || out.(map[string]any)["replayed"] != true || uploads != 1 || schedules != 2 {
		t.Fatalf("%v %v uploads=%d schedules=%d", out, err, uploads, schedules)
	}
	// Key order is not part of a workout's identity, including nested objects.
	reordered := strings.Replace(workout, `"workoutName":"Teste","sportType":{"sportTypeKey":"strength_training"}`, `"sportType":{"sportTypeKey":"strength_training"},"workoutName":"Teste"`, 1)
	if _, err = execute(s, "create_workout", reordered); err != nil {
		t.Fatalf("key ordering changed fingerprint: %v", err)
	}
	_, err = execute(s, "create_workout", strings.Replace(workout, "2026-11-30", "2026-12-01", 1))
	if SafeError(err).Code != "idempotency_conflict" {
		t.Fatal(err)
	}
}

func TestUncertainWriteIsNotRepeated(t *testing.T) {
	for _, stage := range []string{"upload", "schedule"} {
		t.Run(stage, func(t *testing.T) {
			calls := 0
			s := testService(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if stage == "schedule" && r.URL.Path == "/workout-service/workout" {
					_, _ = fmt.Fprint(w, `{"workoutId":123}`)
					return
				}
				w.WriteHeader(500)
				_, _ = fmt.Fprint(w, "SECRET")
			})
			_, err := execute(s, "create_workout", workout)
			if SafeError(err).Code != "mutation_incomplete" {
				t.Fatal(err)
			}
			_, err = execute(s, "create_workout", workout)
			if SafeError(err).Code != "outcome_unknown" || calls != map[string]int{"upload": 1, "schedule": 2}[stage] {
				t.Fatalf("calls=%d %v", calls, err)
			}
		})
	}
}
func TestWeightTimezoneAndFitConfirmation(t *testing.T) {
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/weight-service/user-weight" {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			if body["dateTimestamp"] != "2026-11-30T22:00:00.000" || body["unitKey"] != "kg" {
				t.Errorf("body %v", body)
			}
			_, _ = fmt.Fprint(w, `{}`)
			return
		}
		if r.URL.Path != "/upload-service/upload" {
			t.Errorf("path %s", r.URL.Path)
		}
		reader, e := r.MultipartReader()
		if e != nil {
			t.Fatal(e)
		}
		part, e := reader.NextPart()
		if e != nil {
			t.Fatal(e)
		}
		data, _ := io.ReadAll(part)
		if part.FileName() != "body_composition.fit" || len(data) < 14 || string(data[8:12]) != ".FIT" {
			t.Errorf("invalid FIT")
		}
		// An accepted upload is not proof of a completed import.
		_, _ = fmt.Fprint(w, `{"detailedImportResult":{"successes":[],"failures":[]}}`)
	})
	out, err := execute(s, "record_body_measurement", `{"idempotency_key":"weight","occurred_at":"2026-12-01T01:00:00Z","weight_kg":76.3}`)
	if err != nil || out.(map[string]any)["date"] != "2026-11-30" {
		t.Fatalf("%v %v", out, err)
	}
	_, err = execute(s, "record_body_measurement", `{"idempotency_key":"composition","occurred_at":"2026-12-01T01:00:00Z","weight_kg":76.3,"body_fat_percent":18}`)
	if SafeError(err).Code != "mutation_incomplete" {
		t.Fatal(err)
	}
	_, err = execute(s, "record_body_measurement", `{"idempotency_key":"composition","occurred_at":"2026-12-01T01:00:00Z","weight_kg":76.3,"body_fat_percent":18}`)
	if SafeError(err).Code != "outcome_unknown" {
		t.Fatal(err)
	}
}
func TestExercisePaginationAndValidationWithoutLogin(t *testing.T) {
	s := &Service{}
	one, err := execute(s, "search_exercises", `{"query":"squat","limit":1}`)
	if err != nil {
		t.Fatal(err)
	}
	two, err := execute(s, "search_exercises", `{"query":"squat","limit":1,"offset":1}`)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(one.(map[string]any)["data"])
	b, _ := json.Marshal(two.(map[string]any)["data"])
	if string(a) == string(b) {
		t.Fatal("pagination repeated first exercise")
	}
	for _, arg := range []string{`{"start_date":"2026-02-30","end_date":"2026-03-01"}`, `{"start_date":"2026-12-02","end_date":"2026-12-01"}`} {
		_, err = execute(s, "get_sleep", arg)
		var own *Error
		if !errors.As(err, &own) || own.Code != "invalid_arguments" {
			t.Fatalf("%v", err)
		}
	}
}
