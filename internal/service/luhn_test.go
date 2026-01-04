package service

import "testing"

func TestIsValidLuhn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"empty", "", false},
		{"non_digits", "1234abcd", false},
		{"spaces", "123 456", false},
		{"valid_1", "79927398713", true}, // классический пример
		{"valid_2", "12345678903", true}, // часто используют в заданиях
		{"invalid_1", "79927398714", false},
		{"invalid_2", "12345678901", false},
		{"single_digit", "0", true}, // формально по Луну проходит
		{"leading_zeros_valid", "0000", true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsValidLuhn(tt.input); got != tt.expect {
				t.Fatalf("IsValidLuhn(%q) = %v, want %v", tt.input, got, tt.expect)
			}
		})
	}
}
