package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

func TestEquipmentLifecyclePersistenceAndIsolation(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	update := func(raw string, want *string) store.EquipmentResult {
		t.Helper()
		var in EquipmentUpdateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		out, err := s.UpdateEquipment(ctx, in)
		if err != nil || !reflect.DeepEqual(out.Item.Description, want) {
			t.Fatalf("update %s: %+v %v", raw, out, err)
		}
		return out
	}
	description, extended := "5 litros", "5 litros; 1500 W"
	first := update(`{"idempotency_key":"add","action":"add","name":"  AIR   FRYER ","description":"5 litros"}`, &description)
	update(`{"idempotency_key":"preserve","action":"add","name":"air fryer"}`, &description)
	update(`{"idempotency_key":"extend","action":"add","name":"air fryer","description":"5 litros; 1500 W"}`, &extended)
	// Reopening must preserve details and operation results.
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	list, err := s.ListEquipment(ctx, EquipmentListInput{})
	if err != nil || len(list.Items) != 1 || !reflect.DeepEqual(list.Items[0].Description, &extended) || list.Storage != "local" || list.Items[0].Version != 3 || list.Items[0].UpdatedAt == "" {
		t.Fatalf("reopen: %+v %v", list, err)
	}
	update(`{"idempotency_key":"clear","action":"add","name":"air fryer","description":null}`, nil)
	update(`{"idempotency_key":"restore","action":"add","name":"air fryer","description":"5 litros"}`, &description)
	update(`{"idempotency_key":"empty","action":"add","name":"air fryer","description":" "}`, nil)
	update(`{"idempotency_key":"restore-again","action":"add","name":"air fryer","description":"5 litros"}`, &description)
	removed := update(`{"idempotency_key":"remove","action":"remove","name":"air fryer"}`, &description)
	if removed.Item.Available {
		t.Fatal("remove left item available")
	}
	replay := update(`{"idempotency_key":"add","action":"add","name":"air fryer","description":"5 litros"}`, &description)
	if !replay.Replayed || !reflect.DeepEqual(first.Item, replay.Item) {
		t.Fatalf("changed replay: %+v", replay)
	}
	list, err = s.ListEquipment(ctx, EquipmentListInput{})
	if err != nil || len(list.Items) != 0 {
		t.Fatalf("retry resurrected item: %+v %v", list, err)
	}
	update(`{"idempotency_key":"readd","action":"add","name":"air fryer"}`, nil)
	// An old remove retry must not hide a subsequently readded appliance.
	update(`{"idempotency_key":"remove","action":"remove","name":"air fryer"}`, &description)
	list, err = s.ListEquipment(ctx, EquipmentListInput{})
	if err != nil || len(list.Items) != 1 || list.Items[0].Description != nil {
		t.Fatalf("readd/retry: %+v %v", list, err)
	}
	update(`{"idempotency_key":"remove-new","action":"remove","name":"air fryer"}`, nil)
	update(`{"idempotency_key":"replacement","action":"add","name":"air fryer","description":"5 litros; 1500 W"}`, &extended)
	for _, raw := range []string{
		`{"idempotency_key":"add","action":"remove","name":"air fryer"}`,
		`{"idempotency_key":"add","action":"add","name":"air fryer","description":"6 litros"}`,
		`{"idempotency_key":"preserve","action":"add","name":"air fryer","description":null}`,
		`{"idempotency_key":"clear","action":"add","name":"air fryer"}`,
	} {
		var in EquipmentUpdateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateEquipment(ctx, in); !errors.Is(err, store.ErrKeyConflict) {
			t.Fatalf("expected key conflict for %s: %v", raw, err)
		}
	}
	// Food inventory uses separate records and a separate idempotency namespace.
	if _, err := s.UpdateInventory(ctx, InventoryUpdateInput{IdempotencyKey: "add", Action: "add", Name: "air fryer"}); err != nil {
		t.Fatal(err)
	}
	update(`{"idempotency_key":"final-remove","action":"remove","name":"air fryer"}`, &extended)
	food, err := s.ListInventory(ctx, InventoryListInput{})
	if err != nil || len(food.Items) != 1 {
		t.Fatalf("equipment altered food stock: %+v %v", food, err)
	}
}

func TestEquipmentIdentityPaginationAndConcurrentReplay(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	in := EquipmentUpdateInput{IdempotencyKey: "same", Action: "add", Name: "FOGÃO"}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			out, err := s.UpdateEquipment(ctx, in)
			if err != nil || out.Item.Version != 1 {
				t.Errorf("concurrent retry: %+v %v", out, err)
			}
		})
	}
	wg.Wait()
	for _, name := range []string{"fogao", "panela pequena", "panela grande", "airfryer", "fritadeira elétrica"} {
		if _, err := s.UpdateEquipment(ctx, EquipmentUpdateInput{IdempotencyKey: name, Action: "add", Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	offset := 0
	for {
		page, err := s.ListEquipment(ctx, EquipmentListInput{Limit: 2, Offset: offset})
		if err != nil || len(page.Items) > 2 {
			t.Fatalf("page: %+v %v", page, err)
		}
		for _, item := range page.Items {
			names = append(names, item.Name)
		}
		if page.NextOffset == nil {
			break
		}
		offset = *page.NextOffset
	}
	if !reflect.DeepEqual(names, []string{"airfryer", "FOGÃO", "fritadeira elétrica", "panela grande", "panela pequena"}) {
		t.Fatalf("identity/pagination: %v", names)
	}
}

func TestEquipmentValidation(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	for _, raw := range []string{
		`{"action":"add","name":"forno"}`,
		`{"idempotency_key":"x","action":"borrow","name":"forno"}`,
		`{"idempotency_key":"x","action":"add","name":" "}`,
		`{"idempotency_key":"x","action":"add","name":"forno\n"}`,
		`{"idempotency_key":"x","action":"add","name":"forno","description":"x\u0000"}`,
		`{"idempotency_key":"x","action":"remove","name":"forno","description":null}`,
		`{"idempotency_key":"x","action":"remove","name":"forno","description":"5 L"}`,
		`{"idempotency_key":"x","action":"add","name":"forno","description":123}`,
	} {
		var in EquipmentUpdateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			continue
		}
		if _, err := s.UpdateEquipment(ctx, in); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	longDescription := strings.Repeat("x", 4001)
	for _, in := range []EquipmentUpdateInput{
		{IdempotencyKey: strings.Repeat("x", 129), Action: "add", Name: "forno"},
		{IdempotencyKey: "x", Action: "add", Name: strings.Repeat("x", 501)},
		{IdempotencyKey: "x", Action: "add", Name: "forno", Description: &longDescription},
	} {
		if _, err := s.UpdateEquipment(ctx, in); err == nil {
			t.Fatal("accepted oversized input")
		}
	}
	for _, in := range []EquipmentListInput{{Limit: -1}, {Limit: 501}, {Offset: -1}, {Offset: 10000001}} {
		if _, err := s.ListEquipment(ctx, in); err == nil {
			t.Fatalf("accepted invalid page: %+v", in)
		}
	}
}
