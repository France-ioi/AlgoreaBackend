//go:build !prod && !unit

package testhelpers

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"

	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
)

// AnEventShouldHaveBeenDispatched checks that an event of the given type was dispatched.
func (ctx *TestContext) AnEventShouldHaveBeenDispatched(eventType string) error {
	events := ctx.mockEventDispatcher.GetEvents()
	for _, e := range events {
		if e.Type == eventType {
			return nil
		}
	}
	return fmt.Errorf("expected event %q to be dispatched, but it was not. Dispatched events: %v", eventType, eventTypes(events))
}

// AnEventShouldHaveBeenDispatchedWith checks that an event of the given type was dispatched with the specified payload fields.
func (ctx *TestContext) AnEventShouldHaveBeenDispatchedWith(eventType string, jsonPayload *godog.DocString) error {
	events := ctx.mockEventDispatcher.GetEvents()

	data := ctx.preprocessString(jsonPayload.Content)

	expectedPayload := make(map[string]any)
	if err := json.Unmarshal([]byte(data), &expectedPayload); err != nil {
		return fmt.Errorf("failed to parse expected payload JSON: %w", err)
	}

	for _, e := range events {
		if e.Type == eventType {
			if matchesPayload(e.Payload, expectedPayload) {
				return nil
			}
		}
	}

	return fmt.Errorf("expected event %q with payload %v to be dispatched, but found: %v",
		eventType, expectedPayload, eventsOfType(events, eventType))
}

// NoEventShouldHaveBeenDispatched checks that no events were dispatched.
func (ctx *TestContext) NoEventShouldHaveBeenDispatched() error {
	events := ctx.mockEventDispatcher.GetEvents()
	if len(events) > 0 {
		return fmt.Errorf("expected no events to be dispatched, but found: %v", eventTypes(events))
	}
	return nil
}

// NoEventOfTypeShouldHaveBeenDispatched checks that no event of the given type was dispatched.
func (ctx *TestContext) NoEventOfTypeShouldHaveBeenDispatched(eventType string) error {
	events := ctx.mockEventDispatcher.GetEvents()
	for _, e := range events {
		if e.Type == eventType {
			return fmt.Errorf("expected event %q to NOT be dispatched, but it was", eventType)
		}
	}
	return nil
}

func eventTypes(events []event.Event) []string {
	types := make([]string, len(events))
	for i, e := range events {
		types[i] = e.Type
	}
	return types
}

func eventsOfType(events []event.Event, eventType string) []map[string]any {
	var result []map[string]any
	for _, e := range events {
		if e.Type == eventType {
			result = append(result, e.Payload)
		}
	}
	return result
}

func matchesPayload(actual, expected map[string]any) bool {
	for key, expectedValue := range expected {
		actualValue, ok := actual[key]
		if !ok {
			return false
		}
		if !valuesEqual(actualValue, expectedValue) {
			return false
		}
	}
	return true
}

func valuesEqual(actual, expected any) bool {
	// Handle numeric comparisons (int64 vs float64 etc.)
	actualNum, actualIsNum := toFloat64(actual)
	expectedNum, expectedIsNum := toFloat64(expected)
	if actualIsNum && expectedIsNum {
		return actualNum == expectedNum
	}
	// JSON-decoded arrays are []interface{}; Go payloads often use typed slices (e.g. []string).
	actualVal := reflect.ValueOf(actual)
	expectedVal := reflect.ValueOf(expected)
	if actualVal.Kind() == reflect.Slice && expectedVal.Kind() == reflect.Slice {
		if actualVal.Len() != expectedVal.Len() {
			return false
		}
		for i := range actualVal.Len() {
			if !valuesEqual(actualVal.Index(i).Interface(), expectedVal.Index(i).Interface()) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(actual, expected)
}

func toFloat64(value any) (float64, bool) {
	switch numValue := value.(type) {
	case int:
		return float64(numValue), true
	case int64:
		return float64(numValue), true
	case float64:
		return numValue, true
	case float32:
		return float64(numValue), true
	}
	return 0, false
}

// QueuedPropagationSourceShouldMatchDispatchedRequestID checks that queued async propagation
// rows recorded the request_id of the HTTP request that caused them.
func (ctx *TestContext) QueuedPropagationSourceShouldMatchDispatchedRequestID() error {
	var requestID string
	for _, dispatched := range ctx.mockEventDispatcher.GetEvents() {
		if dispatched.RequestID != "" {
			requestID = dispatched.RequestID
			break
		}
	}
	if requestID == "" {
		return errors.New("no dispatched event carried a request_id")
	}

	var queued int64
	if err := ctx.application.Database.Table("results_propagate").Count(&queued).Error(); err != nil {
		return err
	}
	if queued == 0 {
		return errors.New("no queued results_propagate row recorded a source_id")
	}

	var mismatched int64
	if err := ctx.application.Database.Table("results_propagate").
		Where("source_id IS NULL OR source_id <> ?", requestID).
		Count(&mismatched).Error(); err != nil {
		return err
	}
	if mismatched > 0 {
		return fmt.Errorf("%d queued results_propagate row(s) do not carry request_id %q", mismatched, requestID)
	}
	return nil
}
