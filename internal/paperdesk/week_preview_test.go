package paperdesk

import "testing"

func TestWeekPreviewSchedule(t *testing.T) {
	r := RotationModel{PageIDs: []string{"a", "b", "c"}, IntervalMinutes: 60, FullRefreshOnly: true, Enabled: true}
	req := WeekPreviewRequest{Rotation: r, StartDate: "2026-12-07", Zone: "UTC", AnchorPage: "a", Minutes: []int{0, 59, 60}}
	plan, e := BuildWeekPlan(req, OfficeProfile{})
	if e != nil || len(plan.Days) != 7 || len(plan.Days[0].Slots) != 3 {
		t.Fatal(plan, e)
	}
	for _, day := range plan.Days {
		if day.Slots[0].PageID != "a" || day.Slots[1].PageID != "a" || day.Slots[2].PageID != "b" {
			t.Fatal(day)
		}
	}
	req.Rotation.Adaptive = &AdaptiveSchedule{Zone: "UTC", Fallback: "c", Rules: []SceneRule{{PageID: "b", Mode: "time", Days: 127, Start: 0, End: 120}}}
	plan, e = BuildWeekPlan(req, OfficeProfile{})
	if e != nil || plan.Days[0].Slots[0].Reason != "holding page for cadence" || plan.Days[0].Slots[1].PageID != "a" || plan.Days[0].Slots[2].PageID != "b" {
		t.Fatal(plan, e)
	}
	req.Rotation.Adaptive.Zone = "office"
	plan, e = BuildWeekPlan(req, OfficeProfile{})
	if e != nil || !plan.ZoneFallback || plan.Zone != "UTC" || plan.Days[0].Slots[2].PageID != "c" {
		t.Fatal(plan, e)
	}
	req.Rotation.Adaptive = nil
	req.Zone = "America/New_York"
	req.StartDate = "2026-03-08"
	req.Minutes = []int{90, 150}
	plan, e = BuildWeekPlan(req, OfficeProfile{})
	if e != nil || plan.Days[0].Slots[1].PageID != "" || plan.Days[0].Slots[0].PageID == "" {
		t.Fatal(plan, e)
	}
	req.StartDate = "2026-11-01"
	plan, e = BuildWeekPlan(req, OfficeProfile{})
	if e != nil || !plan.Days[0].Slots[0].Repeated || plan.Days[0].Slots[0].PageID != "b" || plan.Days[0].Slots[1].Repeated {
		t.Fatal(plan, e)
	}
	for _, change := range []func(*WeekPreviewRequest){
		func(r *WeekPreviewRequest) { r.Minutes = []int{2, 2} }, func(r *WeekPreviewRequest) { r.Zone = "Local" }, func(r *WeekPreviewRequest) { r.AnchorPage = "missing" }, func(r *WeekPreviewRequest) { r.Rotation.IntervalMinutes = 1 }, func(r *WeekPreviewRequest) { r.StartDate = "2100-12-31" },
	} {
		bad := req
		change(&bad)
		if _, e := BuildWeekPlan(bad, OfficeProfile{}); e == nil {
			t.Fatal("accepted invalid request", bad)
		}
	}
}
