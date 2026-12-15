package domain

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"
)

func TestMicronutrientScalingAndPartialSums(t *testing.T) {
	a := Nutrients{Protein: Number(0), Carbs: Number(0), Fiber: Number(0), Calcium: Number(200), B12: Number(.8), VitaminC: Number(0), Potassium: Number(300), Iron: Number(2), SaturatedFat: Number(4), UnsaturatedFat: Number(0)}
	b := a.Scale(.5)
	if *b.Calcium != 100 || *b.B12 != .4 || *b.VitaminC != 0 || *b.Potassium != 150 || *b.Iron != 1 || *b.SaturatedFat != 2 || *b.UnsaturatedFat != 0 {
		t.Fatalf("scaled micronutrients: %+v", b)
	}
	// All unknown stays null; a known zero stays zero but is partial when mixed
	// with an unknown contribution. Earlier partial sums must remain partial.
	unknown := Nutrients{}
	if got := unknown.Scale(2); got.Calcium != nil || got.B12 != nil || got.VitaminC != nil || got.Potassium != nil || got.Iron != nil || got.SaturatedFat != nil || got.UnsaturatedFat != nil {
		t.Fatalf("scaled unknowns became zero: %+v", got)
	}
	for _, sum := range []Nutrients{a.Add(unknown), unknown.Add(a), a.Add(unknown).Add(b), a.Add(unknown).Scale(2)} {
		for _, name := range []string{"calcium_mg", "vitamin_b12_ug", "vitamin_c_mg", "potassium_mg", "iron_mg", "saturated_fat_g", "unsaturated_fat_g"} {
			if !slices.Contains(sum.Partial, name) {
				t.Fatalf("missing partial %s: %+v", name, sum)
			}
		}
		if sum.VitaminC == nil || *sum.VitaminC != 0 || sum.UnsaturatedFat == nil || *sum.UnsaturatedFat != 0 {
			t.Fatalf("known zero lost: %+v", sum)
		}
	}
	if got := unknown.Add(unknown); got.Calcium != nil || got.B12 != nil || got.VitaminC != nil || got.Potassium != nil || got.Iron != nil || got.SaturatedFat != nil || got.UnsaturatedFat != nil {
		t.Fatalf("unknown aggregate became zero: %+v", got)
	}
	if got := ZeroNutrients().MarkPartial(); len(got.Partial) != 0 || !reflect.DeepEqual(a.Add(ZeroNutrients()), a.MarkPartial()) {
		t.Fatalf("empty aggregate or identity changed: %+v", got)
	}
}

func TestMicronutrientsRejectInvalidValues(t *testing.T) {
	for _, value := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, n := range []Nutrients{
			{Calcium: Number(value)}, {B12: Number(value)}, {VitaminC: Number(value)},
			{Potassium: Number(value)}, {Iron: Number(value)},
			{SaturatedFat: Number(value)}, {UnsaturatedFat: Number(value)},
		} {
			if n.Valid() {
				t.Fatalf("invalid micronutrient accepted: %+v", n)
			}
		}
	}
}

func TestCivilDateBoundariesAcrossDST(t *testing.T) {
	for _, tt := range []struct{ zone, date, start, end string }{
		{"America/Sao_Paulo", "2018-11-04", "2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z"},
		{"America/Sao_Paulo", "2026-11-29", "2026-11-29T03:00:00Z", "2026-11-30T03:00:00Z"},
		{"America/New_York", "2026-03-08", "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},
	} {
		loc, err := time.LoadLocation(tt.zone)
		if err != nil {
			t.Fatal(err)
		}
		a, b, err := (Range{StartDate: tt.date, EndDate: tt.date}).Bounds(loc)
		if err != nil {
			t.Fatal(err)
		}
		if time.UnixMilli(a).UTC().Format(time.RFC3339) != tt.start || time.UnixMilli(b).UTC().Format(time.RFC3339) != tt.end {
			t.Fatalf("%s %s: %s to %s", tt.zone, tt.date, time.UnixMilli(a), time.UnixMilli(b))
		}
	}
}
