package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tsk/internal/config"
	"tsk/internal/db"
)

// The List and the Dashboard draw the same projects line: the projects with
// their active count and the selected one between brackets. The List's
// selection is its project filter, so the highlight has to follow filterProject
// and not the Dashboard's picker.

// listRender returns the rendered List view, without colors.
func listRender(t *testing.T, m *Model) string {
	t.Helper()
	m.currentView = viewList
	m.width = 140
	m.height = 40
	return ansi.Strip(m.View().Content)
}

// The List shows the projects line with every project and its count.
func TestListShowsProjectsLine(t *testing.T) {
	m := newTestModel(t)
	m.filterStatus = ""

	out := listRender(t, m)
	if !strings.Contains(out, "Projects: ") {
		t.Fatalf("the List has no projects line:\n%s", out)
	}
	for _, name := range []string{"api(", "web("} {
		if !strings.Contains(out, name) {
			t.Errorf("the projects line does not list %q:\n%s", name, out)
		}
	}
	if strings.Contains(out, "(none)") {
		t.Errorf("(none) came out with projects in the list:\n%s", out)
	}
}

// The highlighted entry of the List is the one of its filter, and with the
// "all" filter that entry is the "All" one.
func TestListBracketsFilteredProject(t *testing.T) {
	m := newTestModel(t)
	m.filterStatus = ""

	m.filterProject = ""
	m.invalidateFilterCache()
	allOut := listRender(t, m)
	if n := countBracketed(allOut); n != 1 {
		t.Errorf("with the \"all\" filter there are %d bracketed projects, want 1:\n%s", n, allOut)
	}
	if !strings.Contains(allOut, "["+dashAllName+"(") {
		t.Errorf("with the \"all\" filter the bracketed entry is not the All one:\n%s", allOut)
	}

	m.filterProject = "api"
	m.invalidateFilterCache()
	out := listRender(t, m)
	if n := countBracketed(out); n != 1 {
		t.Errorf("with api filtered there are %d bracketed projects, want 1:\n%s", n, out)
	}
	if !strings.Contains(out, "[api(") {
		t.Errorf("the bracketed project is not the filtered one:\n%s", out)
	}
}

// Without projects the line says "(none)" instead of coming out empty.
func TestListProjectsLineWithoutProjects(t *testing.T) {
	database, err := db.NewTestDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })

	m := New(database, config.Defaults())
	m.width, m.height = 140, 40

	out := ansi.Strip(m.View().Content)
	if !strings.Contains(out, "(none)") {
		t.Errorf("with no projects the line does not say (none):\n%s", out)
	}
}

// With the archived toggle on, the line shows the archived projects and says so.
func TestListProjectsLineShowsArchived(t *testing.T) {
	m := newTestModel(t)
	m.showArchived = true

	out := listRender(t, m)
	if !strings.Contains(out, "Archived: ") {
		t.Errorf("the archived toggle does not change the label:\n%s", out)
	}
}

// dashSelectedProjectName is empty when the Dashboard's index points at
// nothing, which is the "all" selection.
func TestDashSelectedProjectNameEmptyWithoutSelection(t *testing.T) {
	m := newTestModel(t)
	m.dashProjectIdx = -1
	if got := m.dashSelectedProjectName(); got != "" {
		t.Errorf("with no project selected the name is %q, want empty", got)
	}

	m.dashProjectIdx = 0
	if got, want := m.dashSelectedProjectName(), m.dashProjectList()[0].Name; got != want {
		t.Errorf("the selected name is %q, want %q", got, want)
	}
}
