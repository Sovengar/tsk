package tui

import (
	"strings"
	"testing"

	"tsk/internal/model"
)

// These functions were extracted from the Dashboard render, which repeated the
// same count over m.tasks five times with its own project filter inside. Since
// they are pure, they are tested without a model, without a database and without rendering anything.

func dashTasks(fixture ...model.Task) []model.Task { return fixture }

var dashFixture = dashTasks(
	model.Task{ID: 1, ProjectName: "api", Assignee: "@john", Status: "todo"},
	model.Task{ID: 2, ProjectName: "api", Assignee: "@john", Status: "doing"},
	model.Task{ID: 3, ProjectName: "api", Assignee: "@margo", Status: "done"},
	model.Task{ID: 4, ProjectName: "web", Assignee: "@john", Status: "todo"},
	model.Task{ID: 5, ProjectName: "web", Assignee: "@ann", Status: "cancelled"},
	model.Task{ID: 6, ProjectName: "web", Assignee: "@ann", Status: "reviewing"},
)

// dashProjectTasks counts the active ones of a project; "" counts the whole thing.
func TestDashProjectTasks(t *testing.T) {
	tests := []struct {
		name    string
		project string
		want    int
	}{
		{"api has 2 active of 3", "api", 2},
		{"web has 2 active of 3", "web", 2},
		{"no project counts all the active ones", "", 4},
		{"nonexistent project", "nope", 0},
		{"no tasks", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks := dashFixture
			if tt.name == "no tasks" {
				tasks = nil
			}
			if got := dashProjectTasks(tasks, tt.project); got != tt.want {
				t.Errorf("dashProjectTasks(%q) = %d, want %d", tt.project, got, tt.want)
			}
		})
	}
}

// It only counts the active ones: done and cancelled stay out even if they
// belong to the project. That is what sets this count apart from the status one.
func TestDashProjectTasksOnlyActive(t *testing.T) {
	all := dashProjectTasks(dashFixture, "")
	_, done, cancelled, _ := dashStatusCounts(dashFixture, "")
	if all+done+cancelled != len(dashFixture) {
		t.Errorf("active(%d) + done(%d) + cancelled(%d) = %d, want %d tasks",
			all, done, cancelled, all+done+cancelled, len(dashFixture))
	}
}

// dashStatusCounts: done and cancelled apart, everything else active.
func TestDashStatusCounts(t *testing.T) {
	tests := []struct {
		name                             string
		project                          string
		wantActive, wantDone, wantCancel int
	}{
		{"the whole set", "", 4, 1, 1},
		{"only api", "api", 2, 1, 0},
		{"only web", "web", 2, 0, 1},
		{"nonexistent project", "nope", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			active, done, cancelled, byStatus := dashStatusCounts(dashFixture, tt.project)
			if active != tt.wantActive || done != tt.wantDone || cancelled != tt.wantCancel {
				t.Errorf("dashStatusCounts(%q) = (%d,%d,%d), want (%d,%d,%d)",
					tt.project, active, done, cancelled, tt.wantActive, tt.wantDone, tt.wantCancel)
			}
			// The byStatus map carries ALL statuses, not only active ones:
			// they are the Overview bars, one per workflow status.
			sum := 0
			for _, n := range byStatus {
				sum += n
			}
			var want int
			switch tt.project {
			case "api", "web":
				want = 3
			case "nope":
				want = 0
			default:
				want = 6
			}
			if sum != want {
				t.Errorf("byStatus sums %d, want %d (%v)", sum, want, byStatus)
			}
		})
	}
}

// The byStatus map includes the done and cancelled statuses, not only the
// active ones: the Overview bars are painted for the whole workflow.
func TestDashStatusCountsMapIncludesDoneAndCancelled(t *testing.T) {
	_, _, _, byStatus := dashStatusCounts(dashFixture, "")
	for _, want := range []string{"todo", "doing", "done", "cancelled", "reviewing"} {
		if _, ok := byStatus[want]; !ok {
			t.Errorf("byStatus does not have %q: %v", want, byStatus)
		}
	}
	if byStatus["done"] != 1 || byStatus["cancelled"] != 1 {
		t.Errorf("done/cancelled wrongly counted: %v", byStatus)
	}
}

// An unknown status counts as active: it is neither in done nor in cancelled.
func TestDashStatusCountsUnknownStatusIsActive(t *testing.T) {
	tasks := dashTasks(model.Task{ProjectName: "api", Status: "backlog"})
	active, done, cancelled, byStatus := dashStatusCounts(tasks, "")
	if active != 1 || done != 0 || cancelled != 0 {
		t.Errorf("a status of the workflow itself must count as active, it gave (%d,%d,%d)", active, done, cancelled)
	}
	if byStatus["backlog"] != 1 {
		t.Errorf("byStatus[backlog] = %d, want 1", byStatus["backlog"])
	}
}

// dashAssigneeCounts: total and active subcount per person.
func TestDashAssigneeCounts(t *testing.T) {
	total, active := dashAssigneeCounts(dashFixture, "")
	if total["@john"] != 3 {
		t.Errorf("total[@john] = %d, want 3", total["@john"])
	}
	// The three of @john are active; the only done one in the fixture is @margo's.
	if active["@john"] != 3 {
		t.Errorf("active[@john] = %d, want 3 (none of theirs is closed)", active["@john"])
	}
	if total["@margo"] != 1 || active["@margo"] != 0 {
		t.Errorf("@margo = %d total / %d active, want 1/0", total["@margo"], active["@margo"])
	}
	if total["@ann"] != 2 || active["@ann"] != 1 {
		t.Errorf("@ann = %d total / %d active, want 2/1 (one is cancelled)", total["@ann"], active["@ann"])
	}
}

// The project filter trims both counts at once, not only the total.
func TestDashAssigneeCountsFilterByProject(t *testing.T) {
	total, active := dashAssigneeCounts(dashFixture, "api")
	if total["@john"] != 2 || active["@john"] != 2 {
		t.Errorf("in api @john = %d/%d, want 2/2", total["@john"], active["@john"])
	}
	if _, ok := total["@ann"]; ok {
		t.Errorf("@ann has no tasks in api, but appears: %v", total)
	}
}

// No person can have more active ones than totals.
func TestDashAssigneeCountsActiveNeverExceedsTotal(t *testing.T) {
	total, active := dashAssigneeCounts(dashFixture, "")
	for person, n := range active {
		if n > total[person] {
			t.Errorf("%s: %d active over %d total", person, n, total[person])
		}
	}
}

// dashRowsAvailable: what is left after the used ones and the header. The floor is 0.
func TestDashRowsAvailable(t *testing.T) {
	tests := []struct {
		name                       string
		colLines, used, headerRows int
		want                       int
	}{
		{"with plenty of room", 20, 5, 3, 12},
		{"exact", 10, 5, 3, 2},
		{"exactly one row fits", 9, 5, 3, 1},
		{"no rows", 8, 5, 3, 0},
		{"overshooting gives 0", 3, 5, 3, 0},
		{"heavily overshooting gives 0", 0, 50, 3, 0},
		// With negative heights the subtraction gives a positive number: the
		// floor protects against the real case (the column ran out of space),
		// not against impossible entries.
		{"subtractions that give a positive", -5, -8, -2, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dashRowsAvailable(tt.colLines, tt.used, tt.headerRows)
			if got != tt.want {
				t.Errorf("dashRowsAvailable(%d, %d, %d) = %d, want %d",
					tt.colLines, tt.used, tt.headerRows, got, tt.want)
			}
			if got < 0 {
				t.Errorf("it can never be negative, it gave %d", got)
			}
		})
	}
}

// A budget of 0 means "nothing else fits", and that is why the floor is 0
// and not 1: with 1 the block would grow one line beyond the calculated height.
func TestDashRowsAvailableZeroMeansNothing(t *testing.T) {
	if got := dashRowsAvailable(8, 5, 3); got != 0 {
		t.Fatalf("budget 0 expected, it gave %d", got)
	}
	if got := dashRowsAvailable(9, 5, 3); got != 1 {
		t.Fatalf("budget 1 expected, it gave %d", got)
	}
}

// dashColumnWidthsFor: the left column takes what it asks for and the right
// one keeps the rest, with a floor on each so that neither disappears.
func TestDashColumnWidthsFor(t *testing.T) {
	tests := []struct {
		name                string
		innerW, leftNeeded  int
		wantLeft, wantRight int
	}{
		{"a narrow left keeps the floor", 80, 5, dashMinLeftWidth, 80 - dashMinLeftWidth - 1},
		{"a wide left takes the right's minimum away", 80, 200, 80 - dashMinRightWidth - 1, dashMinRightWidth},
		{"the usual case splits by what it needs", 80, 28, 28, 51},
		{"a terminal that cannot hold both floors", 40, 28, 19, dashMinRightWidth},
		{"narrow", 10, 28, 1, 8},
		{"zero", 0, 0, 1, 1},
		{"negative", -10, 5, 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			left, right := dashColumnWidthsFor(tt.innerW, tt.leftNeeded)
			if left != tt.wantLeft || right != tt.wantRight {
				t.Errorf("dashColumnWidthsFor(%d, %d) = (%d,%d), want (%d,%d)",
					tt.innerW, tt.leftNeeded, left, right, tt.wantLeft, tt.wantRight)
			}
			if left < 1 || right < 1 {
				t.Errorf("a column was left without room: (%d,%d)", left, right)
			}
		})
	}
}

// The two columns and the gap always fit in the inner width when there is room
// for the floor of the left one. Without this the box would wrap and grow a row.
func TestDashColumnWidthsFit(t *testing.T) {
	for innerW := 42; innerW <= 200; innerW++ {
		for _, needed := range []int{0, 10, 28, 1000} {
			left, right := dashColumnWidthsFor(innerW, needed)
			if left+right+1 > innerW {
				t.Fatalf("innerW=%d needed=%d: %d+%d+1 > %d", innerW, needed, left, right, innerW)
			}
		}
	}
}

// widestLine measures the longest line in display columns, colors included:
// the left column's width comes out of this number.
func TestWidestLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want int
	}{
		{"empty", "", 0},
		{"one line", "abc", 3},
		{"the longest is the second", "a\nabcd\nab", 4},
		{"colors do not count", styleColumnHeader.Render("Overview"), 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := widestLine(tt.in); got != tt.want {
				t.Errorf("widestLine(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

// dashActiveTasks: the closed ones out, the order kept and the project filter applied.
func TestDashActiveTasks(t *testing.T) {
	got := dashActiveTasks(dashFixture, "")
	if len(got) != 4 {
		t.Fatalf("4 active tasks expected, got %d: %v", len(got), got)
	}
	for _, task := range got {
		if !task.IsActive() {
			t.Errorf("a closed task came out: %+v", task)
		}
	}
	if got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("the order changed: %v", got)
	}

	if only := dashActiveTasks(dashFixture, "api"); len(only) != 2 {
		t.Errorf("api has 2 active tasks, got %d", len(only))
	}
	if none := dashActiveTasks(nil, ""); len(none) != 0 {
		t.Errorf("no tasks must give an empty slice, got %v", none)
	}
}

// The non-title columns are measured over the drawn rows: an assignee longer
// than the cap is cut, and the project column only exists when the panel shows
// every project.
func TestDashRowColumns(t *testing.T) {
	tasks := []model.Task{
		{Assignee: "Me", ProjectName: "api"},
		{Assignee: "@a-very-long-assignee-name", ProjectName: "a-long-project-name"},
	}
	assigneeW, projectW := dashRowColumns(tasks, true)
	if assigneeW != dashAssigneeMaxCols {
		t.Errorf("the assignee column = %d, want the cap %d", assigneeW, dashAssigneeMaxCols)
	}
	if projectW != dashProjectMaxCols {
		t.Errorf("the project column = %d, want the cap %d", projectW, dashProjectMaxCols)
	}

	assigneeW, projectW = dashRowColumns(tasks[:1], false)
	if assigneeW != 2 || projectW != 0 {
		t.Errorf("without the project column it gave (%d,%d), want (2,0)", assigneeW, projectW)
	}

	if w, p := dashRowColumns(nil, true); w != 0 || p != 0 {
		t.Errorf("no rows must give (0,0), it gave (%d,%d)", w, p)
	}
}

// The title gets what the other columns leave, and never less than its floor.
func TestDashActiveTitleWidth(t *testing.T) {
	tests := []struct {
		name                      string
		colW, assigneeW, projectW int
		want                      int
	}{
		{"a wide column gives room to the title", 60, 2, 0, 60 - dashActiveFixedCols - 2},
		{"the project column takes its own space and its separator", 60, 2, 5, 60 - dashActiveFixedCols - 2 - 6},
		{"a narrow column keeps the floor", 10, 2, 0, dashActiveMinTitle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dashActiveTitleWidth(tt.colW, tt.assigneeW, tt.projectW)
			if got != tt.want {
				t.Errorf("dashActiveTitleWidth(%d,%d,%d) = %d, want %d",
					tt.colW, tt.assigneeW, tt.projectW, got, tt.want)
			}
		})
	}
}

// A row of the Active panel is not padded to the edge of the column: the
// assignee goes right after the title, and the project column only appears
// when it is asked for.
func TestDashActiveRow(t *testing.T) {
	task := model.Task{ID: 7, Title: "a title much longer than the room", Assignee: "Me", ProjectName: "api"}

	withProject := dashActiveRow(task, 10, 2, 5)
	if !strings.HasPrefix(withProject, "     7  ") {
		t.Errorf("the row does not start with the id: %q", withProject)
	}
	if !strings.Contains(withProject, "api ") {
		t.Errorf("the project column was asked for and did not come out: %q", withProject)
	}
	if !strings.Contains(withProject, "a title ..") {
		t.Errorf("the title was not truncated to 10: %q", withProject)
	}
	if !strings.HasSuffix(withProject, " Me") {
		t.Errorf("the assignee does not follow the title: %q", withProject)
	}

	without := dashActiveRow(task, 10, 2, 0)
	if strings.Contains(without, "api") {
		t.Errorf("the project column came out without being asked for: %q", without)
	}
	if strings.HasSuffix(without, " ") {
		t.Errorf("the row is padded on the right: %q", without)
	}
}

// The title column is as wide as its longest title, never more than what the
// panel can give it.
func TestDashTitleWidth(t *testing.T) {
	tasks := []model.Task{{Title: "abc"}, {Title: "abcdef"}}

	if got := dashTitleWidth(tasks, 80, 2, 0); got != 6 {
		t.Errorf("the title column = %d, want the longest title (6)", got)
	}
	narrow := []model.Task{{Title: "a title wider than the panel can give it"}}
	if got := dashTitleWidth(narrow, dashActiveFixedCols+2+dashActiveMinTitle, 2, 0); got != dashActiveMinTitle {
		t.Errorf("the title column = %d, want the floor %d", got, dashActiveMinTitle)
	}
	if got := dashTitleWidth(nil, 80, 2, 0); got != 0 {
		t.Errorf("no rows must give 0, it gave %d", got)
	}
}

// The bar is scaled to the largest count and never wider than the room: one
// dot per task blew the column up as soon as a status had many.
func TestDashBarWidth(t *testing.T) {
	tests := []struct {
		name                 string
		count, largest, room int
		want                 int
	}{
		{"the largest fills the room", 95, 95, 20, 20},
		{"half the largest takes half", 50, 100, 20, 10},
		{"a small count still shows one dot", 1, 95, 20, 1},
		{"a count of zero paints nothing", 0, 95, 20, 0},
		{"no tasks at all", 0, 0, 20, 0},
		{"no room", 5, 5, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dashBarWidth(tt.count, tt.largest, tt.room); got != tt.want {
				t.Errorf("dashBarWidth(%d, %d, %d) = %d, want %d",
					tt.count, tt.largest, tt.room, got, tt.want)
			}
		})
	}
}

// A status with many tasks does not widen the left column: the bar is capped
// and the Active panel keeps its width.
func TestDashBarDoesNotWidenTheColumn(t *testing.T) {
	m := newTestModel(t)
	for range 60 {
		mustCreateTask(t, m.database, "api", "task", "", "@john", 1, model.DoneStatus)
	}
	reloadTasks(t, m)
	m.filterStatus = ""
	m.dashProjectIdx = 0

	out := dashRender(t, m)
	for _, line := range strings.Split(out, "\n") {
		if n := strings.Count(line, "░"); n > dashBarRoom {
			t.Errorf("a bar of %d dots came out, the room is %d: %q", n, dashBarRoom, line)
		}
	}
}

// dashSelectionSize adds the "All" entry to the active view, and only there.
func TestDashSelectionSize(t *testing.T) {
	tests := []struct {
		name     string
		projects int
		archived bool
		want     int
	}{
		{"the active view has the All entry", 3, false, 4},
		{"the archived view does not", 3, true, 3},
		{"no projects still has the All entry", 0, false, 1},
		{"no archived projects", 0, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dashSelectionSize(tt.projects, tt.archived); got != tt.want {
				t.Errorf("dashSelectionSize(%d, %v) = %d, want %d", tt.projects, tt.archived, got, tt.want)
			}
		})
	}
}

// The "All" entry is the position right after the last project.
func TestDashAllSelected(t *testing.T) {
	tests := []struct {
		name     string
		idx      int
		projects int
		archived bool
		want     bool
	}{
		{"on it", 2, 2, false, true},
		{"on the last project", 1, 2, false, false},
		{"on the first", 0, 2, false, false},
		{"the archived view never has it", 2, 2, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dashAllSelected(tt.idx, tt.projects, tt.archived); got != tt.want {
				t.Errorf("dashAllSelected(%d, %d, %v) = %v, want %v",
					tt.idx, tt.projects, tt.archived, got, tt.want)
			}
		})
	}
}

// The projects line is showing everything with the Dashboard's entry and with
// the List's empty filter.
func TestProjectsLineAllSelected(t *testing.T) {
	tests := []struct {
		selected string
		want     bool
	}{
		{"", true},
		{dashAllName, true},
		{"api", false},
	}
	for _, tt := range tests {
		if got := projectsLineAllSelected(tt.selected); got != tt.want {
			t.Errorf("projectsLineAllSelected(%q) = %v, want %v", tt.selected, got, tt.want)
		}
	}
}
