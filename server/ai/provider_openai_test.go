package ai

import (
	"math"
	"testing"
)

// A model that rejects a custom temperature answers 400, so the value must be
// left out for every model not known to accept it.
func TestOpenAITemperatureParam(t *testing.T) {
	tests := []struct {
		model       string
		temperature float64
		wantSent    bool
	}{
		{DefaultOpenAIModel, DefaultTemperature, false},
		{"gpt-5.6-terra", DefaultTemperature, false},
		{"gpt-5.5", DefaultTemperature, false},
		{"gpt-5-mini", DefaultTemperature, false},
		{"o3", DefaultTemperature, false},
		{"some-future-model", DefaultTemperature, false},
		{"gpt-4o-mini", DefaultTemperature, true},
		{"GPT-5.4-nano", DefaultTemperature, true},
		{"gpt-5.4-nano", math.NaN(), false},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			p := &OpenAIProvider{model: tt.model, temperature: tt.temperature}
			got := p.temperatureParam()
			if got.Valid() != tt.wantSent {
				t.Errorf("temperature sent = %v, want %v", got.Valid(), tt.wantSent)
			}
			if tt.wantSent && got.Value != tt.temperature {
				t.Errorf("temperature = %v, want %v", got.Value, tt.temperature)
			}
		})
	}
}
