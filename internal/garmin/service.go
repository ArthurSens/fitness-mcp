package garmin

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/garmin/fitenc"
)

//go:embed assets/exercises.json
var exerciseJSON []byte

type Service struct {
	DataDir, TokenFile string
	// Sessions optionally replaces plaintext token files. Calls hold the per-service lock.
	Sessions     SessionStore
	SessionError func(error)
	// Timeout optionally bounds one complete call, including lock acquisition.
	Timeout  time.Duration
	Location *time.Location
	Open     func(context.Context, string) (Backend, error)
}

type Input struct {
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date"`
	PageDays      int             `json:"page_days"`
	Offset        int             `json:"offset"`
	Limit         int             `json:"limit"`
	ActivityType  string          `json:"activity_type"`
	ActivityID    string          `json:"activity_id"`
	Section       string          `json:"section"`
	WorkoutID     string          `json:"workout_id"`
	ScheduleID    string          `json:"schedule_id"`
	WeightID      string          `json:"weight_id"`
	Date          string          `json:"date"`
	Query         string          `json:"query"`
	Key           string          `json:"idempotency_key"`
	Workout       json.RawMessage `json:"workout"`
	ScheduledDate string          `json:"scheduled_date"`
	OccurredAt    string          `json:"occurred_at"`
	WeightKG      float64         `json:"weight_kg"`
	Fat           *float64        `json:"body_fat_percent"`
	Water         *float64        `json:"body_water_percent"`
	Muscle        *float64        `json:"muscle_mass_kg"`
	Bone          *float64        `json:"bone_mass_kg"`
	Visceral      *float64        `json:"visceral_fat_rating"`
	BMI           *float64        `json:"bmi"`
}

func civil(s string) (time.Time, error) {
	d, e := time.Parse(time.DateOnly, s)
	if e != nil || d.Year() < 1970 || d.Year() > 2200 {
		return d, invalid("data")
	}
	return d, nil
}
func id(s string) (int64, error) {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n <= 0 {
		return 0, invalid("identificador")
	}
	return n, nil
}
func (s *Service) validate(name string, in *Input) error {
	if in.StartDate != "" || in.EndDate != "" {
		a, e := civil(in.StartDate)
		if e != nil {
			return e
		}
		b, e := civil(in.EndDate)
		if e != nil || b.Before(a) {
			return invalid("intervalo")
		}
	}
	if in.PageDays == 0 {
		in.PageDays = 7
	}
	if in.PageDays < 1 || in.PageDays > 31 {
		return invalid("page_days")
	}
	for _, v := range []string{in.Date, in.ScheduledDate} {
		if v != "" {
			if _, e := civil(v); e != nil {
				return e
			}
		}
	}
	for _, v := range []string{in.ActivityID, in.WorkoutID, in.ScheduleID, in.WeightID} {
		if v != "" {
			if _, e := id(v); e != nil {
				return e
			}
		}
	}
	if name == "record_body_measurement" {
		t, e := time.Parse(time.RFC3339Nano, in.OccurredAt)
		if e != nil || t.Year() < 1970 || t.Year() > 2200 {
			return invalid("occurred_at")
		}
		if in.hasComposition() {
			epoch := time.Date(1989, 12, 31, 0, 0, 0, 0, time.UTC)
			if t.Before(epoch) || t.After(epoch.Add(time.Duration(4294967294)*time.Second)) {
				return invalid("occurred_at (intervalo FIT)")
			}
			// FIT uint16 reserves 65535 for invalid; reject values instead of wrapping.
			if in.WeightKG*100 >= 65534.5 {
				return invalid("weight_kg (limite FIT)")
			}
			for _, v := range []*float64{in.Muscle, in.Bone} {
				if v != nil && *v*100 >= 65534.5 {
					return invalid("massa corporal (limite FIT)")
				}
			}
			if in.Visceral != nil && *in.Visceral >= 254.5 {
				return invalid("visceral_fat_rating (limite FIT)")
			}
		}
	}
	if name == "create_workout" {
		var w map[string]json.RawMessage
		if json.Unmarshal(in.Workout, &w) != nil {
			return invalid("workout")
		}
		var label string
		if json.Unmarshal(w["workoutName"], &label) != nil || strings.TrimSpace(label) == "" {
			return invalid("workoutName")
		}
		var sport map[string]any
		if json.Unmarshal(w["sportType"], &sport) != nil || sport == nil {
			return invalid("sportType")
		}
		for _, key := range []string{"workoutId", "ownerId", "author"} {
			if _, ok := w[key]; ok {
				return invalid(key)
			}
		}
		var segments []struct {
			Steps []map[string]any `json:"workoutSteps"`
		}
		if json.Unmarshal(w["workoutSegments"], &segments) != nil || len(segments) == 0 {
			return invalid("workoutSegments")
		}
		for _, seg := range segments {
			if len(seg.Steps) == 0 {
				return invalid("workoutSteps")
			}
		}
	}
	return nil
}

func (s *Service) Execute(ctx context.Context, name string, args json.RawMessage) (result any, resultErr error) {
	if s.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.Timeout)
		defer cancel()
	}
	var in Input
	if json.Unmarshal(args, &in) != nil {
		return nil, invalid("argumentos")
	}
	if err := s.validate(name, &in); err != nil {
		return nil, err
	}
	if name == "search_exercises" {
		var all []map[string]string
		if err := json.Unmarshal(exerciseJSON, &all); err != nil {
			return nil, err
		}
		matches := []map[string]string{}
		q := strings.ToLower(in.Query)
		for _, e := range all {
			if strings.Contains(strings.ToLower(e["category"]+" "+e["exercise"]), q) {
				matches = append(matches, e)
			}
		}
		if in.Limit == 0 {
			in.Limit = 30
		}
		if in.Offset >= len(matches) {
			matches = matches[:0]
		} else {
			matches = matches[in.Offset:]
		}
		return page(matches, in.Offset, in.Limit), nil
	}
	unlock, err := Lock(ctx, s.DataDir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if s.SessionError != nil {
		defer func() {
			if resultErr != nil {
				s.SessionError(resultErr)
			}
		}()
	}
	open := s.Open
	if open == nil {
		open = OpenBackend
		if s.Sessions != nil {
			open = func(ctx context.Context, _ string) (Backend, error) { return openStoredBackend(ctx, s.Sessions) }
		}
	}
	b, err := open(ctx, s.TokenFile)
	if err != nil {
		return nil, err
	}
	if live, ok := b.(*liveBackend); ok && live.sessions != nil {
		defer func() {
			if err := live.persist(); err != nil {
				result = nil
				resultErr = err
			}
		}()
	}
	switch name {
	case "get_sleep", "get_daily_activity", "get_recovery":
		return s.daily(ctx, b, name, in)
	case "get_body_measurements", "list_scheduled_workouts":
		start, end, next := window(in)
		path := "/weight-service/weight/dateRange"
		if name == "list_scheduled_workouts" {
			path = "/workout-service/schedule/workoutScheduleByPeriod"
		}
		raw, e := b.Read(ctx, path, url.Values{"startDate": {start}, "endDate": {end}})
		return map[string]any{"data": raw, "next_start_date": next, "end_date": in.EndDate, "timezone": s.Location.String()}, e
	case "list_activities", "list_workouts":
		if in.Limit == 0 {
			in.Limit = 50
		}
		q := url.Values{"start": {strconv.Itoa(in.Offset)}, "limit": {strconv.Itoa(in.Limit + 1)}}
		path := "/workout-service/workouts"
		if name == "list_activities" {
			path = "/activitylist-service/activities/search/activities"
			q.Set("startDate", in.StartDate)
			q.Set("endDate", in.EndDate)
			q.Set("sortOrder", "asc")
			if in.ActivityType != "" {
				q.Set("activityType", in.ActivityType)
			}
		}
		raw, e := b.Read(ctx, path, q)
		if e != nil {
			return nil, e
		}
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return nil, failure("unexpected_response", "Garmin não retornou uma lista.")
		}
		return page(items, in.Offset, in.Limit), nil
	case "get_activity":
		section := in.Section
		if section == "" {
			section = "summary"
		}
		paths := map[string]string{"summary": "/activity-service/activity/", "details": "/activity-service/activity/%s/details", "splits": "/activity-service/activity/%s/splits", "exercise_sets": "/activity-service/activity/%s/exerciseSets"}
		path := paths[section]
		if section == "summary" {
			path += in.ActivityID
		} else {
			path = fmt.Sprintf(path, in.ActivityID)
		}
		var query url.Values
		if section == "details" {
			query = url.Values{"maxChartSize": {"2000"}, "maxPolylineSize": {"4000"}}
		}
		raw, e := b.Read(ctx, path, query)
		return map[string]any{"data": raw}, e
	case "get_workout":
		raw, e := b.Read(ctx, "/workout-service/workout/"+in.WorkoutID, nil)
		return map[string]any{"data": raw}, e
	case "get_workout_types":
		raw, e := b.Read(ctx, "/workout-service/workout/types", nil)
		return map[string]any{"data": raw}, e
	default:
		return s.mutate(ctx, b, name, in)
	}
}

func page[T any](items []T, offset, limit int) map[string]any {
	// Remote callers pass one upstream page; the exercise catalog is local.
	var next any
	if len(items) > limit {
		next = offset + limit
		items = items[:limit]
	}
	if items == nil {
		items = []T{}
	}
	return map[string]any{"data": items, "next_offset": next}
}
func window(in Input) (string, string, any) {
	a, _ := civil(in.StartDate)
	end, _ := civil(in.EndDate)
	last := a.AddDate(0, 0, in.PageDays-1)
	if last.After(end) {
		last = end
	}
	var next any
	if last.Before(end) {
		next = last.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	return in.StartDate, last.Format(time.DateOnly), next
}
func (s *Service) daily(ctx context.Context, b Backend, name string, in Input) (any, error) {
	start, last, next := window(in)
	first, _ := civil(start)
	end, _ := civil(last)
	records := []any{}
	partial := false
	for d := first; !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		type request struct {
			key, path string
			q         url.Values
		}
		var requests []request
		switch name {
		case "get_sleep":
			requests = []request{{"sleep", "/wellness-service/wellness/dailySleepData/@user", url.Values{"date": {date}, "nonSleepBufferMinutes": {"60"}}}}
		case "get_daily_activity":
			requests = []request{{"activity", "/usersummary-service/usersummary/daily/@user", url.Values{"calendarDate": {date}}}}
		case "get_recovery":
			requests = []request{
				{"training_readiness", "/metrics-service/metrics/trainingreadiness/" + date, nil},
				{"training_status", "/metrics-service/metrics/trainingstatus/aggregated/" + date, nil},
				{"training_load_balance", "/metrics-service/metrics/trainingloadbalance/latest/" + date, nil},
				{"hrv", "/hrv-service/hrv/" + date, nil},
				{"body_battery", "/wellness-service/wellness/bodyBattery/reports/daily", url.Values{"startDate": {date}, "endDate": {date}}},
			}
		}
		values := map[string]json.RawMessage{}
		errs := map[string]*Error{}
		for _, r := range requests {
			raw, e := b.Read(ctx, r.path, r.q)
			if e != nil {
				safe := SafeError(e)
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if safe.Code == "needs_login" || safe.Code == "rate_limited" {
					return nil, safe
				}
				errs[r.key] = safe
				partial = true
			} else {
				values[r.key] = raw
			}
		}
		records = append(records, map[string]any{"date": date, "data": values, "errors": errs})
	}
	return map[string]any{"data": records, "partial": partial, "timezone": s.Location.String(), "next_start_date": next, "end_date": in.EndDate}, nil
}

func (s *Service) mutate(ctx context.Context, b Backend, name string, in Input) (any, error) {
	dir := s.DataDir
	if s.Sessions != nil {
		live, ok := b.(*liveBackend)
		if !ok || live.DisplayName() == "" {
			return nil, failure("needs_login", "Reconecte o Garmin na página da sua conta.")
		}
		dir = filepath.Join(dir, "operations", fmt.Sprintf("%x", sha256.Sum256([]byte(live.DisplayName()))))
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	j, err := openJournal(ctx, dir, in.Key, name, in)
	if err != nil {
		return nil, err
	}
	defer func() { _ = j.db.Close() }()
	if raw, ok := j.state["result"]; ok {
		var result map[string]any
		if json.Unmarshal(raw, &result) != nil {
			return nil, failure("journal_invalid", "Registro de operação inválido.")
		}
		result["replayed"] = true
		return result, nil
	}
	var result map[string]any
	switch name {
	case "create_workout":
		uploaded, e := j.step("upload", func() (any, error) {
			w, e := b.CreateWorkout(ctx, in.Workout)
			if e != nil {
				return nil, e
			}
			var number json.Number
			if json.Unmarshal(w["workoutId"], &number) != nil {
				return nil, failure("unexpected_response", "Criação sem workoutId.")
			}
			v, e := id(number.String())
			if e != nil {
				return nil, e
			}
			return map[string]string{"workoutId": strconv.FormatInt(v, 10)}, nil
		})
		err = e
		if err != nil {
			break
		}
		var saved map[string]string
		if json.Unmarshal(uploaded, &saved) != nil {
			return nil, failure("journal_invalid", "Registro de operação inválido.")
		}
		result = map[string]any{"created": true, "workout_id": saved["workoutId"], "scheduled": false}
		if in.ScheduledDate != "" {
			raw, e := j.step("schedule", func() (any, error) {
				n, _ := id(saved["workoutId"])
				d, _ := civil(in.ScheduledDate)
				scheduled, e := b.ScheduleWorkout(ctx, n, d)
				if e != nil {
					return nil, e
				}
				if scheduled == nil || scheduled.WorkoutScheduleID <= 0 {
					return nil, failure("unexpected_response", "Agendamento sem identificador.")
				}
				return scheduled, nil
			})
			err = e
			if err == nil {
				result["scheduled"] = true
				result["scheduled_date"] = in.ScheduledDate
				result["schedule"] = raw
			}
		}
	case "delete_workout", "delete_scheduled_workout", "delete_body_measurement":
		raw, e := j.step("delete", func() (any, error) {
			ids := map[string]any{"deleted": true}
			var e error
			switch name {
			case "delete_workout":
				n, _ := id(in.WorkoutID)
				e = b.DeleteWorkout(ctx, n)
				ids["workout_id"] = in.WorkoutID
			case "delete_scheduled_workout":
				n, _ := id(in.ScheduleID)
				e = b.UnscheduleWorkout(ctx, n)
				ids["schedule_id"] = in.ScheduleID
			case "delete_body_measurement":
				n, _ := id(in.WeightID)
				d, _ := civil(in.Date)
				e = b.DeleteWeighIn(ctx, d, n)
				ids["weight_id"] = in.WeightID
				ids["date"] = in.Date
			}
			return ids, e
		})
		err = e
		if err == nil {
			err = json.Unmarshal(raw, &result)
		}
	case "record_body_measurement":
		raw, e := j.step("record", func() (any, error) {
			t, _ := time.Parse(time.RFC3339Nano, in.OccurredAt)
			t = t.In(s.Location)
			var data any
			composition := in.hasComposition()
			if composition {
				fit := fitenc.EncodeWeight(fitenc.Weight{Time: t, WeightKG: in.WeightKG, PercentFat: in.Fat, PercentHydration: in.Water, MuscleMass: in.Muscle, BoneMass: in.Bone, VisceralFatRating: in.Visceral, BMI: in.BMI})
				report, e := b.UploadActivity(ctx, fit, "body_composition.fit")
				if e != nil {
					return nil, e
				}
				if report == nil || len(report.DetailedImportResult.Successes) == 0 || len(report.DetailedImportResult.Failures) > 0 {
					return nil, failure("import_not_confirmed", "Importação FIT enviada, mas aplicação não confirmada. Consulte as medidas antes de repetir.")
				}
				data = report
			} else {
				if e := b.AddWeighIn(ctx, in.WeightKG, "kg", t); e != nil {
					return nil, e
				}
			}
			return map[string]any{"recorded": true, "date": t.Format(time.DateOnly), "data": data}, nil
		})
		err = e
		if err == nil {
			err = json.Unmarshal(raw, &result)
		}
	default:
		return nil, invalid("ferramenta")
	}
	if err != nil {
		safe := SafeError(err)
		if safe.Code == "outcome_unknown" {
			return nil, safe
		}
		return nil, &Error{Code: "mutation_incomplete", Message: "Escrita incompleta ou resultado incerto. Consulte o estado remoto; reutilize a mesma chave.", Details: map[string]any{"cause": safe, "stage": j.state["pending"], "upload": j.state["upload"]}}
	}
	j.state["result"], err = json.Marshal(result)
	if err != nil {
		return nil, err
	}
	if err = j.save(); err != nil {
		return nil, err
	}
	result["replayed"] = false
	return result, nil
}

func (in Input) hasComposition() bool {
	return in.Fat != nil || in.Water != nil || in.Muscle != nil || in.Bone != nil || in.Visceral != nil || in.BMI != nil
}
