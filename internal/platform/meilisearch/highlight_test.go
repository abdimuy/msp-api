package meilisearch_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
)

const (
	pre  = "\ue000"
	post = "\ue001"
	crop = "…"
)

func TestHighlightConstants(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []rune{0xE000}, []rune(platformmeili.HighlightPreTag))
	assert.Equal(t, []rune{0xE001}, []rune(platformmeili.HighlightPostTag))
	assert.Equal(t, []rune{0x2026}, []rune(platformmeili.DefaultCropMarker))
}

func TestParseHighlighted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		in       string
		want     []platformmeili.Segment
		wantCrop bool
	}{
		{
			name: "match in the middle",
			in:   "JOSÉ LUIS " + pre + "GARCÍA" + post + " RAMOS",
			want: []platformmeili.Segment{
				{Text: "JOSÉ LUIS ", Match: false},
				{Text: "GARCÍA", Match: true},
				{Text: " RAMOS", Match: false},
			},
		},
		{
			name: "marker at start and end, no empty segments",
			in:   pre + "GARCÍA" + post + " x " + pre + "RAMOS" + post,
			want: []platformmeili.Segment{
				{Text: "GARCÍA", Match: true},
				{Text: " x ", Match: false},
				{Text: "RAMOS", Match: true},
			},
		},
		{
			name:     "crop marker at both ends",
			in:       crop + "Comedor 6 sillas" + crop,
			want:     []platformmeili.Segment{{Text: crop + "Comedor 6 sillas" + crop, Match: false}},
			wantCrop: true,
		},
		{
			name: "unclosed marker keeps text, no panic",
			in:   "a " + pre + "b",
			want: []platformmeili.Segment{{Text: "a b", Match: false}},
		},
		{
			name: "stray close marker keeps text, no panic",
			in:   "a" + post + "b",
			want: []platformmeili.Segment{{Text: "ab", Match: false}},
		},
		{
			name: "html and quotes are literal",
			in:   `a <b>x</b> & "y"`,
			want: []platformmeili.Segment{{Text: `a <b>x</b> & "y"`, Match: false}},
		},
		{
			name: "empty input",
			in:   "",
			want: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, cropped := platformmeili.ParseHighlighted(tc.in, crop)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantCrop, cropped)
		})
	}
}

func TestStripHighlightTags(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "abc", platformmeili.StripHighlightTags("a"+pre+"b"+post+"c"))
	assert.Equal(t, "plain text", platformmeili.StripHighlightTags("plain text"))
}

func TestClassifyApprox(t *testing.T) {
	t.Parallel()
	seg := func(words ...string) []platformmeili.Segment {
		out := make([]platformmeili.Segment, 0, len(words)*2)
		for i, w := range words {
			if i > 0 {
				out = append(out, platformmeili.Segment{Text: " ", Match: false})
			}
			out = append(out, platformmeili.Segment{Text: w, Match: true})
		}
		return out
	}
	tests := []struct {
		query      string
		marked     []string
		wantApprox bool
		wantFirst  platformmeili.ApproxMatch
	}{
		{"gar", []string{"GARCÍA"}, false, platformmeili.ApproxMatch{}},
		{"garcia", []string{"GARCÍA"}, false, platformmeili.ApproxMatch{}},
		{"GARCIA", []string{"García"}, false, platformmeili.ApproxMatch{}},
		{"garcia", []string{"Gracia"}, true, platformmeili.ApproxMatch{Typed: "garcia", Found: "Gracia"}},
		{"comedor", []string{"Comedor"}, false, platformmeili.ApproxMatch{}},
		{"comdor", []string{"Comedor"}, true, platformmeili.ApproxMatch{Typed: "comdor", Found: "Comedor"}},
		{"jose luis", []string{"JOSÉ", "LUIS"}, false, platformmeili.ApproxMatch{}},
		{"jose lis", []string{"JOSÉ", "LUIS"}, true, platformmeili.ApproxMatch{Typed: "lis", Found: "LUIS"}},
		{"238123", []string{"2381234567"}, false, platformmeili.ApproxMatch{}},
		{"  garcia  ", []string{"Gracia"}, true, platformmeili.ApproxMatch{Typed: "garcia", Found: "Gracia"}},
	}
	for _, tc := range tests {
		t.Run(tc.query+"/"+tc.marked[0], func(t *testing.T) {
			t.Parallel()
			approx, first := platformmeili.ClassifyApprox(tc.query, seg(tc.marked...))
			assert.Equal(t, tc.wantApprox, approx)
			assert.Equal(t, tc.wantFirst, first)
		})
	}
}

func captureSearchBody(t *testing.T, params platformmeili.SearchParams) map[string]any {
	t.Helper()
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err == nil {
			err = json.Unmarshal(raw, &body)
		}
		assert.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":[],"estimatedTotalHits":0}`))
	}))
	t.Cleanup(srv.Close)

	c, err := platformmeili.NewRealClient(platformmeili.NewTestConfig(srv.URL))
	require.NoError(t, err)
	defer c.Close()
	_, err = c.Search(t.Context(), "x", params)
	require.NoError(t, err)
	require.NotNil(t, body)
	return body
}

func TestSearchParams_PasaHighlightYCropAlSDK(t *testing.T) {
	t.Parallel()
	body := captureSearchBody(t, platformmeili.SearchParams{
		Query:                 "garcia",
		AttributesToHighlight: []string{"nombre_cliente"},
		AttributesToCrop:      []string{"productos"},
		HighlightPreTag:       platformmeili.HighlightPreTag,
		HighlightPostTag:      platformmeili.HighlightPostTag,
		CropMarker:            platformmeili.DefaultCropMarker,
		CropLength:            8,
	})
	assert.Equal(t, "\ue000", body["highlightPreTag"])
	assert.Equal(t, "\ue001", body["highlightPostTag"])
	assert.Equal(t, []any{"nombre_cliente"}, body["attributesToHighlight"])
	assert.Equal(t, []any{"productos"}, body["attributesToCrop"])
	assert.InDelta(t, 8, body["cropLength"], 0)
	assert.Equal(t, "…", body["cropMarker"])
}

func TestSearchParams_CeroValorNoAgregaCamposNuevos(t *testing.T) {
	t.Parallel()
	body := captureSearchBody(t, platformmeili.SearchParams{Query: "garcia", Limit: 5})
	for _, k := range []string{"attributesToHighlight", "attributesToCrop", "highlightPreTag", "highlightPostTag", "cropMarker", "cropLength"} {
		assert.NotContains(t, body, k)
	}
}
