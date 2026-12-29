package msg

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	db "PushMe/internal/models"
)

func TestParseChartDataAcceptsCloudJSONAndLegacyDSL(t *testing.T) {
	want := ChartData{
		Type:  "bar",
		Size:  30,
		List:  []float64{163, 42},
		Label: []string{"29", "30"},
	}
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "legacy DSL",
			raw:  "bar|30::163|29,42|30",
		},
		{
			name: "official service canonical JSON",
			// Exact field order and numeric representation captured from a
			// chart delivered through the official PushMe service.
			raw: `{"label":["29","30"],"list":[163.0,42.0],"size":30,"type":"bar"}`,
		},
		{
			name: "canonical JSON with surrounding whitespace",
			raw:  "\n {\"type\":\"bar\",\"size\":30,\"list\":[163,42],\"label\":[\"29\",\"30\"]} \n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseChartData(tc.raw)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("parseChartData() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestMergeChartDataKeepsLegitimateZeroValues(t *testing.T) {
	first := ChartData{
		Type:  "bar",
		Size:  10,
		List:  []float64{0, 0},
		Label: []string{"", ""},
	}
	second := ChartData{
		Type:  "bar",
		Size:  10,
		List:  []float64{5},
		Label: []string{"新增"},
	}
	want := ChartData{
		Type:  "bar",
		Size:  10,
		List:  []float64{0, 0, 5},
		Label: []string{"", "", "新增"},
	}
	if got := mergeChartData(first, second); !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeChartData() = %+v, want existing zero-valued points preserved: %+v", got, want)
	}
}

func TestAddCheckedNormalizesCloudChartsAndKeepsZeroUpdates(t *testing.T) {
	if err := db.InitDb(filepath.Join(t.TempDir(), "messages.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.Db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	title := "DSH Token 今日消耗"
	first := db.Msg{
		Title:   title + "[#DSH]",
		Type:    "chart",
		Date:    "2026-12-29 11:40:40",
		Content: `{"label":["29"],"list":[152.0],"size":30,"type":"bar"}`,
	}
	stored, err := AddChecked(&first)
	if err != nil {
		t.Fatal(err)
	}
	var got ChartData
	if err := json.Unmarshal([]byte(stored.Content), &got); err != nil {
		t.Fatal(err)
	}
	want := ChartData{Type: "bar", Size: 30, List: []float64{152}, Label: []string{"29"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("new cloud chart stored as %+v, want %+v", got, want)
	}

	// A later sample for the same day replaces that day's point.
	second := db.Msg{
		Title:   title,
		Type:    "chart",
		Date:    "2026-12-29 11:41:52",
		Content: `{"label":["29"],"list":[160.0],"size":30,"type":"bar"}`,
	}
	stored, err = AddChecked(&second)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(stored.Content), &got); err != nil {
		t.Fatal(err)
	}
	want.List = []float64{160}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("updated cloud chart stored as %+v, want %+v", got, want)
	}

	// A real update may legitimately report zero and must replace the old value.
	zero := db.Msg{
		Title:   title,
		Type:    "chart",
		Date:    "2026-12-29 11:42:00",
		Content: `{"label":["29"],"list":[0.0],"size":30,"type":"bar"}`,
	}
	stored, err = AddChecked(&zero)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(stored.Content), &got); err != nil {
		t.Fatal(err)
	}
	want.List = []float64{0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("legitimate zero update stored as %+v, want %+v", got, want)
	}
}
