package httpapi

import "testing"

func TestNormalizeCountry(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: " ng ", want: "NG"},
		{in: "US", want: "US"},
		{in: "", wantErr: true},
		{in: "N", wantErr: true},
		{in: "NGA", wantErr: true},
		{in: "N1", wantErr: true},
	}
	for _, tt := range tests {
		got, err := normalizeCountry(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Fatalf("normalizeCountry(%q) = %q, %v; want %q, err=%v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		name    string
		country string
		in      string
		want    string
		wantErr bool
	}{
		{name: "ng local", country: "NG", in: "08012345678", want: "+2348012345678"},
		{name: "ng formatted", country: "NG", in: "0801 234-5678", want: "+2348012345678"},
		{name: "ng international", country: "NG", in: "+2348012345678", want: "+2348012345678"},
		{name: "ng no plus", country: "NG", in: "2348012345678", want: "+2348012345678"},
		{name: "ng too short", country: "NG", in: "0801234", wantErr: true},
		{name: "ng wrong length", country: "NG", in: "0801234567", wantErr: true},
		{name: "international", country: "US", in: "+14155552671", want: "+14155552671"},
		{name: "international without plus", country: "US", in: "14155552671", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizePhone(tt.country, tt.in)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("normalizePhone(%q, %q) = %q, %v; want %q, err=%v", tt.country, tt.in, got, err, tt.want, tt.wantErr)
			}
		})
	}
}
